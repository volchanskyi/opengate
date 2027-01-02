# Windows agent

Status: draft. Nothing is left open in it; it waits for Ivan's yes before it goes active. Rounds 1 and 2 settled 2026-12-05, round 3 on 2026-12-09, 2026-12-14 and 2026-12-17, round 4 on 2026-12-18 and 2026-12-19, round 5 on 2026-12-21, round 6 on 2026-12-22, round 7 on 2026-12-31.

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
- GitHub offers Windows 11 only on ARM (`windows-11-arm`) and Windows Server only on x64
  (`windows-2025`, `windows-2022`); `windows-2019` is no longer in GitHub's runner list, and there is
  no Windows 10 image. Windows 11 24H2 and Server 2025 share build 26100 (D35, D37).
- GitHub's x64 Windows jobs land on Intel and AMD processors alike, with no setting to choose: the
  x64 jobs of this repository since 2026-12-01 ran about 52% Intel and 48% AMD (D36).
- The agent's lock file pulls `ring` 0.17.14, which compiles C through `cc`, so the Linux
  cross-check needs Microsoft's C runtime and Windows headers, which `cargo-xwin` downloads only once
  their licence is accepted (`XWIN_ACCEPT_LICENSE`, cargo-xwin README) (D38).
- GitHub documents no desktop on its Windows runners. Other projects report that a job's steps on
  the x64 runners run in a signed-in desktop of 1024 by 768 (session 2, user `runneradmin`), and
  take screenshots there (the simee project's GitHub issue 2071). On `windows-11-arm` a first-run
  screen and terminal windows opened by GitHub's own set-up take the keyboard, and the
  runner-images report of it (issue 14049) was closed as not planned (the eileen project's pull
  request 24) (D44).
- This PC's Windows side, measured from WSL (2026-12-05): Windows 11 Pro build 26300 x64; WSL
  starts Windows programs, but without administrator rights; no Rust and no Microsoft C++ build
  tools there; a Windows program cannot open the WSL folder path; Windows Sandbox is not enabled;
  C: had 50.7 GB free.
- System-specific code today, counted by a search of the agent source (2026-12-05): 22 files call
  Linux-only interfaces; 31 system switches already sit inline in 11 of them (`relay.rs` 7,
  `ports.rs` 5); about 6 of the 22 use plain Unix facilities a later macOS port could share (the
  terminal, hanging a session up, file permissions, the update swap, the container commands), and
  about 16 read Linux-only sources (`/proc`, journald, systemd, dpkg/rpm, `/sys`).
- The console's Files tab writes `/` as the folder separator in six places
  (`FileManagerView.tsx` lines 34, 47, 53, 58 and 67, `use-file-manager.ts` lines 114 and 160), so a
  Windows path would show as `/C:/Users` (D40).
- `install.sh` downloads and restarts the agent on every run; its token probe uses up no token
  (`handlers_enroll.go:43`). A Group Policy start-up script runs at every boot (D42).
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

## Decided (Ivan, modals; D1-D9 2026-12-05, D10-D14 2026-12-09, D15-D18 2026-12-14, D19-D22 2026-12-17, D23-D26 2026-12-18, D27-D33 2026-12-19, D34-D39 2026-12-21, D40-D43 2026-12-22, D34 and D44 2026-12-31)

| # | Decision | What it means here |
|---|---|---|
| D1 | **Parity first, desktop next** | Release one: a Windows service, its installer and updates, a PowerShell terminal, files, inventory, vitals, Event Log reads and the system-event rules. Release two: the logged-in user's screen, the technician's mouse and keyboard, and chat. |
| D2 | **Windows 10 1809 and newer** | Windows 10 version 1809 (build 17763) or newer, Windows 11, Windows Server 2019, 2022 and 2025. Builds for x64 and ARM64. No 32-bit build. The installer refuses anything older and names the reason. 1809 and Server 2019 are the floor of Windows' built-in terminal layer (`CreatePseudoConsole`, learn.microsoft.com). CI tests three of them (D35); Windows 10 and Server 2019 are supported untested. |
| D3 | **Windows runners plus cross-check** | `ci.yml` gains agent jobs on the three Windows machines of D35, which run as administrator. The gauntlet compiles and lints the Windows code from Linux with a pinned `cargo-xwin` for both processors before every commit (D38). A Windows test failure shows only in CI. |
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
| D21 | **No limit in release one** | The Windows agent's processor and memory at rest are measured once on the Windows CI machines and written into the release notes; no CI job fails on them. NinjaOne publishes 0.926% of processor and 33 MB at rest; no remote management agent was found holding itself to a tested limit. |
| D22 | **Fold into existing records** | ADRs 006, 008, 046, 052, 065, 068, 121 and 128 each gain a Windows paragraph. The supported versions (D2) and the unsigned release (D4), the only decisions with no record to join, go in one short new ADR. |
| D23 | **System account in session** | The service copies `winlogon.exe`'s token in the target session and starts the screen helper there with it. Before each picture the helper switches to the screen taking input, so the UAC prompt, the lock screen and the sign-in screen with nobody signed in all show; Ctrl+Alt+Del goes through `SendSAS`. RustDesk (`windows.cc` `GetLogonPid`, `LaunchProcessWin`) and MeshAgent (`kvm.c` `OpenInputDesktop`, `SetThreadDesktop`, `SendSAS`) do the same. About 150 lines. Rejected: the user's own token, under which Quick Assist shows the UAC prompt black (Microsoft Q&A 238459). |
| D24 | **The console only** | The Desktop tab always shows the console session, the one at the physical screen; Remote Desktop users are out of its reach, and a server nobody sits at shows its sign-in screen (through D23). No wire change; about 20 lines. Rejected: a session picker (RustDesk `get_available_sessions`, TSplus 4.2) and console-else-Remote-Desktop (RustDesk's default). |
| D25 | **Duplication with GDI fallback** | The helper copies each monitor with Windows' desktop duplication, restarting it after a screen switch and drawing the pointer in; where duplication fails to start it copies with GDI. RustDesk's `libs/scrap/src/dxgi/mod.rs` falls back to `gdi.rs` the same way; MeshCentral copies with GDI (`tile.cpp`) and its duplication code is commented out (`kvm.c`). No published speed comparison exists, so release two's capture step measures processor use once on the Windows CI machines, with no limit, as D21 does. About 300 lines. |
| D26 | **One monitor, with a switch** | The agent lists its monitors, each with its size and place, in a new message behind a declared capability ([ADR-042](../../docs/adr/ADR-042-control-protocol-compatibility.md)); the Desktop tab shows a button per monitor when there are two or more, and mouse positions are relative to the chosen one. The message gets a golden file pair, since a dropped monitor size shows a wrong picture without any error. The helper declares per-monitor display-scaling awareness, so pictures and clicks use the screen's real pixels (Microsoft's per-monitor v2). AnyDesk, MeshCentral (`kvm.c` `SCREEN_SEL`, per display or all) and RustDesk switch monitors this way. About 150 lines. |
| D27 | **Chat window in a session** | The service starts a second small program with the signed-in user's token (`WTSQueryUserToken`), which draws the chat window; `ChatMessage` travels over the open session as today, so the wire does not change. No transcript is kept; with nobody signed in there is no chat. About 250 lines in `platform-windows`. RustDesk starts its connection window as the user (`run_as_user`, `src/server/connection.rs`). Rejected: chat from the device page with no session (NinjaOne Chat, Windows-only at launch, transcripts in Activities and the ticket), a browser page (MeshCentral's messenger), and one-way message boxes (Datto's `WTSSendMessage`). |
| D28 | **Neither ask nor tell** | A Desktop session starts with no prompt and no bar on the user's screen, as terminal and files do today. Rejected: a per-customer ask, notice or silent setting (NinjaOne's confirmation with a timeout, MeshCentral's per-group setting with a 30-second default in `meshcore.js` `consentTimeout`) and an always-on bar. |
| D29 | **Button, setting put back** | A Desktop tab button sends the three Ctrl+Alt+Del `KeyPress` messages the wire already carries. The agent spots the combination, sets `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System` `SoftwareSASGeneration` to let services raise it, calls `SendSAS`, and restores the value it found, deleting it if it was absent. RustDesk's `src/platform/windows.rs` `send_sas` does exactly this; MeshCentral's `kvm_setupSasPermissions` sets 3 and leaves it. About 60 lines in the agent and 15 in the console. |
| D30 | **Key places, as today** | `KeyCode`'s 103 values, the browser's physical key codes, map to Windows scan codes, and the user's own keyboard layout decides the letter. No wire change; about 120 lines. RustDesk's map mode works this way. Rejected: letters plus key places (RustDesk's translate mode, in beta). |
| D31 | **Named pipe with access rules** | The service creates each helper's named pipe with access rules: the screen helper's lets in the system account alone, the chat window's the system account and the signed-in user; each pipe is first-instance only, and each side asks Windows who holds the other end (`GetNamedPipeClientProcessId`, `GetNamedPipeServerProcessId` and its session) before trusting it. A test keeps another account's program refused, since a rule that is too loose still works for the helper and fails nothing. About 200 lines. RustDesk's `src/ipc/windows.rs` added the access rules and the server-side check in PR 16755; NinjaOne publishes nothing on its helper, and its 2021 flaw CVE-2021-26274 was a data folder Users could write, which D10's folder rule covers. Rejected: an unnamed pipe handed over at start (MeshAgent's `ILibProcessPipe`). |
| D32 | **Start with each session** | The screen helper starts when the Desktop tab opens and stops when it closes; a sign-out mid-session moves it to the new console session on the service's session-change notice. The chat window follows the same rule. MeshAgent restarts its helper per connection (`kvm_relay_restart`). Rejected: a helper always running (RustDesk's `--server`). |
| D33 | **Remove in plan's first commit** | `RequestChatToken` and `ChatTokenResponse`, named only in `mesh-protocol` `control.rs` and by no Go, web or golden file, are deleted in step 1. Ivan's yes covers the rule that a fix rides the plan. |
| D34 | **One plan** | Release one and release two stay in this one plan, and every question in it is settled before it goes active (Ivan, 2026-12-31). How CI proves the screen copy is D44. |
| D35 | **Add Server 2022** | `ci.yml`'s Windows agent jobs run on `windows-2025` and `windows-2022` (x64) and `windows-11-arm` (ARM64); `merge-to-main` waits on all three. Windows 10 and Server 2019 stay untested, since GitHub has no image of either. |
| D36 | **Log the maker only** | Each Windows job prints its processor's name (`Win32_Processor`) in its log, so a failure on one maker shows. Nothing pins Intel or AMD, since GitHub offers no such setting. Rejected: asking for a maker by refusing up to four runners, as the speed jobs refuse processors. |
| D37 | **Server 2025 stands in** | Server 2025 stands in for Windows 11 on x64: they share build 26100, and GitHub has Windows 11 only on ARM. Rejected: this PC as a self-hosted runner (a public repository lets any pull request run code on it, and `main` waits whenever it is off) and a paid larger runner with the Windows 11 desktop image (it needs a paid organisation). |
| D38 | **Accept licence, both processors** | The gauntlet's `cargo-xwin` check builds and lints `x86_64-pc-windows-msvc` and `aarch64-pc-windows-msvc`, with `XWIN_ACCEPT_LICENSE=1` accepting Microsoft's licence for its C runtime and Windows headers on Ivan's behalf. The downloaded runtime and headers sit in a cache folder `post-push-clean-caches.sh` never clears, since a clear there is a re-download ([`cache-hygiene.md`](../rules/cache-hygiene.md)). |
| D39 | **System, Application, Security** | A log pull reads the System, Application and Security logs in one `EvtQuery`, merged by time, newest first. The provider filter and the console's provider list span all three. No wire change: the source `windows` and the `unit` field already carry them. |
| D40 | **Windows-style paths shown** | The agent answers the folder `/` with the machine's drives (`C:`, `D:`) as folders. The wire keeps forward slashes (`C:/Users`); the Files tab, knowing the device runs Windows, shows `C:\Users` and goes up from `C:\` to the drive list. About 30 console lines and 40 agent lines. MeshCentral's `meshcore.js` `getDirectoryInfo` lists the drives at its root (`fs.readDrivesSync`); RustDesk's `libs/base/src/fs.rs` `read_dir` answers `/` with `GetLogicalDrives` and splits on either slash. Rejected: the console as it is (`/C:/Users`) and backslashes on the wire. |
| D41 | **Delete at next restart** | On removal the agent deletes its service and its Programs list entry at once, and puts its program, backup and both folders on Windows' delete-at-restart list (`MoveFileEx` with `MOVEFILE_DELAY_UNTIL_REBOOT`; Sysinternals `PendMoves` lists it). The files stay until the next restart. A reinstall before that restart clears OpenGate's entries from the list, or the restart would delete the new install. About 20 lines. Linux removal (`lifecycle.rs` `self_remove`) is unchanged. Rejected: a copy that cleans up after the agent exits (`self-replace`'s `self_delete_outside_path`, Inno Setup's way) and a `cmd.exe` started to delete after exit. |
| D42 | **Skip when it runs** | `install.ps1` asks for the OpenGate service; where it exists and runs, it says so and exits 0. A stopped or missing service gets the full install, which repairs it; `-Fresh` always installs. `install.sh` is unchanged. Action1's, Trend Micro's and ManageEngine's Group Policy scripts check for their running service the same way. Rejected: the same skip on Linux, and a full reinstall on every run. |
| D43 | **Machine-wide lists only** | Installed programs come from the machine-wide uninstall lists in the registry (`HKLM\...\Uninstall`), both the 64-bit and the 32-bit views; a program installed for one user only does not show, as Linux reads only `dpkg` and `rpm`. NinjaOne's default is the same, with per-user tracking an opt-in (`EnableUserSpecificAppMonitor`); OCS Inventory and Configuration Manager read the same lists. Rejected: adding the signed-in users' lists (the list changes at each sign-out) and every user's registry hive read from disk (it races a user signing in). |
| D44 | **Screen and keys on all** | Release two's tests run on all three Windows machines. A test opens a window of a known colour at a known place; the agent copies the screen as it does for the Desktop tab, and the test checks those pixels; it then clicks and types into that window and checks the window received them. On `windows-11-arm` the test first closes the windows that take the keyboard there: the first-run screen and the terminal windows GitHub's set-up opens. Shared tests on Linux cover encoding the picture and mapping the keys; a black picture or a dropped key from Windows passes all of them, so the live check stays. Rejected: input checked on the two x64 machines only, and shared tests with a hand check before each release. |

## Scope

### Release one — parity with the Linux agent

Everything the Linux agent does today, on Windows, and nothing it does not:

| Capability | Linux today | Windows in release one |
|---|---|---|
| Runs as a service | systemd unit, `sd_notify`, `User=root` | Windows service under the system account (D10), registered with the Windows service manager, started at boot, restarted by it after a crash or an error exit (`platform-windows`, D9) |
| Install | `install.sh` served by the server | `install.ps1` served by the server (D8), stopping first where Smart App Control is on (D20), and exiting at once where the service already runs (D42) |
| Enrol, renew, reinstall, start over | [ADR-128](../../docs/adr/ADR-128-machine-identity-lifecycle.md) | the same, `-Fresh` for `--fresh` (D17), with the install note and identity in a folder only the service and administrators can read |
| Updates and rollback | rename over the binary, systemd restarts it | rename the running binary aside, move the new one in, exit; the service manager restarts it; the same watchdog and rollback (D11) |
| Terminal | `portable-pty` shell, hung up like a dropped SSH connection | `powershell.exe -NoProfile` under the system account (D18) through Windows' terminal layer, which `portable-pty` already supports; closing the session ends the shell and everything it started |
| Files | list, download, view up to 1 MiB | the same over every drive, the drives listed at `/` and paths shown Windows' way in the Files tab (D40) |
| Hardware inventory | SMBIOS UUID from `/sys` | the same identifier from the firmware table Windows exposes |
| Discovery | `dpkg`/`rpm`, systemd units, `/proc/net`, `docker ps` | installed programs from the machine-wide registry lists in both views (D43), services from the service manager, listening ports from Windows' connection tables, containers through the same `docker ps` and `podman ps` (D15) |
| Vitals | 24-series contract, [ADR-065](../../docs/adr/ADR-065-vitals.md) | processor, memory, fullest volume, network; stall readings absent, as ADR-065 already requires off Linux; disk performance from Windows' disk counters (D14) |
| Endpoint logs | `journalctl`, the agent's own files | the System, Application and Security logs through Windows' log functions, merged by time (D12, D39), and the agent's own files |
| System-event rules | four curated Linux rules plus a per-service count, [ADR-068](../../docs/adr/ADR-068-system-event-rules.md) | the Windows health set over a subscription to the Event Log (D12, D13) |
| Removal | the machine removes itself when its device is deleted | the service and the Programs list entry at once; program, backup and folders at the next restart (D41) |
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
- **Event Log** — Windows' own record of what happened; the System, Application and Security logs
  are read for log pulls (D39) and for the rules.
- **Terminal session** — a PowerShell process inside a Windows pseudo-console, tied to the session
  so that ending one ends the other.
- **Delete-at-restart list** — Windows' own list of files it deletes at the next start, which
  removal fills and a reinstall clears of OpenGate's entries (D41).
- **Release two adds** a helper process inside the logged-in user's session, because a service runs
  in a session with no desktop of its own and cannot see the user's screen (Microsoft's session 0
  isolation).

## Where it fits: components and what changes

| Component | Change |
|---|---|
| `agent/crates/mesh-agent-core` | gains `src/sys/unix`, `src/sys/unix/linux` and `src/sys/windows`; the system-specific parts of its Linux files and their 31 inline switches move into `src/sys/unix` (D5); the engine's AMT messages and their reading join `amt_detect.rs` as shared code (D19); the file listing answers `/` with the drives on Windows (D40) |
| `agent/crates/mesh-agent` | the same `sys` folders for the service entry point, data and program paths, the Event Log reader over three logs (D39), the update swap and the delete-at-restart removal (D41) |
| `agent/crates/platform-windows` (new) | the Windows service lifecycle; in release two the screen, input, chat window and session helper (D9) |
| `agent/Cargo.toml`, `deny.toml` | Windows-only dependencies behind `cfg(windows)`, held by `cargo deny` and the dependency check |
| `agent/.cargo/mutants.toml`, `scripts/lib/mutation-shards.sh`, `.github/workflows/mutation.yml` | the Linux runs leave `**/sys/windows/**` and `crates/platform-windows/**` out (D6); shard entries follow the files moved into `sys/unix` |
| `server/internal/updater/github.go` | two more platforms |
| `server/internal/api` + `api/openapi.yaml` | the `install.ps1` endpoint, with the running-service skip (D42); the device's AMT setup state (D19) |
| `agent/crates/mesh-protocol`, `server/internal/protocol`, `testdata/` golden files | the inventory's AMT setup state beside its version, behind a declared capability (D19, ADR-042); release two's monitor list, behind its own capability, with a golden file pair (D26); `RequestChatToken` and `ChatTokenResponse` removed from `control.rs` (D33) |
| `web/src/features/remote-desktop` | release two's monitor buttons (D26) and Ctrl+Alt+Del button (D29) |
| `web/src/features/agent-setup` | a Windows tab beside the Linux command |
| `web/src/features/devices` | the AMT setup state on the device page (D19) |
| `web/src/features/file-manager` | Windows paths shown with backslashes and the drive list above `C:\` on a Windows device (D40) |
| `.github/workflows/ci.yml` | the three Windows agent jobs, each printing its processor (D35, D36); `merge-to-main` waits on them |
| `.github/workflows/release-agent.yml` | two Windows builds, on Windows machines |
| `scripts/precommit-gauntlet.sh`, `scripts/lib/tool-versions.sh` | the Windows cross-check for both processors and its pinned `cargo-xwin` (D3, D38); the system-code check (D5) |
| `.claude/hooks/post-push-clean-caches.sh` | leaves the `cargo-xwin` cache folder alone (D38) |
| `docs/product` | Agent Deployment, Agent Updates, Device Health, Endpoint Logs, Alerts and Rules gain their Windows facts |
| `docs/architecture/Platform-Abstraction.md` | the `sys` folders and the Windows column |
| `docs/infrastructure/CI-Pipeline.md` | the Windows jobs, the cross-check and the system-code check |
| ADRs | 006, 008, 046, 052, 065, 068, 121 and 128 each gain a Windows paragraph; one short new ADR holds the supported versions and the unsigned release (D22) |

Untouched: the wire protocol and its golden files but for D19's AMT setup state, D26's monitor
list and D33's removal (Windows speaks the messages Linux speaks), the server image, staging and
its two Linux machines, `cd.yml`, `build-image.yml`, the load-test harness, and every timed
workflow except mutation's leave-out list.

## Hard constraints

- Shared code holds no system-specific code; it sits only in the `sys` folders and the platform
  crates, refused elsewhere by the gauntlet (D5).
- Windows code makes the calls and nothing more. A parse, a decision or a limit lives in shared
  code and is tested on Linux, because Windows code is unmeasured (D6).
- Every test of Windows code runs on all three Windows CI machines, with no skip marker; the Linux
  test run is unchanged ([`tests-determinism.md`](../rules/tests-determinism.md)).
- A test exercises the shipped code and mocks only a real outside boundary; no seam exists only for
  a test ([`test-value.md`](../rules/test-value.md)).
- Failing test first ([`tdd.md`](../rules/tdd.md)); comments as the comment rule requires; docs
  describe live state only.
- Every new tool is pinned once in `tool-versions.sh`; `runs-on:` names an image (`windows-2025`,
  `windows-2022`, `windows-11-arm`), never a moving tag.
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
  memory at rest are measured once on the Windows CI machines and written into the release notes.
  The `sys` folders and the platform crates are picked when compiling; only the release-two choice
  between real and do-nothing capture happens at run time, once per session.
- **Security** — the service and terminal under the system account (D10); the data folder closed
  to everyone but the service and administrators; the install note deleted once used; the binary
  checked against its SHA-256 at install and against the server's signature at update; the
  terminal's reach equal to what the service account holds, and every session audited as today.
- **Upkeep** — every Windows line compiled and linted for both processors before each commit (D3,
  D38) and tested on the three Windows machines on each push; no coverage or mutation figure for
  Windows code (D6), so the Windows folders stay thin by the constraint above.

## Windows edge cases a technician meets

Each is handled in the step named.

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
   machine-wide lists of installed programs; a program installed for one user only is not listed
   (D43). Steps 3 and 6.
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
14. **The user uninstalls the agent from Settings.** The service and the Programs list entry go at
    once and the files at the next restart (D41); the device stays in the console, offline, as on
    Linux when the unit is removed by hand. Step 11.
15. **A reinstall before the restart that finishes a removal.** The new install clears OpenGate's
    entries from Windows' delete-at-restart list first, so the restart leaves it in place (D41).
    Step 11.
16. **Group Policy runs the install command at every boot.** A running service makes it exit at
    once with nothing downloaded; a stopped or missing one is installed again (D42). Step 3.
17. **Release two only:** the UAC prompt on the secure desktop, the lock screen and no one signed
    in show through the helper's switch to the screen taking input (D23); several Remote Desktop
    users on one server leave the Desktop tab on the console session (D24); a sign-out mid-session
    moves the helper to the new console session (D32); Server Core with no desktop at all gets the
    do-nothing capture and the console shows no Desktop tab (D9). Steps 13, 14 and 18.

## How it meets CI, CD and the timed jobs

- **Every push to `dev`** runs the three Windows agent jobs beside the Linux ones (D35);
  `merge-to-main` waits on them, so a Windows break holds back `main` exactly as a Linux one does.
  Each job prints its processor's name (D36).
- **Before every commit** the gauntlet compiles and lints the Windows code from Linux for both
  processors (D3, D38) and refuses system-specific code outside the `sys` folders and platform
  crates (D5). Its Linux test run, coverage and Sonar scan are unchanged.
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

Steps 1 to 12 are release one, steps 13 to 19 release two. Each step is a commit of its own,
through `/refactor` and the gauntlet, and each ends with its acceptance passing on the three Windows
CI machines from step 2 on.

1. **System folders on Linux.** Create `src/sys/unix` and `src/sys/unix/linux` in
   `mesh-agent-core` and `mesh-agent`; move the system-specific parts of the 22 files and the 31
   inline switches there, with no change in behaviour; add the gauntlet check (D5); move the
   mutation shard entries with the files; delete `RequestChatToken` and `ChatTokenResponse`
   (D33). Done when the Linux tests, mutation shards and coverage pass unchanged, and the check
   refuses a probe switch placed in a shared file.
2. **Windows compiles, and CI holds it.** `src/sys/windows` with every function answering
   "unsupported", `platform-windows` with a service that starts and stops and does nothing else,
   the three CI jobs on `windows-2025`, `windows-2022` and `windows-11-arm` (D35), each printing its
   processor's name (D36), the gauntlet's cross-check for both processors with the licence accepted
   and its cache kept (D38), and the Linux mutation runs leaving the Windows folders out (D6). Done
   when all three CI jobs pass on `dev`, each job's log names its processor, and a deliberate break
   in a Windows-only line fails the gauntlet for each processor.
3. **Install, enrol, run.** `install.ps1` and its endpoint, the console's Windows tab, the service
   under the system account (D10) with failure actions that restart it after a crash or an error
   exit (D11), the program and data folders and their permissions, enrolment, reinstall and
   `-Fresh` (D17), the Smart App Control check (D20), and the exit when the service already runs
   (D42). Done when the agent's tests on the three machines register the real service, enrol
   against the stand-in server the agent suite's harness already starts
   (`agent/crates/mesh-agent/tests/harness/mod.rs`), survive a restart of the service, and keep
   the device number on a second install; the installer's test sees the command stop when the
   setting reads on and go ahead when it reads off or evaluation; and a second run of the command
   with the service running exits 0 with nothing downloaded, while a run with it stopped installs.
4. **Terminal.** `powershell.exe -NoProfile` in a pseudo-console (D18); typed-ahead keys kept in
   order; ending the session ends the shell and every process it started. Done when a session runs
   a command, and a process started from it is gone after the session closes.
5. **Files.** The drives listed at `/`, every drive, paged listings, downloads, the 1 MiB view, and
   the Files tab showing Windows paths its own way (D40). Done when `/` lists the runner's drives, a
   listing of a folder of 1,000 files pages through, a long path and a locked file each give their
   answer, the console's test shows `C:\Users` for a Windows device and goes up from `C:\` to the
   drive list, and a Linux device still shows `/home`.
6. **Inventory and discovery.** Firmware identifier, installed programs from both machine-wide
   registry views (D43), services, listening ports, containers through the same commands as Linux
   (D15), and AMT's setup state asked of the engine on both systems (D16, D19). Done when each
   reads the CI machine's known contents: PostgreSQL in the programs and services, and its port
   once it is started; a 32-bit program the runner image carries in the 32-bit list; no containers
   on a machine without Docker; each recorded engine answer reads as its state in shared tests on
   Linux, and a machine with no engine reports AMT absent.
7. **Vitals.** Processor, memory, fullest volume, network and disk performance from Windows' disk
   counters (D14). Done when a minute reports each within the 24-series contract, disk time per
   operation and operations waiting come from the worst disk, a counter that goes backwards
   reports absent (shared code, tested on Linux), and the stall readings arrive absent.
8. **Endpoint logs.** Event Log queries through Windows' log functions over the System,
   Application and Security logs (D12, D39). Done when a log pull returns records from all three,
   merged newest first and filtered by level, time and provider, paged under the message ceiling
   and redacted.
9. **System-event rules.** The Windows health set (D13) over an Event Log subscription that keeps
   the last record number read (D12). Done when each rule fires on a recorded Windows event of
   its source and number in shared tests on Linux — so a mistyped number cannot sit silent — and
   on the three Windows machines an event the test writes to the Event Log reaches the matcher
   through the subscription and raises an alert with its evidence.
10. **Updates.** Release builds, manifests, the rename-aside swap, the restart by the service
    manager and the rollback (D11). Done when a pushed build replaces the running one and a build
    that cannot connect is rolled back.
11. **Removal.** The service and Programs list entry removed at once, the program, backup and
    folders put on the delete-at-restart list, and a reinstall clearing OpenGate's entries from
    that list (D41). Done when deleting the device leaves no service and no Programs list entry,
    the list names the program, backup and both folders, and the installer's test sees a reinstall
    before the restart leave the list without OpenGate's entries.
12. **Docs, ADRs and the phases row.** Each ADR in the component table gains its Windows paragraph
    and one short new ADR holds the supported versions and the unsigned release (D22); the
    footprint at rest is measured once on the Windows machines for the release notes (D21). Done
    when every page and ADR in the component table states what is true with Windows for release
    one.
13. **Screen helper in the console session.** `platform-windows` starts the screen helper in the
    console session with `winlogon.exe`'s token (D23, D24), over a named pipe with access rules
    checked at both ends (D31), started and stopped with each Desktop session and moved to the new
    console session on a sign-out (D32). Done when, on the three machines, the helper runs in the
    console session while a Desktop session is open and is gone once it closes, and a program under
    another account is refused by the pipe.
14. **Screen copy.** Desktop duplication with the GDI fallback, the pointer drawn in and the copy
    restarted after a screen switch (D25), per-monitor display-scaling awareness (D26), and the
    switch to the screen taking input before each picture (D23). Done when, on the three machines,
    the copied picture shows the test window's colour at its place (D44), the GDI copy shows the
    same pixels with duplication refused, and the processor use is measured once for the release
    notes, with no limit (D25).
15. **Monitors.** The monitor list message behind its capability, with its golden file pair, the
    Desktop tab's button per monitor and positions relative to the chosen one (D26). Done when the
    golden files pass in Rust and Go, the console's test shows one button per monitor for two
    monitors and none for one, and each runner's one monitor is listed with its size.
16. **Mouse and keyboard.** `KeyCode`'s 103 values mapped to scan codes under the user's layout
    (D30), mouse positions, and the Ctrl+Alt+Del button with `SoftwareSASGeneration` put back (D29).
    Done when, on the three machines, clicks and keys sent from the stand-in server arrive in the
    test window, the ARM test having first closed the windows that take the keyboard (D44); every
    one of the 103 values maps to its scan code in shared tests on Linux; and, last in each job
    since the screen it raises stays up, a Ctrl+Alt+Del request leaves `SoftwareSASGeneration` as
    it found it.
17. **Chat.** The chat window started as the signed-in user (D27), its pipe letting in the system
    account and that user (D31), following each session (D32). Done when, on the three machines, a
    message from the stand-in server shows in the chat window, a reply typed into it comes back,
    and with nobody signed in no chat window starts.
18. **Secure screens and no desktop.** The lock screen through the switch to the screen taking
    input (D23), and the do-nothing capture where Windows has no console desktop (D9). Done when,
    last in each job, the helper keeps copying after the test locks the runner's screen and the
    picture shows the lock screen in place of the test window; and the agent's choice between the
    real and the do-nothing capture, given each answer Windows can give, is tested in shared code
    on Linux.
19. **Docs, ADRs and the phases row.** The product chapters for the Desktop tab and chat, ADR-006's
    Windows paragraph and `Platform-Abstraction.md` gain release two's facts. Done when each states
    what is true with the Windows screen, and this plan is removed with its row.

## Settled questions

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

Round 5, settled 2026-12-21: which Windows versions CI runs → D35 and D37; Intel and AMD → D36;
the cross-check's C runtime → D38; which Event Logs a pull reads → D39.

Round 6, settled 2026-12-22, four release-one gaps found by reading the code: Windows paths in the
Files tab → D40; removing a running program → D41; the install command run again → D42; programs
installed for one user → D43.

Round 7, settled 2026-12-31: one plan for both releases → D34; how CI proves the screen copy and
the keys → D44.
