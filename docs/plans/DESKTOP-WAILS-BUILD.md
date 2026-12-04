# Build plan: the Go and Wails desktop shell (branch `spike/wails`)

**Status, 2026-12-02: shipped.** W5 and W6 are merged (785dd2b0). v2.7.0 (1 December 2026) shipped the Go shell for macOS and Linux, and v2.7.2 added Windows after its `windows-check` passed on a GitHub runner. The bridge from an installed Tauri app to the Go shell, and from that Go shell to a newer one, passed on a Mac (`desktop/shell/scripts/bridge-test.sh`). The Go updater had its independent review, and its findings are fixed. The tag `desktop-tauri-last` marks the last commit with the Tauri tree, and nothing in the build uses Rust, Cargo or npm. A check of the card's acceptance on 2026-12-02 found that the Linux webview kept its storage in a new place and saved no cookies. Wails patch 0008 and `datadir.WebviewDir` fix that. It also made the Windows check require the window, WebView2 and a clean exit. v2.7.3 (2 December 2026) shipped both, and its Windows check passed: a visible window with the page's title, WebView2 under the app, and exit code 0 when the window was closed. **Not shown:** a real update through a release's own feed and menu on any system; the Tauri-to-Go bridge on Windows and Linux; the app used on Windows by a person; a real Linux desktop or Wayland; S1 to S3, S5 and S7 run on Windows. Weave card 01a238bbdcca0000000bf3425ea637 holds that work. The plan's rule that W5 and W6 come after releases was not kept: the owner asked for both at once, and the releases were their test. [DESKTOP.md](../DESKTOP.md) has what is verified.

This plan builds what `DESKTOP-WAILS.md` sets out. That document holds the research, the capability table, the risks and the update bridge; this one says what is built on this branch, in what order, what each step must show before the next starts, and what this branch cannot show.

Weave card: "Replace the Rust/Tauri desktop shell with Go + Wails" (01a2189689810000009fc7b88c2cb9).

## Where things stood when the work started (2026-11-30)

- Wails is still at v3.1.0 (1 November 2026). Only nightlies have come out since. PR #6300 (navigation policy) and #6575 (Linux) are still open, and no download hooks exist anywhere upstream. Issues #6530, #6602 and #6570 are open.
- So the shell is built on **a patched Wails v3.1.0**, carried in this repository as patch files (open question 1, below).
- `/Applications/Scriobh.app` on the owner's Mac is the Tauri build, version 2.0.0.

## Decisions taken to start (the plan's section 11)

Each of these is the choice that closes off the fewest options later. The owner can change any of them; none is hard to undo on this branch.

1. **A patched Wails.** v3.1.0 exactly, with patch files under `desktop/shell/wails/patches/`. `desktop/shell/wails/fork.sh` copies the tag into `desktop/shell/.wails/` (not committed) and applies them, and a relative `replace` points the module at it. The patches can be offered upstream later; nothing here depends on that.
2. (Why migrate: the owner's reasons, unchanged.)
3. **No staging repository yet.** S6 (the Tauri updater installing the Wails build) is written up as a manual test and not run.
4. **Linux: `-tags gtk3` for the switch.** These are the same libraries as today, on the same Ubuntu 22.04 runner. GTK4 can follow as its own change.
5. **macOS minimum 13.0, the real floor today.** The Tauri config says 11.3, but every binary Go 1.27 builds says `minos 13.0` (checked with `otool -l` on a CGO-free and a cgo build, and on the server inside the installed 2.0.0 app), so today's app already cannot start below 13. The Wails shell says 13.0 in `Info.plist`, which changes nothing for anyone. The network lock (below) needs 14; on 13 the shell runs without it.
6. **The error window becomes a native question** showing the reason and the server's last lines, with Restart and Quit. There is no page and no binding.
7. **macOS switches first.** The release that switches can name the Wails package for macOS and the Tauri package for the rest (the plan's §8, "a staged switch").
8. **No Developer ID** with this change.
9. **The macOS administrator fallback is kept as the Tauri plugin has it** (parity first). Refusing instead can be a later change.
10. **The secret names stay** `TAURI_SIGNING_PRIVATE_KEY` and `…_PASSWORD`.
11. **The Tauri tree stays buildable** until W6, and is tagged at W5.

## What the spike showed (macOS 26.6, 2026-11-30)

`desktop/shell/scripts/spike.sh` passes 64 of 64 on the patched Wails, built with `-tags production`, seen twice:
- **S1:** every way out is refused, and outside addresses are offered, never from inside the callback. No second window ever exists.
- **S2:** the attachment, the hostile name, the `blob:`, the PDF with `download` and a PDF behind a plain link all land with the server's bytes.
- **S3:** no Wails route or event reaches the app, permissions are denied, and no socket opens off loopback.

The patch is six files, applied by `desktop/shell/wails/fork.sh` to the v3.1.0 tree, which is checked against its module hash. That is about +1,300 lines for macOS and the shared code, about +590 for Windows (compiled, not run) and +190 for Linux (written, not compiled).

Conditions the shell must keep, each with a test in W2:
- **A network lock of its own.** WebKit opens a connection to a clicked link's host even when the policy refuses the navigation (QUIC to the link's host, seen every time without the lock). The shell routes the webview's data store through a proxy on a dead loopback port, with 127.0.0.1 excluded (`WKWebsiteDataStore.proxyConfigurations`, macOS 14 and later). On macOS 13 there is no lock and the pre-connection remains. The Tauri shell uses the same WKWebView, and probably has the same pre-connection (not run). DNS lookups go through the system resolver and are not covered either way.
- **No camera or microphone usage descriptions in `Info.plist`.** macOS checks those permissions before WebKit asks the shell, so a deny policy in the shell cannot stop the system prompt. With no usage description, `navigator.mediaDevices` stays absent.
- **The asset middleware that answers 403 to everything stays in.** Wails' `wails://` handler is registered on every window and cannot be turned off.
- **Wails puts its runtime into every page** (`window._wails`, `window.wails` and the native bridge), bypassing the page's CSP. What it accepts: drag, resize and `wails:runtime:ready` (which re-applies the window's resizable setting). Event emits are refused while `AllowSimpleEventEmit` is off.

Not run in the spike:
- a refused or failed download;
- a redirect during a download;
- four downloads in flight;
- closing a window (the KVO teardown);
- a bundled `.app`;
- any macOS older than 26.6;
- Windows and Linux.

## What W2 and W3 showed (macOS 26.6.2, 2026-11-30)

Built: `desktop/shell/app` and `cmd/scriobh-desktop` (the window on the patched Wails), `desktop/shell/dialogs` (the one dialog queue and the error question's words), `desktop/shell/lockdown` (the Go lockdown test), `desktop/shell/scripts/smoke.sh` and `build-macos.sh`, `desktop/shell/build/darwin/Info.plist`, and `make desktop-go-test`, `desktop-go-smoke` and `desktop-go-build`.

- **The smoke passes 123 of 123** on a development build (`-tags "production dev"`): the Tauri smoke's sections 1 to 9, with S1 to S3 of the spike in them, the window counted through Wails, AppKit and the window server, and the error question in place of the error page. `spike.sh` still passes 64 of 64.
- **The lockdown test** (`desktop/shell/lockdown`) replaces `tests/lockdown.rs`, with the updater's four checks: `update.New` takes only `BuildConfig()`, `install.Package` and `policy.NewInstallPermit` are each called once, in `update/updater.go`, and the server is stopped before every restart. All 156 rows of `desktop/shell/TESTS.md` name a Go test.
- **S4 with the production server** (a throwaway data folder and keychain service, the window driven through System Events): the first-run profile by keyboard, the sign-in through the embedded issuer, a chapter of about 20,000 characters typed, saved (the data folder's Markdown mirror held exactly what was typed), View > Reload, and Edit > Undo and Redo from the menu bar reaching the editor's history. The second launch read its key from the keychain and went straight to the library.
- **The package:** `Scriobh.app` (52 MB), both binaries `minos 13.0`, ad hoc signed; the `.app.tar.gz` has one top-level folder, no `./`, no AppleDouble files; the `.dmg` mounts and verifies. `desktop/scripts/launch-check.sh` passes on it, also with the first-run notice open while it is asked to quit. It starts from `open` with a throwaway home.
- **macOS hands over links and files as events:** `open -a` of a `scriobh://` link and of an `.epub` reached the running bundled app, and a cold start with a link opened it once the server was up.

What the Go shell does differently from the Tauri one, as a person would see it:
- The error window is a native question (decision 6): the reason and up to twelve of the server's last lines, with Restart and Quit. The window is hidden behind it, not closed.
- macOS's own About panel (from `Info.plist`) instead of Tauri's About box with its comment line.
- AppKit treats hiding the last window as closing it, so the app does not use "quit when the last window closes"; closing the window (its button, File > Close, Cmd+W) quits it, as before.
- macOS asks once for the keychain on the first launch, because the shell is a different program.
- A PDF behind a plain link is saved through the save dialog; the Tauri smoke recorded it as shown in the window.

Also seen: the error question drawn for real (its text, Restart bringing the window back on a new server, and a SIGTERM while it was up ending the app cleanly), the updater host's Restart (`--restart-now`: a clean stop, then a new process once the single-instance lock was let go), and quitting by the window's close button and by Cmd+W.

Not shown here: the Windows and Linux halves (compiled for Windows, not run); any macOS but 26.6; the updater's first question, its menu items and Restart to Update against a real release (no endpoint is stamped; S6); the real save panel (every download in the smoke was answered automatically); a refused or redirected download and four in flight; Show the Data Folder past the click; and the look of the dialogs (no screenshot was taken).

## Layout

- `desktop/shell/` is its own Go module: `go.mod` with module `github.com/crueber/scriobh/desktop/shell`, a `replace` of the root module to `../..`, and the Wails `replace` to `./.wails/v3`. It is not `desktop/go.mod`, because `desktop/testdata/standin` belongs to the root module and must stay there.
- Packages with no Wails import and no cgo, testable with `CGO_ENABLED=0`: `launch`, `keychain` (rules and a fake store, plus `darwin` cgo, `windows` and `linux` backends behind build tags), `datadir`, `filename`, `downloads`, `deeplink`, `nav`, `menuspec`, `update/policy`, `update/cache`, `update/net`, `update/install`.
- The window and wiring: `app` and `cmd/scriobh-desktop` (Wails, cgo on macOS and Linux). Development switches go behind a `dev` build tag.
- Packaging: `desktop/shell/build/` (Info.plist, icons, the NSIS script derived from Tauri's) and `desktop/shell/scripts/` (build, smoke, spike).
- `desktop/src-tauri` is not changed. Neither are `APP_CHORDS`, the drift test or the server.

## Steps, each with what it must show

**S. The spike (macOS), before anything is ported.**
- A bare window on the stand-in server, with the patched Wails.
- S1 (navigation and new windows), S2 (downloads) and S3 (what a page can reach, and no socket off loopback) pass on this Mac, from a script that prints PASS or FAIL per case.
- The Windows half of the patch compiles (`GOOS=windows`). The Linux half is written and marked as not compiled.
- *If S1 or S2 fails on macOS, the work stops here and goes back to the owner.*

**W1. The core in Go, with no window.** A straight port of `launch.rs`, `keychain.rs`, `datadir.rs`, `filename.rs`, `downloads.rs`, `deeplink.rs`, `nav.rs` and the menu's accelerator table.
- *Shows:* every Rust test has a named Go replacement. The table is in `desktop/shell/TESTS.md`, one row per Rust test, none missing. Today there are 114 in `src/` and 42 in `tests/`.
- *Shows:* `go test -race ./...` passes in `desktop/shell` with `CGO_ENABLED=0` for the core packages. The real-server tests build the production server and run, not skip.
- *Shows:* `menuspec` reads `internal/shortcuts.DesktopChords()` directly; no accelerator equals a page chord, and all are unique.
- *Shows:* the keychain round trip on a throwaway service name. The Go code reads an item written by the Rust shell (`keyring` 4.2's format) and the reverse (S7, macOS), through Security.framework, never `/usr/bin/security`. A keychain that cannot be read stops the launch; it never makes a new key.

**W2. The window.**
- The navigation policy, new-window refusal, downloads with the save dialog, the outside-link question, menus (no Edit role on Linux), one dialog queue, single instance, `scriobh://` links and files, the title following the page, zoom, print, full screen, reveal the data folder, signals, the error question, "save now", and the development switches.
- *Shows:* `desktop/scripts/smoke.sh`'s checks are ported to drive the Go development build against the same stand-in (`desktop/shell/scripts/smoke.sh`). The Tauri-only checks become the Wails ones from S3. All pass on this Mac.
- *Shows:* a lockdown test in Go replaces `tests/lockdown.rs`: no service bound, no raw message handler, simple event emit off, a deny permission policy, no `ExecJS` in the shell's source, no development switch in a release build, one install call taking a permit, and the public key committed.
- *Shows:* S4 with the real server: first run, sign-in through the embedded issuer, a long chapter typed, saved and reloaded, and the Edit menu's undo reaching the editor.
- *Shows:* the standing gates still pass, including `make desktop-smoke` and `scripts/e2e-desktop.mjs`, which test the server as a shell runs it.

**W3. The macOS package.**
- `Scriobh.app` with bundle identifier `app.scriobh`, the server beside the shell in `Contents/MacOS`, the URL scheme and document types in `Info.plist`, minimum 13.0 (decision 5), ad-hoc signed, no camera or microphone usage description.
- Also the `.dmg`, and `Scriobh_<v>_<arch>.app.tar.gz` with one top-level directory.
- *Shows:* `launch-check.sh` passes on the built app, and the app archive has the layout the Tauri plugin extracts (one top-level directory, no `./`, no AppleDouble files).
- The Windows NSIS script and the Linux AppImage and `.deb` are written. The Windows build is cross-compiled here (`GOOS=windows`, `makensis`); the Linux packages build only on the forge's runner.

**W4. The updater in Go.** A port of `updater.rs`, `update_policy.rs`, `update_cache.rs` and `update_net.rs`, with their tests:
- the same `latest.json`, the same key (`desktop/updater.pub`), minisign through `aead.dev/minisign`, and the signed version required;
- install or notify by the bundle kind stamped at build time;
- on macOS, the `renamex_np` swap.
- *Shows:* the Rust policy, cache and network tests have Go replacements in `TESTS.md`. The Go updater installs a Tauri-format `.app.tar.gz` of a higher version from a local manifest server, in a test.
- **The local build compiles in no update source**, so it never checks GitHub. This is checked before it is installed.

**Install for the owner (macOS).**
1. Check the app isn't running.
2. Copy the data folder aside, because a newer server migrates the database forward and the old 2.0.0 app would then refuse it.
3. Move `/Applications/Scriobh.app` aside to `Scriobh (Tauri 2.0.0).app`. Don't delete it.
4. Copy the new app into `/Applications`.
5. Launch it once and check the window, the keychain read and the data.

The first launch asks once for the keychain, because it is a different program.

## What this branch cannot show

These are written up and left unverified. Each blocks the card's acceptance, but not the owner's local test.

- S1, S2, S3, S5 and S7 on Windows and Linux (no machine here; the forge's Linux runner can build and run the Linux half under Xvfb in a later step).
- ~~S6, the bridge from a v2.3.0 Tauri install through its own updater (needs a staging repository: open question 3).~~ **Proven locally on macOS, 2026-12-01** (`desktop/shell/scripts/bridge-test.sh`, PASS): a Tauri 2.6.1 app (debug, for the unattended `--update-now --update-restart`) read `latest.json` from a loopback feed, downloaded the Go shell 2.7.0 `.app.tar.gz` (made by `build-macos.sh`), verified it against the key it was built with, asked its pages to save, stopped its server cleanly, installed the package over its own bundle and restarted; the Go shell started from the replaced bundle, read the keychain item the Tauri app had made (macOS asked once, Always Allow, as designed) and its server answered on the same data folder; one keychain item before and after. Everything ran under test names (identifier, data folder, keychain service), never the real ones. Not covered: a release build's menu clicks, a real GitHub feed (the copy's source checks also accept 127.0.0.1), Intel, and Windows and Linux.
- **The second hop, proven locally on macOS, 2026-12-01** (`bridge-test.sh`, PASS): Tauri 2.6.1 -> Go 2.7.0 -> Go 2.7.1. The Go 2.7.0 shell, installed by the Tauri updater, checked the feed, downloaded the 2.7.1 package, verified it, swapped the bundle and relaunched through the Go updater; the 2.7.1 server answered on the same data folder with the same keychain item. Both Go shells were development builds (for the unattended switches); the packages were made by the release script and signed by `scriobh-sign`, whose signatures the Tauri updater accepts (Tauri's own signer randomises, so the bytes never match; acceptance is the test).
- **A finding for W5:** the Go shell's package must be signed with `tauri signer sign --app-version <version>`. Without it the Tauri app's `requireSignedVersion` refuses the package silently (the first run of the test did exactly that), as it should.
- The independent security review of the Go updater (it cannot be done by the people who wrote it).
- W5 (the switching release) and W6 (deleting `src-tauri` and the Rust CI jobs) come after releases, by the plan's own rule.
