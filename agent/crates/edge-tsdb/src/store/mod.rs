//! `LocalTsdb` is the agent-local multi-tier store: T0 raw blocks plus 60 s and 3600 s rollups,
//! committed in one `redb` transaction so a chunk and its rollups land or roll back together.

mod blocks;
mod raw;

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

use redb::{Database, ReadTransaction, ReadableDatabase, ReadableTable};

use crate::config::{Durability, TsdbConfig};
use crate::error::{Result, TsdbError};
use crate::sample::{Sample, SeriesId};
use crate::tier::TierPoint;

use crate::confirmed::ConfirmedRanges;
#[cfg(feature = "cold-deflate")]
use blocks::deflate_cold_blocks;
use blocks::{
    evict_blocks, map_durability, read_stored_version, read_tier, read_tier_span, scan_logical,
    upgrade_format, write_all, BlockTable, Cand, OpenSeries, CONFIRMED, CURRENT_FORMAT, CURSOR,
    META, META_DISCOVERY, T0, T0_BLOCK_SAMPLES, T1, T2,
};
use raw::{read_raw, T0_BY_END, T0_SPAN};

/// The two downsampled rollup tiers the store serves alongside T0 raw.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
#[non_exhaustive]
pub enum Tier {
    /// 60 s rollups.
    T1,
    /// 3600 s rollups.
    T2,
}

impl Tier {
    fn table(self) -> BlockTable {
        match self {
            Tier::T1 => T1,
            Tier::T2 => T2,
        }
    }
}

/// The production agent-local multi-tier store.
pub struct LocalTsdb {
    db: Database,
    file: PathBuf,
    config: TsdbConfig,
    host_free: Option<u64>,
    scales: BTreeMap<SeriesId, i64>,
    open: BTreeMap<SeriesId, OpenSeries>,
    logical_bytes: u64,
    format_version: u64,
}

impl LocalTsdb {
    /// Opens (creating if absent) a store under `path`, migrating older formats forward and
    /// returning an error on a store written by a newer agent.
    pub fn open(path: &Path, config: TsdbConfig) -> Result<Self> {
        std::fs::create_dir_all(path)?;
        let file = path.join("localtsdb.redb");
        let db = Database::create(&file).map_err(blocks::re)?;

        let stored = read_stored_version(&db)?;
        if stored.is_some_and(|v| v > CURRENT_FORMAT) {
            return Err(TsdbError::UnsupportedFormat {
                found: stored.unwrap_or(0),
                supported: CURRENT_FORMAT,
            });
        }
        if stored.is_none_or(|v| v < CURRENT_FORMAT) {
            upgrade_format(&db)?;
        }

        let logical_bytes = scan_logical(&db)?;
        Ok(Self {
            db,
            file,
            config,
            host_free: None,
            scales: BTreeMap::new(),
            open: BTreeMap::new(),
            logical_bytes,
            format_version: CURRENT_FORMAT,
        })
    }

    /// Sets the fixed-point quantization scale for a series (e.g. `100` for centi-precision
    /// percentages); blocks self-describe their scale, so old blocks stay readable.
    pub fn set_scale(&mut self, series: SeriesId, scale: i64) {
        self.scales.insert(series, scale);
    }

    /// Reports free host-disk bytes; the cap becomes `min(cap_bytes, free × host_free_fraction)`.
    /// The store never queries the OS itself.
    pub fn set_host_free_bytes(&mut self, free: Option<u64>) {
        self.host_free = free;
    }

    /// The effective cap: the configured cap, further limited by host free space.
    fn effective_cap(&self) -> u64 {
        self.config.effective_cap(self.host_free)
    }

    /// The store's logical footprint (sum of stored block bytes).
    #[must_use]
    pub fn logical_bytes(&self) -> u64 {
        self.logical_bytes
    }

    /// The on-disk format version this store was migrated to.
    #[must_use]
    pub fn format_version(&self) -> u64 {
        self.format_version
    }

    /// Appends one raw sample with its anomaly bit, buffered until [`LocalTsdb::commit`].
    pub fn append(&mut self, series: SeriesId, sample: Sample, anomaly: bool) -> Result<()> {
        let os = self.open.entry(series).or_default();
        if os.tail.is_empty() {
            os.tail_first_ts = sample.ts;
        }
        os.tail.push((sample, anomaly));
        os.unrolled.push(sample);
        if os.tail.len() >= T0_BLOCK_SAMPLES {
            let block = std::mem::take(&mut os.tail);
            os.sealed.push((os.tail_first_ts, block));
        }
        Ok(())
    }

    /// Seal buffered T0 blocks and their T1/T2 rollups and persist them in one
    /// atomic transaction, then enforce the disk cap.
    pub fn commit(&mut self, durability: Durability) -> Result<()> {
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(map_durability(durability))
            .map_err(blocks::re)?;
        let default_scale = self.config.default_scale;
        let logical = write_all(
            &wt,
            &mut self.open,
            &self.scales,
            default_scale,
            self.logical_bytes,
        )?;
        wt.commit().map_err(blocks::re)?;
        self.logical_bytes = logical;
        self.open.retain(|_, os| {
            !os.tail.is_empty() || !os.sealed.is_empty() || !os.unrolled.is_empty()
        });
        self.enforce_cap()
    }

    /// Range-queries committed T0 raw samples with anomaly bits, ascending by timestamp;
    /// uncommitted samples are excluded.
    pub fn range_raw(&self, series: SeriesId, start: i64, end: i64) -> Result<Vec<(Sample, bool)>> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        read_raw(&rt, series, start, end)
    }

    /// Range-query a rollup tier, ascending by bucket.
    pub fn range_tier(
        &self,
        series: SeriesId,
        tier: Tier,
        start: i64,
        end: i64,
    ) -> Result<Vec<TierPoint>> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        read_tier(&rt, tier, series, start, end)
    }

    /// The oldest and newest bucket a rollup tier holds for `series`, or `None` when empty.
    pub fn tier_span(&self, series: SeriesId, tier: Tier) -> Result<Option<(i64, i64)>> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        read_tier_span(&rt, tier, series)
    }

    /// The durable backfill cursor for `series`, the last timestamp shipped centrally, or `None`.
    pub fn cursor(&self, series: SeriesId) -> Result<Option<i64>> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        match rt.open_table(CURSOR) {
            Ok(t) => Ok(t.get(series).map_err(blocks::re)?.map(|g| g.value())),
            Err(redb::TableError::TableDoesNotExist(_)) => Ok(None),
            Err(e) => Err(blocks::re(e)),
        }
    }

    /// Advance and persist the durable backfill cursor for `series`.
    pub fn set_cursor(&mut self, series: SeriesId, ts: i64, durability: Durability) -> Result<()> {
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(map_durability(durability))
            .map_err(blocks::re)?;
        {
            let mut t = wt.open_table(CURSOR).map_err(blocks::re)?;
            t.insert(series, ts).map_err(blocks::re)?;
        }
        wt.commit().map_err(blocks::re)?;
        Ok(())
    }

    /// Removes the durable backfill cursor for `series`; an unset one is left as it is.
    pub fn remove_cursor(&mut self, series: SeriesId, durability: Durability) -> Result<()> {
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(map_durability(durability))
            .map_err(blocks::re)?;
        {
            let mut t = wt.open_table(CURSOR).map_err(blocks::re)?;
            t.remove(series).map_err(blocks::re)?;
        }
        wt.commit().map_err(blocks::re)?;
        Ok(())
    }

    /// The spans the server has confirmed it stores.
    pub fn confirmed(&self) -> Result<ConfirmedRanges> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        let table = match rt.open_table(CONFIRMED) {
            Ok(t) => t,
            Err(redb::TableError::TableDoesNotExist(_)) => return Ok(ConfirmedRanges::default()),
            Err(e) => return Err(blocks::re(e)),
        };
        let mut spans = Vec::new();
        for entry in table.iter().map_err(blocks::re)? {
            let (start, end) = entry.map_err(blocks::re)?;
            spans.push((start.value(), end.value()));
        }
        Ok(ConfirmedRanges::from_spans(spans))
    }

    /// Replaces the confirmed spans; a save without durability is made durable by the store's
    /// next durable commit.
    pub fn save_confirmed(
        &mut self,
        ranges: &ConfirmedRanges,
        durability: Durability,
    ) -> Result<()> {
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(map_durability(durability))
            .map_err(blocks::re)?;
        wt.delete_table(CONFIRMED).map_err(blocks::re)?;
        {
            let mut t = wt.open_table(CONFIRMED).map_err(blocks::re)?;
            for &(start, end) in ranges.spans() {
                t.insert(start, end).map_err(blocks::re)?;
            }
        }
        wt.commit().map_err(blocks::re)?;
        Ok(())
    }

    /// The fingerprint of the last inventory the server confirmed it stores, or `None`.
    pub fn discovery_fingerprint(&self) -> Result<Option<u64>> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        match rt.open_table(META) {
            Ok(t) => Ok(t
                .get(META_DISCOVERY)
                .map_err(blocks::re)?
                .map(|g| g.value())),
            Err(redb::TableError::TableDoesNotExist(_)) => Ok(None),
            Err(e) => Err(blocks::re(e)),
        }
    }

    /// Records the fingerprint of the inventory the server confirmed it stores, or clears it,
    /// flushed to disk so a crash keeps it.
    pub fn save_discovery_fingerprint(&mut self, fingerprint: Option<u64>) -> Result<()> {
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(map_durability(Durability::Full))
            .map_err(blocks::re)?;
        {
            let mut meta = wt.open_table(META).map_err(blocks::re)?;
            match fingerprint {
                Some(f) => meta.insert(META_DISCOVERY, &f).map_err(blocks::re)?,
                None => meta.remove(META_DISCOVERY).map_err(blocks::re)?,
            };
        }
        wt.commit().map_err(blocks::re)?;
        Ok(())
    }

    /// Opens a consistent MVCC read snapshot that concurrent writes do not affect.
    pub fn snapshot(&self) -> Result<TsdbSnapshot> {
        Ok(TsdbSnapshot {
            rt: self.db.begin_read().map_err(blocks::re)?,
        })
    }

    /// Compresses every sealed (non-tail) T1/T2 block with DEFLATE, leaving T0 raw alone.
    /// Idempotent; a no-op when the `cold-deflate` feature is off.
    #[cfg(feature = "cold-deflate")]
    pub fn compact_cold_tiers(&mut self) -> Result<()> {
        let mut logical = self.logical_bytes;
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(redb::Durability::Immediate)
            .map_err(blocks::re)?;
        {
            for def in [T1, T2] {
                let mut table = wt.open_table(def).map_err(blocks::re)?;
                deflate_cold_blocks(&mut table, &mut logical)?;
            }
        }
        wt.commit().map_err(blocks::re)?;
        self.logical_bytes = logical;
        Ok(())
    }

    /// No-op cold-tier compaction when DEFLATE is compiled out.
    #[cfg(not(feature = "cold-deflate"))]
    pub fn compact_cold_tiers(&mut self) -> Result<()> {
        Ok(())
    }

    /// Purges every tier, rollup, cursor, confirmation and in-memory buffer on deprovision.
    pub fn purge(&mut self) -> Result<()> {
        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(redb::Durability::Immediate)
            .map_err(blocks::re)?;
        for def in [T0, T1, T2] {
            wt.delete_table(def).map_err(blocks::re)?;
        }
        wt.delete_table(T0_SPAN).map_err(blocks::re)?;
        wt.delete_table(T0_BY_END).map_err(blocks::re)?;
        wt.delete_table(CURSOR).map_err(blocks::re)?;
        wt.delete_table(CONFIRMED).map_err(blocks::re)?;
        wt.commit().map_err(blocks::re)?;
        self.open.clear();
        self.logical_bytes = 0;
        Ok(())
    }

    /// On-disk file size in bytes.
    pub fn size_on_disk(&self) -> Result<u64> {
        Ok(std::fs::metadata(&self.file).map(|m| m.len()).unwrap_or(0))
    }

    /// Evict oldest-first (coarsest tier breaking ties) until the store is under
    /// its effective cap. Bounds file growth because redb reuses the freed pages.
    fn enforce_cap(&mut self) -> Result<()> {
        let cap = self.effective_cap();
        if self.logical_bytes <= cap {
            return Ok(());
        }
        let mut cands = self.collect_evictable()?;
        // Always retain the newest raw block so live sampling is never evicted.
        let newest_t0 = cands
            .iter()
            .filter(|c| c.rank == 2)
            .map(|c| (c.ts, c.series))
            .max();
        // Evict globally-oldest first; the coarsest tier (lowest rank) breaks a
        // timestamp tie.
        cands.sort_by_key(|c| (c.ts, c.rank));

        let mut wt = self.db.begin_write().map_err(blocks::re)?;
        wt.set_durability(redb::Durability::Immediate)
            .map_err(blocks::re)?;
        self.logical_bytes = evict_blocks(&wt, cands, cap, newest_t0, self.logical_bytes)?;
        wt.commit().map_err(blocks::re)?;
        Ok(())
    }

    /// Every stored block as an eviction candidate (`ts` = block start, `rank`
    /// T2 = 0 < T1 = 1 < T0 = 2).
    fn collect_evictable(&self) -> Result<Vec<Cand>> {
        let rt = self.db.begin_read().map_err(blocks::re)?;
        let mut cands: Vec<Cand> = Vec::new();
        for (def, rank) in [(T2, 0u8), (T1, 1u8), (T0, 2u8)] {
            if let Ok(t) = rt.open_table(def) {
                for item in t.iter().map_err(blocks::re)? {
                    let (series, ts) = item.map_err(blocks::re)?.0.value();
                    cands.push(Cand { ts, rank, series });
                }
            }
        }
        Ok(cands)
    }
}

/// A consistent MVCC read snapshot of a [`LocalTsdb`].
pub struct TsdbSnapshot {
    rt: ReadTransaction,
}

impl TsdbSnapshot {
    /// Range-query committed T0 raw samples as of the snapshot instant.
    pub fn range_raw(&self, series: SeriesId, start: i64, end: i64) -> Result<Vec<(Sample, bool)>> {
        read_raw(&self.rt, series, start, end)
    }

    /// Range-query a rollup tier as of the snapshot instant.
    pub fn range_tier(
        &self,
        series: SeriesId,
        tier: Tier,
        start: i64,
        end: i64,
    ) -> Result<Vec<TierPoint>> {
        read_tier(&self.rt, tier, series, start, end)
    }

    /// How far back a rollup tier reaches for `series` as of the snapshot
    /// instant, or `None` when it holds nothing for it.
    pub fn tier_span(&self, series: SeriesId, tier: Tier) -> Result<Option<(i64, i64)>> {
        read_tier_span(&self.rt, tier, series)
    }
}

#[cfg(test)]
mod tests {
    use super::blocks::{META, META_VERSION};
    use super::raw::{T0_BY_END, T0_SPAN};
    use super::{read_stored_version, LocalTsdb, CURRENT_FORMAT, T0_BLOCK_SAMPLES};
    use crate::config::{Durability, TsdbConfig};
    use crate::error::TsdbError;
    use crate::sample::Sample;

    /// Stamp an arbitrary format version on an existing store's `redb` file,
    /// simulating one written by a different agent build.
    fn stamp_version(dir: &std::path::Path, v: u64) {
        let db = LocalTsdb::open(dir, TsdbConfig::default()).unwrap();
        let wt = db.db.begin_write().unwrap();
        {
            let mut m = wt.open_table(META).unwrap();
            m.insert(META_VERSION, &v).unwrap();
        }
        wt.commit().unwrap();
    }

    #[test]
    fn opens_and_migrates_an_older_format_store() {
        let dir = tempfile::tempdir().unwrap();
        {
            let mut db = LocalTsdb::open(dir.path(), TsdbConfig::default()).unwrap();
            for i in 0..100 {
                db.append(0, Sample::new(1_000 + i, i as f64), false)
                    .unwrap();
            }
            db.commit(Durability::Full).unwrap();
        }
        // A prior agent stamped an older format; reopening must migrate forward.
        stamp_version(dir.path(), CURRENT_FORMAT - 1);
        let db = LocalTsdb::open(dir.path(), TsdbConfig::default()).unwrap();
        assert_eq!(db.format_version(), CURRENT_FORMAT);
        // Raw samples survive a migration.
        assert_eq!(db.range_raw(0, i64::MIN, i64::MAX).unwrap().len(), 100);
    }

    #[test]
    fn a_store_written_before_block_spans_reads_the_same_once_upgraded() {
        let dir = tempfile::tempdir().unwrap();
        {
            let mut db = LocalTsdb::open(dir.path(), TsdbConfig::default()).unwrap();
            for i in 0..7_000 {
                db.append(0, Sample::new(1_000 + i, i as f64), false)
                    .unwrap();
            }
            db.commit(Durability::Full).unwrap();
            let wt = db.db.begin_write().unwrap();
            wt.delete_table(T0_SPAN).unwrap();
            wt.delete_table(T0_BY_END).unwrap();
            {
                let mut m = wt.open_table(META).unwrap();
                m.insert(META_VERSION, &(CURRENT_FORMAT - 1)).unwrap();
            }
            wt.commit().unwrap();
        }
        let db = LocalTsdb::open(dir.path(), TsdbConfig::default()).unwrap();
        assert_eq!(db.format_version(), CURRENT_FORMAT);
        assert_eq!(db.range_raw(0, 1_000, 8_000).unwrap().len(), 7_000);
        assert_eq!(
            db.range_raw(0, 4_000, 4_010).unwrap().len(),
            10,
            "a read inside a block the upgrade labelled"
        );
    }

    #[test]
    fn an_opened_store_is_left_stamped_with_the_format_it_holds() {
        let fresh = tempfile::tempdir().unwrap();
        let db = LocalTsdb::open(fresh.path(), TsdbConfig::default()).unwrap();
        assert_eq!(
            read_stored_version(&db.db).unwrap(),
            Some(CURRENT_FORMAT),
            "a new store carries no format stamp"
        );

        let upgraded = tempfile::tempdir().unwrap();
        stamp_version(upgraded.path(), CURRENT_FORMAT - 1);
        let db = LocalTsdb::open(upgraded.path(), TsdbConfig::default()).unwrap();
        assert_eq!(
            read_stored_version(&db.db).unwrap(),
            Some(CURRENT_FORMAT),
            "an upgraded store still claims the format it was written in"
        );
    }

    #[test]
    fn a_series_that_hands_over_everything_it_buffered_keeps_nothing() {
        let dir = tempfile::tempdir().unwrap();
        let mut db = LocalTsdb::open(dir.path(), TsdbConfig::default()).unwrap();
        for i in 0..T0_BLOCK_SAMPLES as i64 {
            db.append(0, Sample::new(1_000 + i, i as f64), false)
                .unwrap();
        }
        assert!(!db.open.is_empty(), "nothing was buffered to begin with");

        db.commit(Durability::Full).unwrap();
        assert!(
            db.open.is_empty(),
            "a fully-written series is still holding a buffer"
        );
        assert_eq!(
            db.range_raw(0, i64::MIN, i64::MAX).unwrap().len(),
            T0_BLOCK_SAMPLES
        );
    }

    #[test]
    fn refuses_a_future_format_store() {
        let dir = tempfile::tempdir().unwrap();
        stamp_version(dir.path(), 999);
        // (`unwrap_err` would need `LocalTsdb: Debug`, which holds a redb handle.)
        let result = LocalTsdb::open(dir.path(), TsdbConfig::default());
        assert!(matches!(
            result,
            Err(TsdbError::UnsupportedFormat { found: 999, .. })
        ));
    }
}
