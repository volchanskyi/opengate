//! Reverse golden tests: the Rust decoder reads Go-generated `testdata/golden/go_*.bin` files
//! and must produce the canonical struct values.

use mesh_protocol::*;
use std::path::PathBuf;

fn golden_dir() -> PathBuf {
    if let Ok(dir) = std::env::var("OPENGATE_GOLDEN_DIR") {
        return PathBuf::from(dir);
    }
    let mut path = PathBuf::from(env!("CARGO_MANIFEST_DIR"));
    path.push("../../../testdata/golden");
    path
}

/// Reads a committed Go-generated golden file and panics when it is missing.
fn read_go_golden(name: &str) -> Vec<u8> {
    let path = golden_dir().join(name);
    std::fs::read(&path).unwrap_or_else(|e| panic!("reading {}: {}", path.display(), e))
}

fn decode_frame(name: &str) -> Frame {
    let bytes = read_go_golden(name);
    let (frame, consumed) =
        Frame::decode(&bytes).unwrap_or_else(|e| panic!("Rust decoder rejected {}: {:?}", name, e));
    assert_eq!(
        consumed,
        bytes.len(),
        "Rust decoder did not consume the full frame for {}: consumed={}, len={}",
        name,
        consumed,
        bytes.len()
    );
    frame
}

const GOLDEN_SESSION_TOKEN: &str =
    "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff";

#[test]
fn reverse_golden_ping() {
    let frame = decode_frame("go_ping.bin");
    assert!(matches!(frame, Frame::Ping));
}

#[test]
fn reverse_golden_pong() {
    let frame = decode_frame("go_pong.bin");
    assert!(matches!(frame, Frame::Pong));
}

#[test]
fn reverse_golden_heartbeat() {
    let frame = decode_frame("go_control_heartbeat.bin");
    match frame {
        Frame::Control(ControlMessage::AgentHeartbeat { timestamp }) => {
            assert_eq!(timestamp, 1_700_000_000);
        }
        other => panic!("expected AgentHeartbeat, got {:?}", other),
    }
}

#[test]
fn reverse_golden_agent_register() {
    let frame = decode_frame("go_control_agent_register.bin");
    match frame {
        Frame::Control(ControlMessage::AgentRegister {
            capabilities,
            hostname,
            os,
            arch,
            version,
        }) => {
            assert_eq!(capabilities.len(), 2);
            assert_eq!(capabilities[0], AgentCapability::RemoteDesktop);
            assert_eq!(capabilities[1], AgentCapability::Terminal);
            assert_eq!(hostname, "golden-test-host");
            assert_eq!(os, "linux");
            assert_eq!(arch, "amd64");
            assert_eq!(version, "0.1.0");
        }
        other => panic!("expected AgentRegister, got {:?}", other),
    }
}

#[test]
fn reverse_golden_session_request() {
    let frame = decode_frame("go_control_session_request.bin");
    match frame {
        Frame::Control(ControlMessage::SessionRequest {
            token,
            relay_url,
            permissions,
            ice_servers,
        }) => {
            assert_eq!(token.as_str(), GOLDEN_SESSION_TOKEN);
            assert_eq!(relay_url, "wss://relay.example.com/relay");
            assert_eq!(ice_servers, ["stun:relay.example.com:9090"]);
            assert!(permissions.desktop);
            assert!(permissions.terminal);
            assert!(permissions.file_read);
            assert!(!permissions.file_write);
            assert!(permissions.input);
        }
        other => panic!("expected SessionRequest, got {:?}", other),
    }
}

#[test]
fn reverse_golden_chat_message() {
    let frame = decode_frame("go_control_chat_message.bin");
    match frame {
        Frame::Control(ControlMessage::ChatMessage { text, sender }) => {
            assert_eq!(text, "hello from the operator");
            assert_eq!(sender, "operator@example.com");
        }
        other => panic!("expected ChatMessage, got {:?}", other),
    }
}

#[test]
fn reverse_golden_restart_agent() {
    let frame = decode_frame("go_control_restart_agent.bin");
    match frame {
        Frame::Control(ControlMessage::RestartAgent { reason }) => {
            assert_eq!(reason, "restart requested from web UI");
        }
        other => panic!("expected RestartAgent, got {:?}", other),
    }
}

#[test]
fn reverse_golden_agent_update() {
    let frame = decode_frame("go_control_agent_update.bin");
    match frame {
        Frame::Control(ControlMessage::AgentUpdate {
            version,
            url,
            sha256,
            signature,
        }) => {
            assert_eq!(version, "0.15.4");
            assert_eq!(url, "https://updates.example.com/agent-0.15.4");
            assert_eq!(
                sha256,
                "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
            );
            assert_eq!(signature, "3045022100deadbeef");
        }
        other => panic!("expected AgentUpdate, got {:?}", other),
    }
}

#[test]
fn reverse_golden_agent_deregistered() {
    let frame = decode_frame("go_control_agent_deregistered.bin");
    match frame {
        Frame::Control(ControlMessage::AgentDeregistered { reason }) => {
            assert_eq!(reason, "device deleted");
        }
        other => panic!("expected AgentDeregistered, got {:?}", other),
    }
}

#[test]
fn reverse_golden_restart_agent_min() {
    let frame = decode_frame("go_control_restart_agent_min.bin");
    match frame {
        Frame::Control(ControlMessage::RestartAgent { reason }) => {
            assert_eq!(reason, "");
        }
        other => panic!("expected RestartAgent, got {:?}", other),
    }
}

#[test]
fn reverse_golden_agent_deregistered_min() {
    let frame = decode_frame("go_control_agent_deregistered_min.bin");
    match frame {
        Frame::Control(ControlMessage::AgentDeregistered { reason }) => {
            assert_eq!(reason, "");
        }
        other => panic!("expected AgentDeregistered, got {:?}", other),
    }
}

#[test]
fn reverse_golden_request_hardware_report() {
    let frame = decode_frame("go_control_request_hardware_report.bin");
    assert!(matches!(
        frame,
        Frame::Control(ControlMessage::RequestHardwareReport)
    ));
}

#[test]
fn reverse_golden_request_device_logs() {
    let frame = decode_frame("go_control_request_device_logs.bin");
    match frame {
        Frame::Control(ControlMessage::RequestDeviceLogs {
            log_level,
            time_from,
            time_to,
            search,
            log_offset,
            log_limit,
            source,
            unit,
        }) => {
            assert_eq!(log_level, "");
            assert_eq!(time_from, "");
            assert_eq!(time_to, "");
            assert_eq!(search, "");
            assert_eq!(log_offset, 0);
            assert_eq!(log_limit, 0);
            assert_eq!(source, "");
            assert_eq!(unit, "");
        }
        other => panic!("expected RequestDeviceLogs, got {:?}", other),
    }
}

#[test]
fn reverse_golden_request_health_window() {
    let frame = decode_frame("go_control_request_health_window.bin");
    match frame {
        Frame::Control(ControlMessage::RequestHealthWindow { since_ts, limit }) => {
            assert_eq!(since_ts, 1_700_000_000);
            assert_eq!(limit, 12);
        }
        other => panic!("expected RequestHealthWindow, got {:?}", other),
    }
}

#[test]
fn reverse_golden_unknown_future_server_to_agent() {
    let frame = decode_frame("go_control_unknown_future_server_to_agent.bin");
    assert!(matches!(frame, Frame::Control(ControlMessage::Unknown)));
}

#[test]
fn reverse_golden_grant_backfill() {
    let frame = decode_frame("go_control_grant_backfill.bin");
    match frame {
        Frame::Control(ControlMessage::GrantBackfill { rate, deadline }) => {
            assert_eq!(rate, 500);
            assert_eq!(deadline, 1_700_003_600);
        }
        other => panic!("expected GrantBackfill, got {:?}", other),
    }
}

#[test]
fn reverse_golden_defer_backfill() {
    let frame = decode_frame("go_control_defer_backfill.bin");
    match frame {
        Frame::Control(ControlMessage::DeferBackfill {
            retry_after_secs,
            since_ts,
        }) => {
            assert_eq!(retry_after_secs, 30);
            assert_eq!(since_ts, 0, "a plain deferral asks for nothing again");
        }
        other => panic!("expected DeferBackfill, got {:?}", other),
    }
}

#[test]
fn reverse_golden_defer_backfill_since() {
    let frame = decode_frame("go_control_defer_backfill_since.bin");
    match frame {
        Frame::Control(ControlMessage::DeferBackfill {
            retry_after_secs,
            since_ts,
        }) => {
            assert_eq!(retry_after_secs, 17);
            assert_eq!(
                since_ts, 1_699_999_970,
                "a re-send request names where to send again from"
            );
        }
        other => panic!("expected DeferBackfill, got {:?}", other),
    }
}

#[test]
fn reverse_golden_live_window_stored() {
    let frame = decode_frame("go_control_live_window_stored.bin");
    match frame {
        Frame::Control(ControlMessage::LiveWindowStored { ts }) => {
            assert_eq!(ts, 1_700_000_040);
        }
        other => panic!("expected LiveWindowStored, got {:?}", other),
    }
}

#[test]
fn reverse_golden_metric_backfill_ack() {
    let frame = decode_frame("go_control_metric_backfill_ack.bin");
    match frame {
        Frame::Control(ControlMessage::MetricBackfillAck { tier, cursor }) => {
            assert_eq!(tier, BackfillTier::Rollup1m);
            assert_eq!(cursor, 1_700_000_060);
        }
        other => panic!("expected MetricBackfillAck, got {:?}", other),
    }
}

#[test]
fn reverse_golden_request_local_history() {
    let frame = decode_frame("go_control_request_local_history.bin");
    match frame {
        Frame::Control(ControlMessage::RequestLocalHistory {
            dim,
            from_ts,
            to_ts,
            max_points,
        }) => {
            assert_eq!(dim, "cpu.total");
            assert_eq!(from_ts, 1_699_990_000);
            assert_eq!(to_ts, 1_700_000_000);
            assert_eq!(max_points, 1000);
        }
        other => panic!("expected RequestLocalHistory, got {:?}", other),
    }
}

#[test]
fn reverse_golden_alert_answer() {
    let frame = decode_frame("go_control_alert_answer.bin");
    match frame {
        Frame::Control(ControlMessage::AlertAnswer { alert_id, reason }) => {
            assert_eq!(alert_id, "6f0e1c2a-8d3b-4a5e-9f7c-1b2d3e4f5a6b");
            assert_eq!(reason, AlertAnswerReason::Stored);
        }
        other => panic!("expected AlertAnswer, got {:?}", other),
    }
}

#[test]
fn reverse_golden_push_alert_rules() {
    // The fixture holds one rule per canonical metric name, then one per alias, so the server's
    // vocabulary and this crate's must be the same set.
    let frame = decode_frame("go_control_push_alert_rules.bin");
    let Frame::Control(ControlMessage::PushAlertRules {
        rules,
        device_hourly_ceiling,
    }) = frame
    else {
        panic!("expected PushAlertRules");
    };
    assert_eq!(rules.len(), RULE_METRICS.len() + RULE_METRIC_ALIASES.len());
    // The ceiling is a non-zero value, so a dropped field decodes differently.
    assert_eq!(
        device_hourly_ceiling, 37,
        "the customer's per-machine alert allowance must arrive with the rules"
    );

    let mut resolved: Vec<&str> = Vec::with_capacity(rules.len());
    for rule in &rules {
        let canonical = canonical_rule_metric(&rule.metric).unwrap_or_else(|| {
            panic!(
                "{} names {}, which this agent cannot resolve",
                rule.id, rule.metric
            )
        });
        resolved.push(canonical);
    }

    let mut canonical_seen: Vec<&str> = resolved.clone();
    canonical_seen.sort_unstable();
    canonical_seen.dedup();
    let mut expected: Vec<&str> = RULE_METRICS.to_vec();
    expected.sort_unstable();
    assert_eq!(
        canonical_seen, expected,
        "the server's vocabulary and this agent's must be the same set"
    );

    // The aliases ride at the end, in the same order the server sorts them.
    let mut aliases: Vec<(&str, &str)> = RULE_METRIC_ALIASES.to_vec();
    aliases.sort_unstable_by_key(|(alias, _)| *alias);
    for (offset, (alias, canonical)) in aliases.iter().enumerate() {
        let rule = &rules[RULE_METRICS.len() + offset];
        assert_eq!(&rule.metric, alias);
        assert_eq!(resolved[RULE_METRICS.len() + offset], *canonical);
    }

    // Every predicate the grammar states survives the wire, and the conjunction
    // the first rule carries arrives with its own predicate and window.
    for predicate in [
        RulePredicate::Instant,
        RulePredicate::Rate,
        RulePredicate::WindowMax,
        RulePredicate::WindowMean,
    ] {
        assert!(
            rules.iter().any(|rule| rule.predicate == predicate),
            "{predicate:?} never reached the fixture"
        );
    }
    assert_eq!(rules[0].comparator, AlertComparator::Gte);
    assert_eq!(rules[0].all.len(), 1);
    assert_eq!(rules[0].all[0].metric, "disk.queue_depth");
    assert_eq!(rules[0].all[0].comparator, AlertComparator::Gt);
    assert_eq!(rules[0].all[0].threshold, 8.0);
    assert_eq!(rules[0].all[0].clear, 4.0);
    assert_eq!(rules[0].all[0].predicate, RulePredicate::WindowMax);
    assert_eq!(rules[0].all[0].window_secs, 60);
    assert!(
        rules[1..].iter().all(|rule| rule.all.is_empty()),
        "only the first fixture rule carries a conjunction"
    );

    // Revisions start at 2 and severities cycle through all three values.
    let severities = [
        AlertSeverity::Critical,
        AlertSeverity::Warning,
        AlertSeverity::Info,
    ];
    for (offset, rule) in rules.iter().enumerate() {
        let want = u32::try_from(offset).expect("fixture index fits") + 2;
        assert_eq!(
            rule.version, want,
            "{} must arrive carrying the revision the server sent",
            rule.id
        );
        assert_eq!(
            rule.severity,
            severities[offset % severities.len()],
            "{} must arrive carrying how bad the server said it is",
            rule.id
        );
    }
}

#[test]
fn reverse_golden_set_maintenance_mode() {
    let frame = decode_frame("go_control_set_maintenance_mode.bin");
    match frame {
        Frame::Control(ControlMessage::SetMaintenanceMode { enabled }) => {
            assert!(enabled);
        }
        other => panic!("expected SetMaintenanceMode, got {:?}", other),
    }
}

#[test]
fn reverse_golden_desktop_frame() {
    let frame = decode_frame("go_desktop_frame.bin");
    match frame {
        Frame::Desktop(f) => {
            assert_eq!(f.sequence, 42);
            assert_eq!(f.x, 10);
            assert_eq!(f.y, 20);
            assert_eq!(f.width, 1920);
            assert_eq!(f.height, 1080);
            assert_eq!(f.encoding, FrameEncoding::Zstd);
            assert_eq!(f.data, vec![0xDE, 0xAD, 0xBE, 0xEF]);
        }
        other => panic!("expected Desktop, got {:?}", other),
    }
}
