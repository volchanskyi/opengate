//! Inventory turns: a changed list waits for the server's grant, goes in its turn, and its
//! fingerprint is written to the local store once the server says the list is stored.

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::Receiver;
use std::sync::Arc;
use std::time::Duration;

use tokio::time::Instant;
use tracing::{debug, warn};

use crate::edge_sentinel::SharedSink;
use crate::stop::Stop;
use mesh_agent_core::discovery::DiscoveryProfile;
use mesh_protocol::ControlMessage;

/// A list the check found worth sending, with the fingerprint recorded once it is stored.
pub(crate) struct ChangedList {
    pub(crate) fingerprint: u64,
    pub(crate) report: ControlMessage,
}

/// The list a check sends over a store: the profile, unless it is empty or its fingerprint is the
/// one the server last stored.
pub(crate) fn changed_list(
    store: &SharedSink,
    profile: DiscoveryProfile,
    now: i64,
) -> Option<ChangedList> {
    if is_empty(&profile) {
        return None;
    }
    let fingerprint = profile.fingerprint();
    if stored_fingerprint(store) == Some(fingerprint) {
        return None;
    }
    Some(ChangedList {
        fingerprint,
        report: profile.into_report(now),
    })
}

/// Whether the profile lists nothing, which the server has nothing to store from.
fn is_empty(profile: &DiscoveryProfile) -> bool {
    profile.ports.is_empty()
        && profile.services.is_empty()
        && profile.db_engines.is_empty()
        && profile.containers.is_empty()
        && profile.packages.is_empty()
}

/// The fingerprint of the last list the server stored; a store that cannot be read holds none,
/// so the list is sent again.
fn stored_fingerprint(store: &SharedSink) -> Option<u64> {
    let sink = store.lock().ok()?;
    match sink.store().discovery_fingerprint() {
        Ok(fingerprint) => fingerprint,
        Err(e) => {
            warn!(error = %e, "could not read the last stored inventory's fingerprint");
            None
        }
    }
}

/// Writes or clears the fingerprint of the last list the server stored.
fn save_fingerprint(store: &SharedSink, fingerprint: Option<u64>) {
    let Ok(mut sink) = store.lock() else {
        return;
    };
    if let Err(e) = sink.store_mut().save_discovery_fingerprint(fingerprint) {
        warn!(error = %e, "could not record the stored inventory's fingerprint");
    }
}

/// A request for the discovery task to check the machine's list at once.
#[derive(Clone)]
pub(crate) struct CheckNow {
    asked: Arc<AtomicBool>,
    stop: Stop,
}

impl CheckNow {
    pub(crate) fn new(stop: Stop) -> Self {
        Self {
            asked: Arc::new(AtomicBool::new(false)),
            stop,
        }
    }

    /// Asks for a check at once, waking the task from its sleep.
    pub(crate) fn request(&self) {
        self.asked.store(true, Ordering::Release);
        self.stop.nudge();
    }

    /// Sleeps up to `duration`, ending early on a request or a stop; returns whether a stop was
    /// requested.
    pub(crate) fn sleep(&self, duration: Duration) -> bool {
        let stopped = self.stop.sleep_blocking_unless(duration, &self.asked);
        self.asked.store(false, Ordering::Release);
        stopped
    }
}

/// The changed lists the discovery task queues, and the turns they wait for when the agent keeps
/// a store to record what the server stored.
pub(crate) struct Discovery {
    pub(crate) rx: Receiver<ChangedList>,
    pub(crate) turns: Option<DiscoveryTurns>,
}

impl Discovery {
    /// What the queued lists send: each list when the agent takes no turns, else a turn request.
    pub(crate) fn drain(&mut self) -> Vec<ControlMessage> {
        let lists: Vec<ChangedList> = std::iter::from_fn(|| self.rx.try_recv().ok()).collect();
        match self.turns.as_mut() {
            None => lists.into_iter().map(|list| list.report).collect(),
            Some(turns) => lists
                .into_iter()
                .filter_map(|list| turns.on_changed(list))
                .collect(),
        }
    }
}

/// One machine's inventory turn, carried across connections.
pub(crate) struct DiscoveryTurns {
    store: SharedSink,
    check: CheckNow,
    /// The newest changed list not yet sent.
    waiting: Option<ChangedList>,
    /// A turn request is out with no grant or deferral back.
    asking: bool,
    /// When a deferred turn is asked for again.
    ask_at: Option<Instant>,
    /// The fingerprint of the list sent and not yet answered.
    sent: Option<u64>,
}

impl DiscoveryTurns {
    pub(crate) fn new(store: SharedSink, check: CheckNow) -> Self {
        Self {
            store,
            check,
            waiting: None,
            asking: false,
            ask_at: None,
            sent: None,
        }
    }

    /// Takes a changed list in place of any still waiting, and asks for a turn unless one is asked
    /// for, deferred, or a sent list awaits its answer; that list itself waits for nothing.
    pub(crate) fn on_changed(&mut self, list: ChangedList) -> Option<ControlMessage> {
        if self.sent == Some(list.fingerprint) {
            return None;
        }
        self.waiting = Some(list);
        self.ask()
    }

    /// Hands over the waiting list for the turn the server granted.
    pub(crate) fn on_grant(&mut self) -> Option<ControlMessage> {
        self.asking = false;
        let list = self.waiting.take()?;
        self.sent = Some(list.fingerprint);
        Some(list.report)
    }

    /// Asks again after the wait the server gave.
    pub(crate) fn on_defer(&mut self, retry_after_secs: u32, now: Instant) {
        self.asking = false;
        self.ask_at = Some(now + Duration::from_secs(u64::from(retry_after_secs)));
        debug!(retry_after_secs, "inventory turn deferred");
    }

    /// When a deferred turn is asked for again, if one is.
    pub(crate) fn ask_at(&self) -> Option<Instant> {
        self.ask_at
    }

    /// The deferral's wait is over.
    pub(crate) fn on_ask_due(&mut self) -> Option<ControlMessage> {
        self.ask_at = None;
        self.ask()
    }

    /// Records the sent list's fingerprint, which the server says it stored, and asks for the turn
    /// of a list that changed meanwhile.
    pub(crate) fn on_stored(&mut self) -> Option<ControlMessage> {
        if let Some(fingerprint) = self.sent.take() {
            save_fingerprint(&self.store, Some(fingerprint));
        }
        self.ask()
    }

    /// Forgets the recorded fingerprint and checks the list at once, which then sends it; a list
    /// that changed meanwhile asks for its turn now.
    pub(crate) fn on_resend(&mut self) -> Option<ControlMessage> {
        self.sent = None;
        save_fingerprint(&self.store, None);
        self.check.request();
        self.ask()
    }

    /// Starts a connection: a waiting list asks for its turn, and a list whose answer went with
    /// the last connection is checked again.
    pub(crate) fn begin_session(&mut self) -> Option<ControlMessage> {
        self.asking = false;
        self.ask_at = None;
        if self.sent.take().is_some() {
            self.check.request();
        }
        self.ask()
    }

    fn ask(&mut self) -> Option<ControlMessage> {
        if self.waiting.is_none() || self.asking || self.ask_at.is_some() || self.sent.is_some() {
            return None;
        }
        self.asking = true;
        Some(ControlMessage::RequestDiscoverySlot)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use mesh_agent_core::ml::store_sink::LocalStoreSink;
    use mesh_protocol::DiscoveredPackage;
    use std::sync::Mutex;

    fn open_store(dir: &std::path::Path) -> SharedSink {
        Arc::new(Mutex::new(LocalStoreSink::open(dir, 64 << 20, 1).unwrap()))
    }

    fn profile(version: &str) -> DiscoveryProfile {
        let mut profile = DiscoveryProfile::default();
        profile.packages = vec![DiscoveredPackage {
            name: "openssl".into(),
            version: version.into(),
        }];
        profile
    }

    fn turns_over(store: &SharedSink) -> (DiscoveryTurns, CheckNow) {
        let check = CheckNow::new(Stop::new());
        (DiscoveryTurns::new(Arc::clone(store), check.clone()), check)
    }

    /// Whether a check was asked for, read as the discovery task's sleep reads it.
    fn check_asked(check: &CheckNow) -> bool {
        let started = std::time::Instant::now();
        check.sleep(Duration::from_secs(5));
        started.elapsed() < Duration::from_secs(1)
    }

    #[test]
    fn a_list_is_recorded_only_once_the_server_says_it_is_stored() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());
        let (mut turns, _) = turns_over(&store);

        let list = changed_list(&store, profile("3.0.13"), 1_000).unwrap();
        assert!(matches!(
            turns.on_changed(list),
            Some(ControlMessage::RequestDiscoverySlot)
        ));
        assert!(matches!(
            turns.on_grant(),
            Some(ControlMessage::DiscoveryReport { .. })
        ));
        assert!(
            changed_list(&store, profile("3.0.13"), 1_001).is_some(),
            "a list sent but not yet stored is still sent"
        );

        turns.on_stored();
        assert!(changed_list(&store, profile("3.0.13"), 1_002).is_none());
    }

    #[test]
    fn a_send_again_forgets_the_stored_list_and_checks_at_once() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());
        let (mut turns, check) = turns_over(&store);
        turns.on_changed(changed_list(&store, profile("3.0.13"), 1_000).unwrap());
        turns.on_grant();
        turns.on_stored();

        turns.on_resend();

        assert!(check_asked(&check), "the list is checked at once");
        assert!(
            changed_list(&store, profile("3.0.13"), 1_001).is_some(),
            "the check sends the unchanged list again"
        );
    }

    #[test]
    fn a_deferred_turn_is_asked_for_again_once_its_wait_is_over() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());
        let (mut turns, _) = turns_over(&store);
        let now = Instant::now();
        turns.on_changed(changed_list(&store, profile("3.0.13"), 1_000).unwrap());

        turns.on_defer(7, now);
        assert_eq!(turns.ask_at(), Some(now + Duration::from_secs(7)));
        assert!(
            turns
                .on_changed(changed_list(&store, profile("3.0.14"), 1_001).unwrap())
                .is_none(),
            "a newer list waits out the deferral"
        );

        assert!(matches!(
            turns.on_ask_due(),
            Some(ControlMessage::RequestDiscoverySlot)
        ));
        assert_eq!(turns.ask_at(), None);
        match turns.on_grant() {
            Some(ControlMessage::DiscoveryReport { packages, .. }) => {
                assert_eq!(packages[0].version, "3.0.14", "the newest list goes");
            }
            other => panic!("expected the waiting list, got {other:?}"),
        }
    }

    #[test]
    fn a_list_changed_while_one_is_stored_asks_once_the_answer_comes() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());
        let (mut turns, _) = turns_over(&store);
        turns.on_changed(changed_list(&store, profile("3.0.13"), 1_000).unwrap());
        turns.on_grant();

        assert!(
            turns
                .on_changed(changed_list(&store, profile("3.0.14"), 1_001).unwrap())
                .is_none(),
            "one list of a machine is stored at a time"
        );
        assert!(matches!(
            turns.on_stored(),
            Some(ControlMessage::RequestDiscoverySlot)
        ));
    }

    #[test]
    fn a_send_again_with_a_newer_list_waiting_asks_for_its_turn() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());
        let (mut turns, _) = turns_over(&store);
        turns.on_changed(changed_list(&store, profile("3.0.13"), 1_000).unwrap());
        turns.on_grant();
        turns.on_changed(changed_list(&store, profile("3.0.14"), 1_001).unwrap());

        assert!(matches!(
            turns.on_resend(),
            Some(ControlMessage::RequestDiscoverySlot)
        ));
    }

    #[test]
    fn a_new_connection_asks_again_for_the_turn_the_last_one_lost() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());
        let (mut turns, check) = turns_over(&store);
        turns.on_changed(changed_list(&store, profile("3.0.13"), 1_000).unwrap());

        assert!(matches!(
            turns.begin_session(),
            Some(ControlMessage::RequestDiscoverySlot)
        ));
        turns.on_grant();
        assert!(turns.begin_session().is_none(), "nothing waits");
        assert!(
            check_asked(&check),
            "a list whose answer went with the connection is checked again"
        );
    }

    #[test]
    fn an_agent_restarted_over_an_unchanged_list_sends_nothing() {
        let dir = tempfile::tempdir().unwrap();
        {
            let store = open_store(dir.path());
            let (mut turns, _) = turns_over(&store);
            turns.on_changed(changed_list(&store, profile("3.0.13"), 1_000).unwrap());
            turns.on_grant();
            turns.on_stored();
        }

        let store = open_store(dir.path());
        assert!(
            changed_list(&store, profile("3.0.13"), 2_000).is_none(),
            "the restarted agent finds the list the server stored"
        );
        assert!(
            changed_list(&store, profile("3.0.14"), 2_000).is_some(),
            "a list changed while the agent was down is sent"
        );
    }

    #[test]
    fn an_empty_list_is_never_sent() {
        let dir = tempfile::tempdir().unwrap();
        let store = open_store(dir.path());

        assert!(changed_list(&store, DiscoveryProfile::default(), 1_000).is_none());
    }

    #[test]
    fn an_agent_without_turns_sends_each_queued_list() {
        let (tx, rx) = std::sync::mpsc::channel();
        let mut discovery = Discovery { rx, turns: None };
        tx.send(ChangedList {
            fingerprint: 1,
            report: profile("3.0.13").into_report(1_000),
        })
        .unwrap();

        let sent = discovery.drain();

        assert!(matches!(
            sent.as_slice(),
            [ControlMessage::DiscoveryReport { .. }]
        ));
    }
}
