# Validation report

Date: 2026-12-12. Environment: macOS arm64 host, Docker (linux/amd64 containers), Go 1.27.4.
The product used for these tests is an installer built with lsinst for a real application
(a terminal client, a desktop client, and four signed libraries); its package and the test
bench live outside this repository, in `lsinst-tests`.

## Unit and integration tests

`make check` (gofmt, vet, `go test ./...`): resolver (dependencies, alternatives, conflicts,
cycles, unavailable components, groups), component tree state machine, Lua scripting
(groups, options, tools, generated components, `when`, hooks, shortcuts), source modes
(bundled, fetch, auto, offline, fallback), session protocol, event stream, terminal UI model,
container format, and a neutrality test that fails if the framework names a product.

## Unattended installs

User and global installs, a second install over the first, `--component`/`--exclude`,
uninstall, and cleanup of the extracted installer, on:

| Distribution | User | Global |
|---|---|---|
| Debian 12 | pass | pass |
| Ubuntu 24.04 | pass | pass |
| Fedora (latest) | pass | pass |
| Arch Linux | pass | pass |
| Alpine 3.20 (musl) | pass | pass |

## Terminal wizard

The full-screen wizard was driven through a pseudo-terminal on Ubuntu 24.04: every page
appears, graphical-only components are marked unavailable without a display, dependencies are
locked, the review shows the equivalent unattended command line, and the install finishes
(including downloading newer signed libraries through the bundled tool).

## Graphical wizard

Started the way a file manager starts a program (no arguments, no terminal) under Xvfb with
Openbox, and walked from the welcome page through installation to the finish page with
screenshots at each step. Global scope without a polkit agent ends on a clear failure page
with the `sudo` command to run instead.

## File managers

The installer is a static, non-PIE executable, so file managers classify it as an
executable. On Ubuntu 24.04, with the executable bit set:

| File manager | Activating the file |
|---|---|
| Nautilus (GNOME Files) | runs it |
| Nemo | runs it |
| Caja | runs it |
| Thunar | runs it on double-click |
| PCManFM | asks *Execute* once, then runs it |
| Dolphin | asks *Execute* once, then runs it |

Without the executable bit none of them runs it (Nautilus: *there is no app installed for
Executable files*). Browsers save downloads without the bit, so the first run needs *Allow
executing file as program* (or `chmod +x`). Packaging the installer in a `.tar.gz` preserves
the bit.

## Failure modes

* No terminal and no display: exits with a message (and a line in
  `~/.cache/lsinst/<app>.log`) instead of failing silently.
* Damaged or truncated installer: refused with a checksum message before anything runs.
* `XDG_RUNTIME_DIR` on a `noexec` filesystem: the installer extracts elsewhere.
* A desktop without the libraries the graphical wizard needs: the text wizard opens in a
  terminal window, and the reason is logged.
* A launcher gives a program `/dev/null` as stdin. It is not a terminal; the detection uses a
  real tty check, which is what makes a double-click open the graphical wizard.

## Not yet validated

* GNOME, KDE and XFCE as complete desktop sessions over RDP (the harness exists:
  `lsinst-tests/test/rdp.sh`); the file-manager results above are from the file managers on a
  bare window manager.
* Wayland compositors and XWayland-less sessions.
* The `pkexec` path with a running polkit agent.
* arm64: the runtime builds, but the graphical wizard is amd64-only for now.
* Upgrading an existing install from a signed newer installer, and rollback.
* The graphical wizard links against Pango, Cairo, GL and Wayland libraries; a stock desktop
  has them, a minimal system does not, which is what the terminal fallback is for. A build of
  FLTK without them would remove the dependency.
