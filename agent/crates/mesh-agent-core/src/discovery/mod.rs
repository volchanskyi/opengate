//! Read-only host discovery into a bounded [`DiscoveryProfile`] that carries no connection strings,
//! credentials or bound addresses.

pub mod command;
pub mod containers;
pub mod db_engines;
pub mod packages;
pub mod ports;
pub mod services;

use mesh_protocol::{
    ControlMessage, DiscoveredContainer, DiscoveredDbEngine, DiscoveredPackage, DiscoveredPort,
    DiscoveredService,
};

/// Cap on listening ports in one report.
pub const MAX_PORTS: usize = 256;
/// Cap on host services in one report.
pub const MAX_SERVICES: usize = 512;
/// Cap on inferred database engines in one report.
pub const MAX_DB_ENGINES: usize = 64;
/// Cap on containers in one report.
pub const MAX_CONTAINERS: usize = 256;
/// Cap on installed packages in one report.
pub const MAX_PACKAGES: usize = 4096;

/// A bounded host profile ready to serialize into a `DiscoveryReport`.
#[derive(Debug, Clone, Default, PartialEq)]
#[non_exhaustive]
pub struct DiscoveryProfile {
    /// Listening TCP/UDP ports with their owning process basenames.
    pub ports: Vec<DiscoveredPort>,
    /// Host services (systemd units / Windows services) and their run states.
    pub services: Vec<DiscoveredService>,
    /// Database engines inferred from listening ports.
    pub db_engines: Vec<DiscoveredDbEngine>,
    /// Containers reported by a local runtime.
    pub containers: Vec<DiscoveredContainer>,
    /// Installed OS packages.
    pub packages: Vec<DiscoveredPackage>,
    /// Set when any category hit its cap and was truncated.
    pub truncated: bool,
}

fn cap<T>(values: &mut Vec<T>, max: usize) -> bool {
    if values.len() > max {
        values.truncate(max);
        true
    } else {
        false
    }
}

impl DiscoveryProfile {
    fn apply_caps(&mut self) {
        let mut truncated = false;
        truncated |= cap(&mut self.ports, MAX_PORTS);
        truncated |= cap(&mut self.services, MAX_SERVICES);
        truncated |= cap(&mut self.db_engines, MAX_DB_ENGINES);
        truncated |= cap(&mut self.containers, MAX_CONTAINERS);
        truncated |= cap(&mut self.packages, MAX_PACKAGES);
        self.truncated = truncated;
    }

    /// A content fingerprint that excludes the timestamp, so unchanged host state hashes equal. It is
    /// FNV-1a over a fixed byte layout, so a value saved by one build matches under every other.
    pub fn fingerprint(&self) -> u64 {
        let mut f = Fingerprint::default();
        f.count(self.ports.len());
        for port in &self.ports {
            f.text(&port.proto);
            f.number(port.port);
            f.text(&port.process);
        }
        f.count(self.services.len());
        for service in &self.services {
            f.text(&service.name);
            f.text(&service.state);
        }
        f.count(self.db_engines.len());
        for engine in &self.db_engines {
            f.text(&engine.engine);
            f.text(&engine.version);
            f.number(engine.port);
        }
        f.count(self.containers.len());
        for container in &self.containers {
            f.text(&container.runtime);
            f.text(&container.image);
            f.text(&container.name);
            f.text(&container.state);
        }
        f.count(self.packages.len());
        for package in &self.packages {
            f.text(&package.name);
            f.text(&package.version);
        }
        f.bytes(&[u8::from(self.truncated)]);
        f.0
    }

    /// Serializes the profile into a `DiscoveryReport` stamped with `ts`; `tenant_id` stays empty.
    pub fn into_report(self, ts: i64) -> ControlMessage {
        ControlMessage::DiscoveryReport {
            ts,
            tenant_id: String::new(),
            ports: self.ports,
            services: self.services,
            db_engines: self.db_engines,
            containers: self.containers,
            packages: self.packages,
            truncated: self.truncated,
        }
    }
}

/// Runs every collector once into a bounded [`DiscoveryProfile`]; a sourceless collector adds none,
/// and one whose command outruns [`command::COMMAND_LIMIT`] or meets `stop` adds none.
pub fn collect_profile(stop: &dyn command::StopSignal) -> DiscoveryProfile {
    let ports = ports::collect_ports();
    let db_engines = db_engines::infer_db_engines(&ports);
    let mut profile = DiscoveryProfile {
        ports,
        services: services::collect_services(stop),
        db_engines,
        containers: containers::collect_containers(stop),
        packages: packages::collect_packages(stop),
        truncated: false,
    };
    profile.apply_caps();
    profile
}

/// FNV-1a over little-endian numbers and length-prefixed text, each category led by its count so
/// an entry moved between categories changes the value.
struct Fingerprint(u64);

impl Default for Fingerprint {
    fn default() -> Self {
        Self(0xcbf2_9ce4_8422_2325)
    }
}

impl Fingerprint {
    fn bytes(&mut self, bytes: &[u8]) {
        for &byte in bytes {
            self.0 = (self.0 ^ u64::from(byte)).wrapping_mul(0x0100_0000_01b3);
        }
    }

    fn count(&mut self, n: usize) {
        self.bytes(&(n as u64).to_le_bytes());
    }

    fn text(&mut self, text: &str) {
        self.count(text.len());
        self.bytes(text.as_bytes());
    }

    fn number(&mut self, n: u16) {
        self.bytes(&n.to_le_bytes());
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::discovery::command::NeverStops;

    fn sample_profile() -> DiscoveryProfile {
        DiscoveryProfile {
            ports: vec![DiscoveredPort {
                proto: "tcp".into(),
                port: 5432,
                process: "postgres".into(),
            }],
            services: vec![DiscoveredService {
                name: "nginx.service".into(),
                state: "running".into(),
            }],
            db_engines: vec![DiscoveredDbEngine {
                engine: "postgres".into(),
                version: String::new(),
                port: 5432,
            }],
            containers: vec![DiscoveredContainer {
                runtime: "docker".into(),
                image: "redis:7".into(),
                name: "cache".into(),
                state: "running".into(),
            }],
            packages: vec![DiscoveredPackage {
                name: "openssl".into(),
                version: "3.0.13".into(),
            }],
            truncated: false,
        }
    }

    #[test]
    fn a_profile_fingerprints_to_the_same_number_under_every_build() {
        assert_eq!(sample_profile().fingerprint(), 0x665c_e462_8322_a45c);
    }

    #[test]
    fn an_entry_moved_to_another_category_changes_the_fingerprint() {
        let mut as_service = DiscoveryProfile::default();
        as_service.services.push(DiscoveredService {
            name: "openssl".into(),
            state: "3.0.13".into(),
        });
        let mut as_package = DiscoveryProfile::default();
        as_package.packages.push(DiscoveredPackage {
            name: "openssl".into(),
            version: "3.0.13".into(),
        });

        assert_ne!(as_service.fingerprint(), as_package.fingerprint());
    }

    #[test]
    fn fingerprint_is_timestamp_independent() {
        let profile = sample_profile();
        let fp = profile.clone().fingerprint();
        let report_a = profile.clone().into_report(1000);
        let report_b = profile.clone().into_report(2000);
        assert_eq!(fp, sample_profile().fingerprint());
        match (report_a, report_b) {
            (
                ControlMessage::DiscoveryReport { ts: ts_a, .. },
                ControlMessage::DiscoveryReport { ts: ts_b, .. },
            ) => {
                assert_eq!(ts_a, 1000);
                assert_eq!(ts_b, 2000);
            }
            _ => panic!("expected DiscoveryReport"),
        }
    }

    #[test]
    fn fingerprint_changes_with_content() {
        let base = sample_profile().fingerprint();
        let mut changed = sample_profile();
        changed.services[0].state = "failed".into();
        assert_ne!(base, changed.fingerprint());
    }

    #[test]
    fn apply_caps_truncates_and_flags() {
        let mut profile = DiscoveryProfile {
            packages: (0..MAX_PACKAGES + 10)
                .map(|i| DiscoveredPackage {
                    name: format!("pkg{i}"),
                    version: "1".into(),
                })
                .collect(),
            ..Default::default()
        };
        profile.apply_caps();
        assert_eq!(profile.packages.len(), MAX_PACKAGES);
        assert!(profile.truncated, "hitting a cap sets truncated");
    }

    #[test]
    fn apply_caps_within_bounds_not_flagged() {
        let mut profile = sample_profile();
        profile.apply_caps();
        assert!(!profile.truncated);
    }

    #[test]
    fn each_category_over_cap_flags_truncated() {
        struct CapCase {
            label: &'static str,
            overflow: fn(&mut DiscoveryProfile),
            len_of: fn(&DiscoveryProfile) -> usize,
            cap: usize,
        }

        let cases = [
            CapCase {
                label: "ports",
                overflow: |p| {
                    p.ports = (0..MAX_PORTS + 1)
                        .map(|i| DiscoveredPort {
                            proto: "tcp".into(),
                            port: u16::try_from(i % 65_535).unwrap_or_default(),
                            process: "p".into(),
                        })
                        .collect();
                },
                len_of: |p| p.ports.len(),
                cap: MAX_PORTS,
            },
            CapCase {
                label: "services",
                overflow: |p| {
                    p.services = (0..MAX_SERVICES + 1)
                        .map(|i| DiscoveredService {
                            name: format!("s{i}.service"),
                            state: "running".into(),
                        })
                        .collect();
                },
                len_of: |p| p.services.len(),
                cap: MAX_SERVICES,
            },
            CapCase {
                label: "db_engines",
                overflow: |p| {
                    p.db_engines = (0..MAX_DB_ENGINES + 1)
                        .map(|_| DiscoveredDbEngine {
                            engine: "postgres".into(),
                            version: String::new(),
                            port: 5432,
                        })
                        .collect();
                },
                len_of: |p| p.db_engines.len(),
                cap: MAX_DB_ENGINES,
            },
            CapCase {
                label: "containers",
                overflow: |p| {
                    p.containers = (0..MAX_CONTAINERS + 1)
                        .map(|i| DiscoveredContainer {
                            runtime: "docker".into(),
                            image: "redis:7".into(),
                            name: format!("c{i}"),
                            state: "running".into(),
                        })
                        .collect();
                },
                len_of: |p| p.containers.len(),
                cap: MAX_CONTAINERS,
            },
            CapCase {
                label: "packages",
                overflow: |p| {
                    p.packages = (0..MAX_PACKAGES + 1)
                        .map(|i| DiscoveredPackage {
                            name: format!("pkg{i}"),
                            version: "1".into(),
                        })
                        .collect();
                },
                len_of: |p| p.packages.len(),
                cap: MAX_PACKAGES,
            },
        ];

        for case in cases {
            let mut profile = DiscoveryProfile::default();
            (case.overflow)(&mut profile);
            profile.apply_caps();
            let label = case.label;
            assert_eq!(
                (case.len_of)(&profile),
                case.cap,
                "{label} truncated to its cap"
            );
            assert!(profile.truncated, "{label} over cap sets truncated");
        }
    }

    #[test]
    fn category_exactly_at_cap_is_not_truncated() {
        let mut profile = DiscoveryProfile {
            packages: (0..MAX_PACKAGES)
                .map(|i| DiscoveredPackage {
                    name: format!("pkg{i}"),
                    version: "1".into(),
                })
                .collect(),
            ..Default::default()
        };
        profile.apply_caps();
        assert_eq!(profile.packages.len(), MAX_PACKAGES);
        assert!(!profile.truncated, "a full-but-not-over category is intact");
    }

    #[test]
    fn into_report_leaves_tenant_empty_and_preserves_categories() {
        let report = sample_profile().into_report(1_700_000_000);
        match report {
            ControlMessage::DiscoveryReport {
                ts,
                tenant_id,
                ports,
                services,
                db_engines,
                containers,
                packages,
                truncated,
            } => {
                assert_eq!(ts, 1_700_000_000);
                assert!(tenant_id.is_empty(), "agent must not assert a tenant");
                assert_eq!(ports.len(), 1);
                assert_eq!(services.len(), 1);
                assert_eq!(db_engines.len(), 1);
                assert_eq!(containers.len(), 1);
                assert_eq!(packages.len(), 1);
                assert!(!truncated);
            }
            _ => panic!("expected DiscoveryReport"),
        }
    }

    #[test]
    fn collect_profile_is_bounded_and_safe() {
        let profile = collect_profile(&NeverStops);
        assert!(profile.ports.len() <= MAX_PORTS);
        assert!(profile.services.len() <= MAX_SERVICES);
        assert!(profile.db_engines.len() <= MAX_DB_ENGINES);
        assert!(profile.containers.len() <= MAX_CONTAINERS);
        assert!(profile.packages.len() <= MAX_PACKAGES);
    }
}
