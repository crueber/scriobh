# Releasing the desktop app

For the maintainer. What the update key is, what the build needs on each system, how a release is made and published, and what is not set up. **No Apple or Microsoft signing, notarising or real release of the Go shell has been run.** What was run is said where it applies. Check each step the first time it is used and correct this file.

The app is two programs in one package: the shell (`desktop/shell`, Go on a patched Wails v3.1.0) and the server (`./cmd/scriobh`, Go, the same binary a server install runs, shipped inside the app as `scriobh-desktop-server` so that it cannot collide with a server package's `/usr/bin/scriobh`). The build scripts build both. Nothing in the build uses Rust, Cargo, rustup, npm or the Tauri command line. The Tauri shell that came before is deleted; the tag `desktop-tauri-last` keeps it.

## Once: the updater key

The updater installs a download only if its minisign signature matches the public key inside the app. Lose the private key and no installed copy can ever be updated; leak it and anyone who can serve a file to your users can replace the app.

- **The key exists** (made on 17 November 2026 with `tauri signer generate`, when the Tauri command line was a build tool here): the public half is committed as `desktop/updater.pub`; the private half and its password are repository Actions secrets on the published repository, `TAURI_SIGNING_PRIVATE_KEY` and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` (not in an Environment: one restricted to the `v*` tags and `main`, with the owner as required reviewer, can be added later, `docs/UPDATES.md`, decision 5). Keep two copies the owner trusts (a password manager and one offline). The secrets keep their Tauri names; the key format is the one the installed apps and the release read.
- **To make a key** (a staging repository's, or a replacement): `cd desktop/shell && TAURI_SIGNING_PRIVATE_KEY_PASSWORD=<password> go run ./cmd/scriobh-sign generate --out <folder outside the repository>/scriobh-updater` writes `scriobh-updater.key` (private, encrypted with the password) and `scriobh-updater.key.pub` (public), in the format `tauri signer generate` wrote. It is written for tests and staging; it has not been used to make a production key.
- Keep the private key and its password out of the repository and off the build machine's disk: in a password manager, and in the pipeline's secret store. `desktop/.gitignore` refuses `*.key`, `*.key.pub`, `*.pem`, `*.p12`, `*.pfx`, `*.p8`.
- **No file is committed that names an update address or holds a key.** A release build is stamped by the linker with the address `https://github.com/<repository>/releases/latest/download/latest.json` and the public key, through the build scripts' `UPDATE_ENDPOINT` and `UPDATE_PUBKEY`, which only the GitHub release workflow sets. A build without them has no update source.
- Each signature names the version it was made for (`scriobh-sign sign --version`), and both updaters refuse a package signed for another version, so an old release cannot be served as a new one.

## Secrets the pipeline uses

The project's **GitHub release workflow** (`scripts/publish/release.yml`) stamps the update source and signs update packages only when the two update-key secrets exist; without them (a fork, a run that builds the files only) the packages are built with no update source and nothing is signed. The development forge's workflows are given **no** update key.

| Secret | For | What it is |
| --- | --- | --- |
| `TAURI_SIGNING_PRIVATE_KEY` | all | The contents of the updater private key file |
| `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` | all | Its password |

There are no Apple or Windows signing secrets: the build scripts sign macOS ad hoc and do not sign Windows at all (below).

## Version

The app's version is one file, `desktop/VERSION`. A release stamps its tag instead (`VERSION=v2.7.0` gives 2.7.0 in the shell, the bundle, the `.deb`'s control file, the installer and the update check), so a forgotten bump changes nothing. The server reports the tag too. `internal/repocheck` checks the Arch recipes' `pkgver` against `desktop/VERSION`.

## What each build needs

| System | Needs | Command |
| --- | --- | --- |
| macOS | Go (the version in `go.mod`) and the Xcode command line tools (`xcode-select --install`); full Xcode is not needed | `desktop/shell/scripts/build-macos.sh arm64`, `x86_64` or `universal` |
| Linux | Go, and on Ubuntu 22.04 the packages `desktop/shell/scripts/build-linux.sh deps` installs with apt (a C toolchain, GTK 3 and WebKitGTK 4.1 development packages, and what the AppImage bundles beyond the libraries) | `desktop/shell/scripts/build-linux.sh` (the `.deb` and the AppImage), then `build-linux.sh check` |
| Windows | Go and `makensis` (NSIS 3.09 or later; Ubuntu 24.04's, or `brew install makensis`; with an older one the script builds a pinned NSIS 3.13 from source), on Linux or macOS. No Windows machine | `desktop/shell/scripts/build-windows.sh` |

Every script needs the patched Wails first: `make desktop-wails` (or `bash desktop/shell/wails/fork.sh`). Each takes `SRC_DIR` (another tree, such as a tag's checkout), `DIST_DIR`, `VERSION`, `UPDATE_ENDPOINT` and `UPDATE_PUBKEY`, checks what it made, and fails when anything is off. [DESKTOP.md](../DESKTOP.md) says what each makes and checks.

**The AppImage's tools** are downloaded by `build-linux.sh` once and compared with pinned SHA-256 values before they run, the AppImage runtime included (type2-runtime release 20251108, not the moving `continuous` tag). When a pinned tool is withdrawn upstream, update its pin in the script.

## macOS

```
make desktop-wails
VERSION=vX.Y.Z desktop/shell/scripts/build-macos.sh arm64
VERSION=vX.Y.Z desktop/shell/scripts/build-macos.sh x86_64
VERSION=vX.Y.Z desktop/shell/scripts/build-macos.sh universal
```

It writes `Scriobh_<version>_<arch>.dmg` and, for each architecture, `Scriobh_<version>_<arch>.app.tar.gz`, the update package (the release publishes none for the universal app). The app is signed **ad hoc** and not notarised, so Gatekeeper asks a downloader to allow it ([DESKTOP.md](../DESKTOP.md#macos-building-and-gatekeeper)), and the first start of each new build asks once for the keychain.

**Developer ID and notarising are not supported by the script.** No certificate exists (UPDATES.md, decision 3). To add them later: sign the server and then the bundle with the hardened runtime and the Developer ID identity in place of `-` (`codesign --force --options runtime --timestamp -s "Developer ID Application: <name> (<team id>)"`), submit the `.dmg` with `xcrun notarytool submit --wait` and an App Store Connect API key, staple it (`xcrun stapler staple`), and check with `spctl --assess --type execute -vv Scriobh.app` ("accepted, source=Notarized Developer ID"). The server needs no entitlement beyond the hardened runtime: it is plain Go with no JIT and no library loading. Whether the shell needs one for WebKit has not been looked at. None of this has been run.

## Windows

```
make desktop-wails
VERSION=vX.Y.Z desktop/shell/scripts/build-windows.sh
```

It cross-builds on Linux or macOS and writes `scriobh-desktop-vX.Y.Z-windows-amd64-setup.exe` and a `.sha256` (and a line in `SHA256SUMS.txt` when that file is already in `dist/`). It is **not signed**: SmartScreen warns, and Smart App Control may block it (UPDATES.md, decision 4). Signing would mean signing the shell and the server before `makensis` and the installer after it, with a code-signing certificate (`signtool` on Windows, or `osslsigncode` or a cloud signing service's command on the build host); the script has no hook for it and none has been tried.

`desktop/shell/scripts/verify-windows.sh` runs with the build. With Wine (32-bit support) and the released 2.6.1 installer at hand, `desktop/shell/scripts/wine-install-check.sh <new setup.exe> <2.6.1 setup.exe>` checks a fresh install, the update over 2.6.1, going back, a `/D=` install and the uninstaller. On a Windows machine, `desktop/shell/scripts/windows-smoke.ps1 -Installer <setup.exe>` installs, starts, quits and uninstalls it; it has never run. The GitHub release runs it on `windows-latest` (`windows-check`) and leaves the Windows files out when it fails.

The installer does not download WebView2, so installing makes no network request: Windows 11 has it; on a Windows 10 machine without it the app will not open a window, and the release notes say so (`.forgejo/release-body.md` and the GitHub release's notes, with what SmartScreen shows). What the app shows then has not been seen.

## Linux

```
make desktop-wails
sudo desktop/shell/scripts/build-linux.sh deps      # Ubuntu 22.04, once
VERSION=vX.Y.Z desktop/shell/scripts/build-linux.sh
desktop/shell/scripts/build-linux.sh check          # install and start each package headless
```

The `.deb` is for Debian and Ubuntu; the AppImage is the format the updater can replace in place. There is no operating-system signature on Linux: publish the SHA-256 of each file, and if you keep a package repository, sign that with its own key. The app needs a Secret Service (GNOME Keyring, KWallet, KeePassXC) for the keychain; without one it says so once and uses the key file.

**Arch Linux.** On the development forge the release also carries a pacman package, made from the `.deb` (`desktop/arch/PKGBUILD`, `desktop/scripts/arch-pkg.sh`; the jobs are described in OPERATIONS, "On the development forge"). A staged AUR recipe (`desktop/arch/aur/`), over the public release's `.deb`, is not published. Each release: the AUR files' `pkgver` and `_tag` follow the release's version and tag (`internal/repocheck` checks `pkgver` against `desktop/VERSION`, and the `.SRCINFO` against the `PKGBUILD`); after the public release exists, `updpkgsums`, `makepkg --printsrcinfo > .SRCINFO`, and push to the AUR with the owner's own account. What the Arch user sees, and the Hyprland and NVIDIA variables, are in [DESKTOP.md, "Arch Linux and Omarchy"](../DESKTOP.md#arch-linux-and-omarchy).

## Publishing an update

Pushing a `v*` tag to the published repository is the whole of it. The release workflow builds every package with the tag's version and the update source stamped in, signs the update packages with `scriobh-sign` (`desktop/shell/cmd/scriobh-sign`) using the key in the repository secrets and checks each signature at once with `scriobh-sign verify`, installs and starts the Windows installer on a Windows runner, makes the Release as a **draft**, uploads everything, writes `latest.json` from what the Release holds (`desktop/scripts/updater-manifest.py manifest`, which verifies every signature again and refuses anything it cannot vouch for), uploads it **last**, and publishes. `latest.json` names only legs that built and signed, every address pinned to the tag; a prerelease (a hyphen in the tag) gets none and is never offered. Installed apps that have said yes read `https://github.com/<repository>/releases/latest/download/latest.json` about once a day. **None of the Go shell's release legs has run on GitHub**: expect to fix the first run.

To sign or check by hand (the key from the environment, never from the command line):

```
cd desktop/shell
TAURI_SIGNING_PRIVATE_KEY="$(cat ~/secure/scriobh-updater.key)" TAURI_SIGNING_PRIVATE_KEY_PASSWORD=<password> \
  go run ./cmd/scriobh-sign sign --version X.Y.Z <package>...
go run ./cmd/scriobh-sign verify --version X.Y.Z --pubkey ../updater.pub <package>...
```

- **The first release with the Go shell** is also its first real run. Installed Tauri apps (2.3.0 and later) update themselves to it through their own updater; that path was rehearsed on a Mac (`desktop/shell/scripts/bridge-test.sh`, which needs Rust, Cargo and npm on that Mac to build the Tauri app from `desktop-tauri-last`, for the rehearsal only). On macOS the first start of the Go shell asks once for the keychain; its release notes should say so (OPEN-QUESTIONS, "Next release notes", has a paragraph).
- **The bridge release.** `BRIDGE_TAG` in `release.yml` is `v2.3.0`, the first tag that had the key: its notes tell people on 2.2.x or earlier to install it by hand, once. It has nothing to do with the move to the Go shell.
- **To withdraw a release:** mark it a draft or delete it on GitHub, or upload the previous `latest.json` to the latest release with `gh release upload <tag> latest.json --clobber`: installed copies do not downgrade.
- **No staging round trip.** The owner decided against a staging repository (UPDATES.md, decision 12), so a release is the first real run of its update. Check it on each system then.
- **A release with a migration** says so in its notes, with where the pre-migration copy of the database is (`data/backups/migrate/`): there is no automatic way back (`docs/OPERATIONS.md`, upgrade and rollback).

## If the key is lost or leaked

- **Lost:** installed copies can no longer update. Make a new key, build a release with the new public key, and tell people to download it by hand once.
- **Leaked:** the same, at once, and take the release's `latest.json` down until the new release is up: the old key can sign anything. (A leaked key alone cannot push a bad update to everyone: the manifest also has to come from the project's GitHub releases over TLS.)
- **Rotation, planned:** an installed app trusts exactly one public key, so rotation is a *bridge release*: release N is signed with the old key and built with the new public key (`desktop/updater.pub` changed in that commit, the secrets changed after N is built and before N+1); installs that update to N then trust the new key, and N+1 is signed with the new one. An install that has not reached N cannot verify N+1, so N stays the release `latest.json` names for weeks, and the rest reinstall by hand. A leaked key cannot be rotated this way, because the bridge would be signed by the leaked key.
