# Windows agent

Status: draft. It holds one question for Ivan, how CI proves release two's screen copy works; rounds 1 and 2 settled 2026-12-05, round 3 on 2026-12-09, 2026-12-14 and 2026-12-17, round 4 on 2026-12-18 and 2026-12-19.

## In one line

The agent runs on Windows: release one does everything the Linux agent does, release two adds the
user's screen, mouse, keyboard and chat; every Windows line is compiled before every commit and
tested on Windows by CI on every push, so the Windows code can never again sit uncompiled.

## Why, with the evidence

- The agent runs only on Linux. `platform.rs` names Linux as the one platform, and every trait
  falls back to its do-nothing version elsewhere
  ([ADR-006](../../docs/adr/ADR-006-platform-traits.md)).
- An earlier Windows attempt was deleted in `18c0d05d` (2026-08-06): a `platform-windows` crate of
  229 lines and 20 Windows branches across 7 files, which no CI job had ever compiled. The lesson
  this plan is built on: Windows code that CI does not build and test rots.
- The places a Windows agent plugs in survived that deletion and are live today:
  - the wire's host-log source value `windows` (`mesh-protocol/src/control.rs:686`), refused by
    name on Linux (`host_logs.rs:360`);
  - the server's operating-system name folding, `Windows 11 Pro` → `windows`
    (`server/internal/osutil/normalize_test.go:24`);
  - update manifests per operating system and processor
    ([ADR-121](../../docs/adr/ADR-121-agent-auto-update.md)), with an acceptance test that a Linux
    machine is never offered a Windows build (`server/tests/acceptance/agent_updates_test.go:73-85`);
  - the console's Desktop and Chat tabs and the agent's screen-capture loop
    (`session/relay.rs`), handed the do-nothing capture and input at `control_loop.rs:817-819`.
- The server already compiles for Windows: `GOOS=windows GOARCH=amd64 go build ./cmd/...` exits 0
  (2026-12-05).
- GitHub's `windows-2025` machine image carries PostgreSQL 17, Rust, Visual Studio 2022, LLVM 20
  and WiX 3.14 (actions/runner-images `Windows2025-Readme.md`). The repository is public, so
  Windows and Windows-on-ARM machines cost no CI minutes.
- This PC's Windows side, measured from WSL (2026-12-05): Windows 11 Pro build 26300 x64; WSL
  starts Windows programs, but without administrator rights; no Rust and no Microsoft C++ build
  tools there; a Windows program cannot open the WSL folder path; Windows Sandbox is not enabled;
  C: had 50.7 GB free.
- System-specific code today, counted by a search of the agent source (2026-12-05): 22 files call
  Linux-only interfaces; 31 system switches already sit inline in 11 of them (`relay.rs` 7,
  `ports.rs` 5); about 6 of the 22 use plain Unix facilities a later macOS port could share (the
  terminal, hanging a session up, file permissions, the update swap, the container commands), and
  about 16 read Linux-only sources (`/proc`, journald, systemd, dpkg/rpm, `/sys`).
- Measuring Windows-only code: compiled out on Linux, it has no line in `agent/lcov.info`, and the
  gauntlet's coverage guard counts a file with no record as having nothing to cover
  (`scripts/sonar-coverage-guard.sh:244-250`); `cargo-mutants` does not read compile switches, so a
  Linux run reports Windows-only functions as missed (mutants.rs, "Limitations"); Rust coverage does
  not work on Windows ARM64 (docs.ankiweb.net, testing coverage).
- How others lay out system code: every product checked keeps operating-system calls in a layer of
  their own. Rust's standard library refuses system switches outside its `sys` modules
  (`src/tools/tidy/src/pal.rs`); `mio` and `sysinfo` keep `unix` and `windows` modules, `sysinfo`
  with `unix/linux` and `unix/apple` under one shared Unix part; Datadog's agent keeps
  `pkg/util/winutil` and 270 `_windows.go` files, Chromium `base/win` (201 files) and
  `file_win.cc` beside `file_posix.cc`, Netdata `libnetdata/os` and a `windows.plugin`. Go and C++
  pick files by name, which is why those two also name files per system inside features; Rust picks
  whole modules. Windows-only features get places of their own everywhere: Datadog's
  `wincrashdetect` and `winproc` checks, Chromium's `chrome/browser/win`, RustDesk's `libs/scrap`
  capture library with its `dxgi` module.

## Decided (Ivan, modals; D1-D9 2026-12-05, D10-D14 2026-12-09, D15-D18 2026-12-14, D19-D22 2026-12-17, D23-D26 2026-12-18, D27-D33 2026-12-19)

| # | Decision | What it means here |
|---|---|---|
| D1 | **Parity first, desktop next** | Release one: a Windows service, its installer and updates, a PowerShell terminal, files, inventory, vitals, Event Log reads and the system-event rules. Release two: the logged-in user's screen, the technician's mouse and keyboard, and chat. |
| D2 | **Windows 10 1809 and newer** | Windows 10 version 1809 (build 17763) or newer, Windows 11, Windows Server 2019, 2022 and 2025. Builds for x64 and ARM64. No 32-bit build. The installer refuses anything older and names the reason. 1809 and Server 2019 are the floor of Windows' built-in terminal layer (`CreatePseudoConsole`, learn.microsoft.com). |
| D3 | **Windows runners plus cross-check** | `ci.yml` gains agent jobs on `windows-2025` (x64) and `windows-11-arm` (ARM64), which run as administrator. The gauntlet compiles and lints the Windows code from Linux with a pinned `cargo-xwin` before every commit. A Windows test failure shows only in CI. |
| D4 | **Unsigned, like Vector** | Release builds carry no code signature. Customers whose machines Intune or Group Policy manage install through them, where Smart App Control is off. |
| D5 | **System modules, Rust's way** | `mesh-agent-core` and `mesh-agent` each gain `src/sys/unix` (Linux-only parts in `src/sys/unix/linux`) and `src/sys/windows`, offering the same functions; shared code calls one name and the compiler picks the folder. Those folders only make the calls into the operating system; parsing and decisions stay in shared code, tested on Linux. A gauntlet check refuses system-specific code outside the `sys` folders and the platform crates. A later macOS port is `src/sys/unix/macos` in the same two crates. |
| D6 | **Leave Windows unmeasured** | The Linux mutation runs leave `**/sys/windows/**` and `crates/platform-windows/**` out by pattern. The Windows CI jobs run their tests with no coverage report; Windows code has no coverage figure. |
| D7 | **Agent's own tests only** | The Windows CI jobs run the agent's test suite, which installs and starts the real service on the CI machine. No end-to-end job runs a Windows agent against a real server. |
| D8 | **PowerShell command only** | The server serves `install.ps1` as it serves `install.sh`; the console shows a one-line command with the token filled in. Intune runs it as a custom program install, Group Policy as a start-up script. No MSI. |
| D9 | **platform-windows behind ADR-006** | `crates/platform-windows` implements ADR-006's screen, input and service traits and holds release two's chat window and the helper in the user's session. The agent asks at run time whether a desktop and a user exist, and hands in the real versions or the do-nothing ones. A later macOS port is `platform-macos` behind the same traits. |
| D10 | **Windows system account** | The service and every terminal session run as Windows' built-in system account (`LocalSystem`), the same reach as root on Linux (`install.sh` sets `User=root`). No password to keep; the data folder is closed to everyone but that account and administrators. MeshCentral's agent acts as the system account (Wazuh's MeshAgent detection write-up). |
| D11 | **Rename aside, then restart** | Windows renames a running program file but refuses to overwrite or delete it. The update renames `mesh-agent.exe` to its backup name, moves the checked new file in, writes the update marker and exits with an error code; the installer sets the service's failure actions so Windows' service manager restarts it on that exit. The watchdog and its 60-second rollback are the Linux ones (`main.rs` `start_update_watchdog`); rollback renames the backup back. go-update renames the running file aside the same way (its GitHub issue 14). |
| D12 | **Windows' log functions** | Log pulls query the Event Log through Windows' own functions (`EvtQuery`); the rules subscribe (`EvtSubscribe`) and keep the last record number read, so a restart resumes there. The Windows folder makes the calls; reading a record's fields stays in shared code, tested on Linux. Netdata's `windows-events.plugin` calls `EvtQuery` (`windows-events-query.c`), Fluent Bit's `winevtlog` input reads with `winevt.h`; MeshCentral's own agent has no Event Log reader and its community plugin starts PowerShell `Get-WinEvent` per read; NinjaOne's agent is closed and its docs do not say. |
| D13 | **Windows health set** | Windows' own health events, matched on source and number so translated Windows matches: unexpected restart (Kernel-Power 41), blue screen (BugCheck 1001), disk failing (Disk 7, 11, 29, 41, 51, 153 — NinjaOne's drive list), program hang (Application Hang 1002), low memory (Resource-Exhaustion-Detector 2004), firmware throttling (Kernel-Processor-Power 37), and the per-service count from services ending unexpectedly (Service Control Manager 7031, 7034). From NinjaOne's monitoring playbook and condition templates and Microsoft's event 41 guidance; Netdata ships no Event Log rules. Security events (failed sign-ins, new administrators, cleared log, firewall stopped) are not in the set. |
| D14 | **Windows' disk counters** | Disk performance reads each physical disk's operation count, time and waiting operations from Windows' disk counters once a sample; shared code turns two readings into time per operation and operations waiting and reports the worst disk of each, as ADR-065 does on Linux. Netdata's Windows plugin and Prometheus' `windows_exporter` read the same PhysicalDisk counters. |
| D15 | **Same commands on Windows** | Container discovery runs the same `docker ps` and `podman ps` as Linux; `discovery/containers.rs` already reads a missing command as no containers. Docker Desktop's pipes let the system account in; Podman's machine belongs to one user, so Podman lists nothing there. Datadog's agent reads the same engine. No Windows-only code. |
| D16 | **Ask the firmware** | The agent sends Intel's management messages to the engine and reads AMT's real setup state: not set up, set up with the user's consent, or set up fully. MeshCentral's MeshCmd reads it the same way. About 300 lines. |
| D17 | **Same as Linux** | No check of Windows' machine identifier. `install.ps1` takes `-Fresh` as `install.sh` takes `--fresh`; copies made without it share one device, and the device page already says to reinstall one ([ADR-128](../../docs/adr/ADR-128-machine-identity-lifecycle.md)). Atera, Datto and Liongard tell customers to clear the agent's identity before imaging. |
| D18 | **Built-in PowerShell, no profile** | The terminal starts `powershell.exe -NoProfile` (Windows PowerShell 5.1, present on every supported Windows) as the system account; the technician can type `pwsh` for PowerShell 7 where it is installed. Intune runs its scripts in 5.1. |
| D19 | **Ask the firmware on both** | Linux asks the engine too: the messages and their reading sit in shared code, tested on Linux with recorded engine answers; `sys/unix/linux` opens `/dev/mei0` and `sys/windows` opens Intel's driver. The inventory carries the setup state beside the version, behind a declared capability ([ADR-042](../../docs/adr/ADR-042-control-protocol-compatibility.md)), and the console shows it. Intel's open-source `rpc-go` runs one `amtinfo` on both systems. |
| D20 | **Check and stop early** | `install.ps1` reads `SmartAppControlState` from `Get-MpComputerStatus` before downloading; on `On` it stops, names the cause and points to Intune or Group Policy; a missing field lets it go ahead. The installer's test covers on, off and evaluation, since CI's runners have the setting off. Trend Micro names Smart App Control as a cause of blocked agent installs. |
| D21 | **No limit in release one** | The Windows agent's processor and memory at rest are measured once on both Windows CI machines and written into the release notes; no CI job fails on them. NinjaOne publishes 0.926% of processor and 33 MB at rest; no remote management agent was found holding itself to a tested limit. |
| D22 | **Fold into existing records** | ADRs 006, 008, 046, 052, 065, 068, 121 and 128 each gain a Windows paragraph. The supported versions (D2) and the unsigned release (D4), the only decisions with no record to join, go in one short new ADR. |
| D23 | **System account in session** | The service copies `winlogon.exe`'s token in the target session and starts the screen helper there with it. Before each picture the helper switches to the screen taking input, so the UAC prompt, the lock screen and the sign-in screen with nobody signed in all show; Ctrl+Alt+Del goes through `SendSAS`. RustDesk (`windows.cc` `GetLogonPid`, `LaunchProcessWin`) and MeshAgent (`kvm.c` `OpenInputDesktop`, `SetThreadDesktop`, `SendSAS`) do the same. About 150 lines. Rejected: the user's own token, under which Quick Assist shows the UAC prompt black (Microsoft Q&A 238459). |
| D24 | **The console only** | The Desktop tab always shows the console session, the one at the physical screen; Remote Desktop users are out of its reach, and a server nobody sits at shows its sign-in screen (through D23). No wire change; about 20 lines. Rejected: a session picker (RustDesk `get_available_sessions`, TSplus 4.2) and console-else-Remote-Desktop (RustDesk's default). |
| D25 | **Duplication with GDI fallback** | The helper copies each monitor with Windows' desktop duplication, restarting it after a screen switch and drawing the pointer in; where duplication fails to start it copies with GDI. RustDesk's `libs/scrap/src/dxgi/mod.rs` falls back to `gdi.rs` the same way; MeshCentral copies with GDI (`tile.cpp`) and its duplication code is commented out (`kvm.c`). No published speed comparison exists, so release two's capture step measures processor use once on both Windows CI machines, with no limit, as D21 does. About 300 lines. |
| D26 | **One monitor, with a switch** | The agent lists its monitors, each with its size and place, in a new message behind a declared capability ([ADR-042](../../docs/adr/ADR-042-control-protocol-compatibility.md)); the Desktop tab shows a button per monitor when there are two or more, and mouse positions are relative to the chosen one. The message gets a golden file pair, since a dropped monitor size shows a wrong picture without any error. The helper declares per-monitor display-scaling awareness, so pictures and clicks use the screen's real pixels (Microsoft's per-monitor v2). AnyDesk, MeshCentral (`kvm.c` `SCREEN_SEL`, per display or all) and RustDesk switch monitors this way. About 150 lines. |
| D27 | **Chat window in a session** | The service starts a second small program with the signed-in user's token (`WTSQueryUserToken`), which draws the chat window; `ChatMessage` travels over the open session as today, so the wire does not change. No transcript is kept; with nobody signed in there is no chat. About 250 lines in `platform-windows`. RustDesk starts its connection window as the user (`run_as_user`, `src/server/connection.rs`). Rejected: chat from the device page with no session (NinjaOne Chat, Windows-only at launch, transcripts in Activities and the ticket), a browser page (MeshCentral's messenger), and one-way message boxes (Datto's `WTSSendMessage`). |
| D28 | **Neither ask nor tell** | A Desktop session starts with no prompt and no bar on the user's screen, as terminal and files do today. Rejected: a per-customer ask, notice or silent setting (NinjaOne's confirmation with a timeout, MeshCentral's per-group setting with a 30-second default in `meshcore.js` `consentTimeout`) and an always-on bar. |
| D29 | **Button, setting put back** | A Desktop tab button sends the three Ctrl+Alt+Del `KeyPress` messages the wire already carries. The agent spots the combination, sets `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System` `SoftwareSASGeneration` to let services raise it, calls `SendSAS`, and restores the value it found, deleting it if it was absent. RustDesk's `src/platform/windows.rs` `send_sas` does exactly this; MeshCentral's `kvm_setupSasPermissions` sets 3 and leaves it. About 60 lines in the agent and 15 in the console. |
| D30 | **Key places, as today** | `KeyCode`'s 103 values, the browser's physical key codes, map to Windows scan codes, and the user's own keyboard layout decides the letter. No wire change; about 120 lines. RustDesk's map mode works this way. Rejected: letters plus key places (RustDesk's translate mode, in beta). |
| D31 | **Named pipe with access rules** | The service creates each helper's named pipe with access rules: the screen helper's lets in the system account alone, the chat window's the system account and the signed-in user; each pipe is first-instance only, and each side asks Windows who holds the other end (`GetNamedPipeClientProcessId`, `GetNamedPipeServerProcessId` and its session) before trusting it. A test keeps another account's program refused, since a rule that is too loose still works for the helper and fails nothing. About 200 lines. RustDesk's `src/ipc/windows.rs` added the access rules and the server-side check in PR 16755; NinjaOne publishes nothing on its helper, and its 2021 flaw CVE-2021-26274 was a data folder Users could write, which D10's folder rule covers. Rejected: an unnamed pipe handed over at start (MeshAgent's `ILibProcessPipe`). |
| D32 | **Start with each session** | The screen helper starts when the Desktop tab opens and stops when it closes; a sign-out mid-session moves it to the new console session on the service's session-change notice. The chat window follows the same rule. MeshAgent restarts its helper per connection (`kvm_relay_restart`). Rejected: a helper always running (RustDesk's `--server`). |
| D33 | **Remove in plan's first commit** | `RequestChatToken` and `ChatTokenResponse`, named only in `mesh-protocol` `control.rs` and by no Go, web or golden file, are deleted in step 1. Ivan's yes covers the rule that a fix rides the plan. |

## Scope

### Release one — parity with the Linux agent

Everything the Linux agent does today, on Windows, and nothing it does not:

| Capability | Linux today | Windows in release one |
|---|---|---|
| Runs as a service | systemd unit, `sd_notify`, `User=root` | Windows service under the system account (D10), registered with the Windows service manager, started at boot, restarted by it after a crash or an error exit (`platform-windows`, D9) |
| Install | `install.sh` served by the server | `install.ps1` served by the server (D8), stopping first where Smart App Control is on (D20) |
| Enrol, renew, reinstall, start over | [ADR-128](../../docs/adr/ADR-128-machine-identity-lifecycle.md) | the same, `-Fresh` for `--fresh` (D17), with the install note and identity in a folder only the service and administrators can read |
| Updates and rollback | rename over the binary, systemd restarts it | rename the running binary aside, move the new one in, exit; the service manager restarts it; the same watchdog and rollback (D11) |
| Terminal | `portable-pty` shell, hung up like a dropped SSH connection | `powershell.exe -NoProfile` under the system account (D18) through Windows' terminal layer, which `portable-pty` already supports; closing the session ends the shell and everything it started |
| Files | list, download, view up to 1 MiB | the same over every drive letter |
| Hardware inventory | SMBIOS UUID from `/sys` | the same identifier from the firmware table Windows exposes |
| Discovery | `dpkg`/`rpm`, systemd units, `/proc/net`, `docker ps` | installed programs from the registry, services from the service manager, listening ports from Windows' connection tables, containers through the same `docker ps` and `podman ps` (D15) |
| Vitals | 24-series contract, [ADR-065](../../docs/adr/ADR-065-vitals.md) | processor, memory, fullest volume, network; stall readings absent, as ADR-065 already requires off Linux; disk performance from Windows' disk counters (D14) |
| Endpoint logs | `journalctl`, the agent's own files | the Windows Event Log through Windows' log functions, and the agent's own files (D12) |
| System-event rules | four curated Linux rules plus a per-service count, [ADR-068](../../docs/adr/ADR-068-system-event-rules.md) | the Windows health set over a subscription to the Event Log (D12, D13) |
| Removal | the machine removes itself when its device is deleted | the same: service, files, data and the Programs list entry |
| Intel AMT detection | MEI device node and `fw_ver`; asks the engine for its setup state once D19 lands | the engine asked through Intel's driver, its answer read by the shared code Linux uses (D16, D19) |

### Release two — the screen

The logged-in user's screen in the Desktop tab, the technician's mouse and keyboard, and chat
with the person at the machine, all in `platform-windows` (D9):

| Capability | Windows in release two |
|---|---|
| Screen | a helper started in the console session with the system account's token (D23, D24), copying each monitor with desktop duplication and GDI where it fails (D25), started and stopped with each Desktop session (D32) |
| Secure screens | the UAC prompt, the lock screen and the sign-in screen with nobody signed in, through the helper's switch to the screen taking input (D23) |
| Monitors | a button per monitor in the Desktop tab, positions relative to the chosen one, real pixels under display scaling (D26) |
| Mouse and keyboard | the browser's physical key codes mapped to scan codes, the user's layout deciding the letter (D30); a Ctrl+Alt+Del button (D29) |
| Chat | a chat window started as the signed-in user, over the open session, no transcript (D27) |
| The user's view | no prompt and no bar (D28) |
| Helper and service | a named pipe per helper with access rules, each end checking the other (D31) |

The capture loop paces at 100 ms, about ten pictures a second (`relay.rs` `capture_loop`), on
Windows as on Linux.

### Outside this plan, by D1

Parity means only what the Linux agent does. These are not built here, and each would need a plan
of its own: patching and Windows Update control, a pending-restart flag, running scripts as a job,
a tray icon, antivirus exclusion set-up by the agent, a fallback when the network blocks the
agent's UDP connection, an MSI package (D8), macOS. For macOS, D5 and D9 leave one folder per
crate and one platform crate to add; Apple's signing, which a macOS build needs, is outside D4.

## What exists and how it works together

- **Machine** — one row in the device list. Gains `os = windows` and `arch = amd64 | arm64`
  through the registration it already sends.
- **Agent binary** — `mesh-agent.exe`, one file per processor, built with Microsoft's C runtime
  linked in, so no runtime installer is needed on the machine (the zero-manual-install rule).
- **Windows service** — the agent registered with Windows' service manager: starts at boot,
  restarted after a crash, stopped and started by the installer and the updater.
- **Program folder** — where the binary lives, writable only by administrators.
- **Data folder** — identity, the server's authority, the update key, the install note, the local
  history store and the agent's own logs; readable only by the service and administrators.
- **Install command** — what a technician pastes into an administrator PowerShell, carrying an
  enrollment token; it fetches `install.ps1` from the server (D8).
- **System folders** — `src/sys/unix`, `src/sys/unix/linux` and `src/sys/windows` in
  `mesh-agent-core` and `mesh-agent`: the only places outside the platform crates that call the
  operating system (D5).
- **Platform crates** — `platform-linux` (systemd notifications) and `platform-windows` (the
  service, and in release two the screen, input, chat window and session helper), each behind
  ADR-006's traits (D9).
- **Release assets** — two Windows files per release beside the Linux ones, each with its SHA-256
  file; `server/internal/updater/github.go` lists the platforms it turns into manifests and gains
  the two Windows ones.
- **Update manifest** — `windows-amd64` and `windows-arm64`, signed by the server's update key as
  today.
- **Event Log** — Windows' own record of what happened, read for log pulls and for the rules.
- **Terminal session** — a PowerShell process inside a Windows pseudo-console, tied to the session
  so that ending one ends the other.
- **Release two adds** a helper process inside the logged-in user's session, because a service runs
  in a session with no desktop of its own and cannot see the user's screen (Microsoft's session 0
  isolation).

## Where it fits: components and what changes

| Component | Change |
|---|---|
| `agent/crates/mesh-agent-core` | gains `src/sys/unix`, `src/sys/unix/linux` and `src/sys/windows`; the system-specific parts of its Linux files and their 31 inline switches move into `src/sys/unix` (D5); the engine's AMT messages and their reading join `amt_detect.rs` as shared code (D19) |
| `agent/crates/mesh-agent` | the same `sys` folders for the service entry point, data and program paths, the Event Log reader and the update swap |
| `agent/crates/platform-windows` (new) | the Windows service lifecycle; in release two the screen, input, chat window and session helper (D9) |
| `agent/Cargo.toml`, `deny.toml` | Windows-only dependencies behind `cfg(windows)`, held by `cargo deny` and the dependency check |
| `agent/.cargo/mutants.toml`, `scripts/lib/mutation-shards.sh`, `.github/workflows/mutation.yml` | the Linux runs leave `**/sys/windows/**` and `crates/platform-windows/**` out (D6); shard entries follow the files moved into `sys/unix` |
| `server/internal/updater/github.go` | two more platforms |
| `server/internal/api` + `api/openapi.yaml` | the `install.ps1` endpoint; the device's AMT setup state (D19) |
| `agent/crates/mesh-protocol`, `server/internal/protocol`, `testdata/` golden files | the inventory's AMT setup state beside its version, behind a declared capability (D19, ADR-042); release two's monitor list, behind its own capability, with a golden file pair (D26); `RequestChatToken` and `ChatTokenResponse` removed from `control.rs` (D33) |
| `web/src/features/remote-desktop` | release two's monitor buttons (D26) and Ctrl+Alt+Del button (D29) |
| `web/src/features/agent-setup` | a Windows tab beside the Linux command |
| `web/src/features/devices` | the AMT setup state on the device page (D19) |
| `.github/workflows/ci.yml` | Windows x64 and ARM64 agent jobs; `merge-to-main` waits on them |
| `.github/workflows/release-agent.yml` | two Windows builds, on Windows machines |
| `scripts/precommit-gauntlet.sh`, `scripts/lib/tool-versions.sh` | the Windows cross-check and its pinned `cargo-xwin` (D3); the system-code check (D5) |
| `docs/product` | Agent Deployment, Agent Updates, Device Health, Endpoint Logs, Alerts and Rules gain their Windows facts |
| `docs/architecture/Platform-Abstraction.md` | the `sys` folders and the Windows column |
| `docs/infrastructure/CI-Pipeline.md` | the Windows jobs, the cross-check and the system-code check |
| ADRs | 006, 008, 046, 052, 065, 068, 121 and 128 each gain a Windows paragraph; one short new ADR holds the supported versions and the unsigned release (D22) |

Untouched: the wire protocol and its golden files but for D19's AMT setup state, D26's monitor
list and D33's removal (Windows speaks the messages Linux speaks), the server image, staging and its two Linux machines, `cd.yml`, `build-image.yml`, the load-test
harness, and every timed workflow except mutation's leave-out list.

## Hard constraints

- Shared code holds no system-specific code; it sits only in the `sys` folders and the platform
  crates, refused elsewhere by the gauntlet (D5).
- Windows code makes the calls and nothing more. A parse, a decision or a limit lives in shared
  code and is tested on Linux, because Windows code is unmeasured (D6).
- Every test of Windows code runs on both Windows CI machines, with no skip marker; the Linux test
  run is unchanged ([`tests-determinism.md`](../rules/tests-determinism.md)).
- A test exercises the shipped code and mocks only a real outside boundary; no seam exists only for
  a test ([`test-value.md`](../rules/test-value.md)).
- Failing test first ([`tdd.md`](../rules/tdd.md)); comments as the comment rule requires; docs
  describe live state only.
- Every new tool is pinned once in `tool-versions.sh`; `runs-on:` names an image (`windows-2025`,
  `windows-11-arm`), never a moving tag.
- Logs are read through the operating system's own interfaces with no log library linked
  ([ADR-046](../../docs/adr/ADR-046-logs-stay-on-the-machine.md)).
- A reading Windows cannot give is reported absent, never invented
  ([ADR-065](../../docs/adr/ADR-065-vitals.md)).
- No fault-injection code in the shipped binary ([ADR-055](../../docs/adr/ADR-055-fault-injection.md)).
- The wire protocol changes only behind declared capabilities, and only where D19 and D26 say
  ([ADR-042](../../docs/adr/ADR-042-control-protocol-compatibility.md)).
- An interface is added only where ADR-020 says one is earned: the run-time choice between real
  and do-nothing in D9 earns ADR-006's traits; the `sys` folders add none
  ([ADR-020](../../docs/adr/ADR-020-module-boundaries.md)).
- The agent listens on no port; it only dials out.

## Non-functional requirements

- **Speed and footprint** — no limit in release one (D21): the Windows agent's processor and
  memory at rest are measured once on both Windows CI machines and written into the release notes.
  The `sys` folders and the platform crates are picked when compiling; only the release-two choice
  between real and do-nothing capture happens at run time, once per session.
- **Security** — the service and terminal under the system account (D10); the data folder closed to everyone but the
  service and administrators; the install note deleted once used; the binary checked against its
  SHA-256 at install and against the server's signature at update; the terminal's reach equal to
  what the service account holds, and every session audited as today.
- **Upkeep** — every Windows line compiled and linted before each commit (D3) and tested on both
  Windows machines on each push; no coverage or mutation figure for Windows code (D6), so the
  Windows folders stay thin by the constraint above.

## Windows edge cases a technician meets

Each is handled in the step named, or held as a question.

1. **Antivirus quarantines the unsigned agent** (D4). The install command checks the service is
   running after it starts it, and says so when it is not; the install guide explains adding an
   exclusion. Step 3.
2. **Smart App Control blocks the agent** on an unmanaged Windows 11 PC (D4). The install command
   reads its state before downloading, and where it is on stops, names the cause and points to
   Intune or Group Policy (D20). Step 3.
3. **An ARM64 laptop runs the install command in x64 PowerShell.** Emulated PowerShell reports the
   processor as x64; the command reads the machine's native processor, so an ARM64 laptop gets the
   ARM64 build. Step 3.
4. **A 32-bit PowerShell on a 64-bit machine** sees redirected registry and program paths. The
   command and the agent read the 64-bit views, and discovery reads both the 64-bit and the 32-bit
   lists of installed programs. Steps 3 and 6.
5. **A machine built from a cloned image** carries another machine's identity
   ([ADR-128](../../docs/adr/ADR-128-machine-identity-lifecycle.md)). As on Linux, copies share one
   device until one is reinstalled with `-Fresh`, and the device page says so (D17). Step 3.
6. **Patch Tuesday restarts forty machines at once.** The service starts at boot and reconnects;
   the server's sign-in line ([ADR-131](../../docs/adr/ADR-131-sign-in-line.md)) takes the wave.
   Step 3's acceptance includes a restart of the service.
7. **A laptop sleeps or hibernates**, and Windows' fast start-up turns shut-down into hibernation.
   The agent treats the gap as a network outage: it reconnects and catches up from its local store
   ([ADR-052](../../docs/adr/ADR-052-agent-local-store.md)). Step 7.
8. **Someone stops or kills the service.** The service manager restarts it after a crash; a
   deliberate stop by an administrator stands, as `systemctl stop` does on Linux. Step 3.
9. **A non-English Windows.** Event messages and service display names are translated, so the
   Windows rules match on the event's source and number, never its text. Step 9.
10. **The Event Log was cleared or wrapped round.** The rule cursor finds its record gone and
    starts from the oldest record still there, counting the gap. Step 9.
11. **Long paths, non-Latin names, network shares, a drive locked by BitLocker.** Files use
    Windows' wide-character paths with the long-path prefix; a locked or vanished drive reports
    absent in vitals and refuses by name in files. Steps 5 and 7.
12. **A file in use by another program.** A download that cannot open it refuses with Windows'
    reason. Step 5.
13. **Antivirus holds the old binary open during an update.** The swap fails before anything is
    replaced, the old binary keeps running, and the update reports why. Step 10.
14. **The user uninstalls the agent from Settings.** The service and files go; the device stays in
    the console, offline, as on Linux when the unit is removed by hand. Step 11.
15. **Release two only:** the UAC prompt on the secure desktop, the lock screen and no one signed
    in show through the helper's switch to the screen taking input (D23); several Remote Desktop
    users on one server leave the Desktop tab on the console session (D24); a sign-out mid-session
    moves the helper to the new console session (D32); Server Core with no desktop at all gets the
    do-nothing capture and the console shows no Desktop tab (D9).

## How it meets CI, CD and the timed jobs

- **Every push to `dev`** runs the Windows x64 and ARM64 agent jobs beside the Linux ones;
  `merge-to-main` waits on them, so a Windows break holds back `main` exactly as a Linux one does.
- **Before every commit** the gauntlet compiles and lints the Windows code from Linux (D3) and
  refuses system-specific code outside the `sys` folders and platform crates (D5). Its Linux test
  run, coverage and Sonar scan are unchanged.
- **A release tag** builds the two Windows files on Windows machines in `release-agent.yml`; the
  agent-change gate (`release-agent-gate.sh`) already reads `agent/**`; the server's manifest sync
  picks the Windows assets up by name.
- **CD and staging** are untouched: the server image stays Linux, staging's two machines stay
  Linux, and no deploy step reads a Windows file.
- **The nightly review** reads the new CI jobs' findings with the rest, as it reads every CI job.
- **Timed jobs**: the load-test harness speaks the protocol from Go, whatever the machine's system,
  so the perf, soak and load legs are unaffected; the mutation legs leave the Windows folders out
  (D6).
- **Dependabot and the dependency check** cover the new crates and the pinned `cargo-xwin` through
  the manifests they already read.

## Steps

Release one. Each step is a commit of its own, through `/refactor` and the gauntlet, and each ends
with its acceptance passing on both Windows CI machines from step 2 on.

1. **System folders on Linux.** Create `src/sys/unix` and `src/sys/unix/linux` in
   `mesh-agent-core` and `mesh-agent`; move the system-specific parts of the 22 files and the 31
   inline switches there, with no change in behaviour; add the gauntlet check (D5); move the
   mutation shard entries with the files; delete `RequestChatToken` and `ChatTokenResponse`
   (D33). Done when the Linux tests, mutation shards and coverage
   pass unchanged, and the check refuses a probe switch placed in a shared file.
2. **Windows compiles, and CI holds it.** `src/sys/windows` with every function answering
   "unsupported", `platform-windows` with a service that starts and stops and does nothing else,
   the two CI jobs, the gauntlet's cross-check, and the Linux mutation runs leaving the Windows
   folders out (D6). Done when both CI jobs pass on `dev`, and a deliberate break in a Windows-only
   line fails the gauntlet.
3. **Install, enrol, run.** `install.ps1` and its endpoint, the console's Windows tab, the service
   under the system account (D10) with failure actions that restart it after a crash or an error
   exit (D11), the program and data folders and their permissions, enrolment, reinstall and
   `-Fresh` (D17), and the Smart App Control check (D20). Done when the agent's tests on both machines register the real service, enrol
   against the stand-in server the agent suite's harness already starts
   (`agent/crates/mesh-agent/tests/harness/mod.rs`), survive a restart of the service, and keep
   the device number on a second install, and the installer's test sees the command stop when the
   setting reads on and go ahead when it reads off or evaluation.
4. **Terminal.** `powershell.exe -NoProfile` in a pseudo-console (D18); typed-ahead keys kept in order; ending the session
   ends the shell and every process it started. Done when a session runs a command, and a process
   started from it is gone after the session closes.
5. **Files.** Every drive, paged listings, downloads, the 1 MiB view. Done when a listing of a
   folder of 1,000 files pages through, and a long path and a locked file each give their answer.
6. **Inventory and discovery.** Firmware identifier, installed programs from both registry views,
   services, listening ports, containers through the same commands as Linux (D15), and AMT's setup
   state asked of the engine on both systems (D16, D19). Done when each reads the CI machine's known
   contents: PostgreSQL in the programs and services, and its port once it is started; no
   containers on a machine without Docker; each recorded engine answer reads as its state in
   shared tests on Linux, and a machine with no engine reports AMT absent.
7. **Vitals.** Processor, memory, fullest volume, network and disk performance from Windows' disk
   counters (D14). Done when a minute reports each within the 24-series contract, disk time per
   operation and operations waiting come from the worst disk, a counter that goes backwards
   reports absent (shared code, tested on Linux), and the stall readings arrive absent.
8. **Endpoint logs.** Event Log queries through Windows' log functions (D12). Done when a log pull
   returns System log records filtered by level, time and source, paged under the message ceiling
   and redacted.
9. **System-event rules.** The Windows health set (D13) over an Event Log subscription that keeps
   the last record number read (D12). Done when each rule fires on a recorded Windows event of
   its source and number in shared tests on Linux — so a mistyped number cannot sit silent — and
   on both Windows machines an event the test writes to the Event Log reaches the matcher through
   the subscription and raises an alert with its evidence.
10. **Updates.** Release builds, manifests, the rename-aside swap, the restart by the service
    manager and the rollback (D11). Done when a pushed build replaces the running one and a build
    that cannot connect is rolled back.
11. **Removal.** Done when deleting the device leaves no service, program folder, data folder or
    Programs list entry.
12. **Docs, ADRs and the phases row.** Each ADR in the component table gains its Windows paragraph
    and one short new ADR holds the supported versions and the unsigned release (D22); the
    footprint at rest is measured once on both Windows machines for the release notes (D21). Done
    when every page and ADR in the component table states what is true with Windows, and this plan
    is removed with its row.

Release two's steps are written once the open question below settles.

## Open questions

Round 3, settled 2026-12-09: R3-1 → D10, R3-2 → D11, R3-3 → D12, R3-4 → D13, R3-5 → D14.
R3-12 was a fact, not a choice: the agent suite's harness already runs a stand-in server,
enrolment endpoint and service manager in Rust, so the Windows tests enrol against it (step 3).

Round 3, settled 2026-12-14 and 2026-12-17: R3-6 → D15 (containers) and D16 (AMT), D16's Linux
follow-up → D19, R3-9 → D17, R3-10 → D18, R3-11 → D20, R3-7 → D21, R3-8 → D22.

R3-13 was a fact, not a choice: SonarSource's Rust analyzer (`sonar-rust`, its `LcovSensor` and
`CoverageUtils.saveCoverage`) saves line hits only for the files an LCOV report names, and its
`RustSensor.saveMeasures` saves no executable-line figure. A `sys/windows` file absent from
`agent/lcov.info` therefore has no coverage figure and is never counted uncovered, as the trait-only
`edge-tsdb/src/substrate.rs` shows on `main` (`ncloc` 12, no `lines_to_cover`). Step 2 needs no
fallback.

Round 4, settled 2026-12-18 and 2026-12-19: the helper in the user's session → D23; which session →
D24; how capture is done → D25; monitors and display scaling → D26; how chat appears → D27; asking
or telling the user → D28; Ctrl+Alt+Del → D29; the keyboard → D30; how the service and its helpers
talk → D31; when the helper runs → D32; the unused chat-token messages → D33.

Still open:

- **How CI proves the screen copy works.** It is not known whether GitHub's `windows-2025` and
  `windows-11-arm` runners have a signed-in desktop session to copy; GitHub states nothing, and
  Microsoft added an interactive mode to Azure DevOps' hosted agents. A hand-run diagnostic step on
  both runners lists their sessions and takes one screenshot; the question goes to Ivan with its
  result.
