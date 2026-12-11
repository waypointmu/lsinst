# Validation report

Date: 2026-12-11
Commit: `16140de` plus the current validation harness
Environment: macOS arm64, Docker/OrbStack, Go 1.27.4, FreeRDP 2/3

## Console installation matrix

| Distribution | Image | User install | Global install | Notes |
|---|---|---|---|---|
| Debian 12 | `debian:bookworm-slim` | pass | pass | non-root user + global root |
| Ubuntu 24.04 | `ubuntu:24.04` | pass | pass | root-mode container |
| Fedora 45 | `fedora:latest` | pass | pass | root-mode container |
| Arch Linux | `archlinux:base` | pass | pass | amd64 image under emulation |
| Alpine 3.20 | `alpine:3.20` | pass | pass | musl, `ash` login shell |

Each run covers: plan JSON, doctor JSON, user install, desktop entry install and
validation, maintenance file, record, list, uninstall, PATH block add/remove,
global install to `/usr/local`, global record, and global uninstall.

## Window manager / RDP matrix

| Distribution | Window manager | Image | RDP verified | User visual test |
|---|---|---|---|---|
| Ubuntu 24.04 | Openbox | `linuxserver/rdesktop:ubuntu-openbox` | yes, FreeRDP under Xvfb | pending |
| Ubuntu 24.04 | i3 | `linuxserver/rdesktop:ubuntu-i3` | not run | available |
| Ubuntu 24.04 | XFCE | `linuxserver/rdesktop:ubuntu-xfce` | not run | available |
| Ubuntu 24.04 | KDE | `linuxserver/rdesktop:ubuntu-kde` | not run | available |
| Ubuntu 24.04 | MATE | `linuxserver/rdesktop:ubuntu-mate` | not run | available |
| Ubuntu 24.04 | IceWM | `linuxserver/rdesktop:ubuntu-icewm` | not run | available |

The Openbox verification connected with FreeRDP, started the xrdp session, ran
Openbox, opened an xterm, and captured the rendering. Openbox has a black
desktop with no windows, so the first screenshot was black; the xterm confirms
the session is live.

![Ubuntu Openbox over RDP](validation/ubuntu-openbox-rdp.png)

LinuxServer has deprecated the non-Ubuntu `rdesktop` tags. Debian, Fedora, Arch,
and Alpine are validated as console installers; their window-manager images are
not currently available from that project.

## How to reproduce

```sh
make check
make e2e-docker
make e2e-distros
test/wm/rdp.sh ubuntu-openbox
```

FreeRDP connection:

```sh
# Linux
xfreerdp /v:127.0.0.1:3389 /u:abc /p:abc /cert:ignore \
  /size:1280x800 /dynamic-resolution +auto-reconnect

# macOS
sdl-freerdp /v:127.0.0.1:3389 /u:abc /p:abc /cert:ignore \
  /size:1280x800 /dynamic-resolution +auto-reconnect
```

macOS users should use `sdl-freerdp`, which needs no X11. If using `xfreerdp`,
launch XQuartz by full path (`open /Applications/Utilities/XQuartz.app`), then
`export DISPLAY=:0`; XQuartz may require a logout/login after installation.

## Cleanup

```sh
docker rm -f lsinst-wm-ubuntu-openbox
docker image rm lsinst-e2e lsinst-e2e-debian lsinst-e2e-ubuntu \
  lsinst-e2e-fedora lsinst-e2e-arch lsinst-e2e-alpine
```

The E2E scripts run containers with `--rm`. The window-manager script removes its
temporary verification container before starting the session you test.

## Not yet validated

- Graphical LSI wizard under each window manager (the GUI front is not built yet).
- Wayland compositors (Weston/Sway/GNOME/KDE) and real GNOME/KDE RDP sessions.
- Windows and macOS GUI fronts.
- Signed releases and rollback in a live upgrade.

These belong to the M4 GUI and M7 hardening milestones in the
[development plan](DEVELOPMENT-PLAN.md).
