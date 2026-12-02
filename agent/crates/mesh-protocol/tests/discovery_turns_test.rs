//! The inventory turn in both directions: the agent's request and capability the Go decoder reads,
//! the server's answers this decoder reads, and their bare shapes.

use mesh_protocol::*;
use std::collections::BTreeMap;
use std::path::PathBuf;

fn golden_dir() -> PathBuf {
    if let Ok(dir) = std::env::var("OPENGATE_GOLDEN_DIR") {
        return PathBuf::from(dir);
    }
    PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../../../testdata/golden")
}

fn golden_check(name: &str, data: &[u8]) {
    let path = golden_dir().join(name);
    if std::env::var("GENERATE_GOLDEN").is_ok_and(|v| v == "1") {
        std::fs::write(&path, data).unwrap();
        return;
    }
    let expected = std::fs::read(&path).unwrap_or_else(|e| {
        panic!(
            "golden {} missing, run GENERATE_GOLDEN=1: {e}",
            path.display()
        )
    });
    assert_eq!(data, &expected[..], "golden mismatch: {}", path.display());
}

fn decode_go_golden(name: &str) -> ControlMessage {
    let path = golden_dir().join(name);
    let bytes = std::fs::read(&path).unwrap_or_else(|e| panic!("reading {}: {e}", path.display()));
    let (frame, consumed) =
        Frame::decode(&bytes).unwrap_or_else(|e| panic!("decoder rejected {name}: {e:?}"));
    assert_eq!(consumed, bytes.len(), "{name} was not consumed whole");
    match frame {
        Frame::Control(msg) => msg,
        other => panic!("{name}: expected a control frame, got {other:?}"),
    }
}

fn decode_bare(kind: &str) -> ControlMessage {
    let map: BTreeMap<&str, &str> = [("type", kind)].into_iter().collect();
    let bytes = rmp_serde::to_vec_named(&map).expect("encode probe map");
    rmp_serde::from_slice(&bytes).expect("a bare shape decodes")
}

#[test]
fn request_discovery_slot_golden() {
    let frame = Frame::Control(ControlMessage::RequestDiscoverySlot);
    golden_check(
        "control_request_discovery_slot.bin",
        &frame.encode().unwrap(),
    );
}

#[test]
fn agent_register_with_discovery_turns_golden() {
    let frame = Frame::Control(ControlMessage::AgentRegister {
        capabilities: vec![AgentCapability::Discovery, AgentCapability::DiscoveryTurns],
        hostname: "contoso-laptop-12".to_string(),
        os: "linux".to_string(),
        arch: "x86_64".to_string(),
        version: "0.1.0".to_string(),
    });
    golden_check(
        "control_agent_register_discovery_turns.bin",
        &frame.encode().unwrap(),
    );
}

#[test]
fn go_grant_discovery_decodes() {
    assert_eq!(
        decode_go_golden("go_control_grant_discovery.bin"),
        ControlMessage::GrantDiscovery
    );
}

#[test]
fn go_defer_discovery_decodes_with_its_wait() {
    assert_eq!(
        decode_go_golden("go_control_defer_discovery.bin"),
        ControlMessage::DeferDiscovery {
            retry_after_secs: 45
        }
    );
}

#[test]
fn go_discovery_stored_decodes() {
    assert_eq!(
        decode_go_golden("go_control_discovery_stored.bin"),
        ControlMessage::DiscoveryStored
    );
}

#[test]
fn go_resend_discovery_decodes() {
    assert_eq!(
        decode_go_golden("go_control_resend_discovery.bin"),
        ControlMessage::ResendDiscovery
    );
}

#[test]
fn a_bare_deferral_decodes_as_ask_again_at_once() {
    assert_eq!(
        decode_bare("DeferDiscovery"),
        ControlMessage::DeferDiscovery {
            retry_after_secs: 0
        }
    );
}
