# Window manager and RDP validation

LSI tests window managers through real desktop sessions exposed over RDP. The
harness uses the LinuxServer.io `rdesktop` images, which package a distribution,
a desktop/window manager, xrdp, and a browser-free session.

## Matrix

| Distribution | Window manager | Image tag | Status |
|---|---|---|---|
| Ubuntu 24.04 | Openbox | `linuxserver/rdesktop:ubuntu-openbox` | RDP verified; awaiting visual test |
| Ubuntu 24.04 | i3 | `linuxserver/rdesktop:ubuntu-i3` | available |
| Ubuntu 24.04 | XFCE | `linuxserver/rdesktop:ubuntu-xfce` | available |
| Ubuntu 24.04 | KDE | `linuxserver/rdesktop:ubuntu-kde` | available |
| Ubuntu 24.04 | MATE | `linuxserver/rdesktop:ubuntu-mate` | available |
| Ubuntu 24.04 | IceWM | `linuxserver/rdesktop:ubuntu-icewm` | available |

LinuxServer has deprecated non-Ubuntu `rdesktop` tags; Debian, Fedora, Arch, and
Alpine are validated in the console distro matrix instead (`test/e2e/matrix.sh`).
A window-manager image for those distributions would need a maintained RDP
image or a small local Dockerfile.

## Start a session

```sh
test/wm/rdp.sh ubuntu-openbox
```

The script:

1. pulls the image and starts xrdp on port 3389;
2. builds `lsinst` for the image architecture;
3. copies `lsinst` and a self-contained demo installer to `/config`;
4. verifies RDP with `xfreerdp` under Xvfb;
5. removes the validation container;
6. starts a fresh container for your test and leaves it running.

FreeRDP:

```sh
# Linux
xfreerdp /v:127.0.0.1:3389 /u:abc /p:abc /cert:ignore \
  /size:1280x800 /dynamic-resolution +auto-reconnect

# macOS (no X11 needed)
sdl-freerdp /v:127.0.0.1:3389 /u:abc /p:abc /cert:ignore \
  /size:1280x800 /dynamic-resolution +auto-reconnect
```

macOS note: `sdl-freerdp` ships with the Homebrew `freerdp` formula. If you use
`xfreerdp`, launch XQuartz by full path
(`open /Applications/Utilities/XQuartz.app`), then `export DISPLAY=:0`. XQuartz
may ask you to log out and back in after installation. Microsoft Remote Desktop
works with the same host, port, and credentials.

If the Openbox desktop looks black, that is the empty desktop. Open a terminal
from the Openbox menu, or run:

```sh
test/wm/open-terminal.sh
```

## Inside the session

```sh
/config/lsinst plan --json /config/lsinst-demo/installer.lua
/config/lsinst run --yes --front console /config/lsinst-demo/installer.lua
/config/lsinst record --app com.example.lsidemo --json
/config/lsinst uninstall --app com.example.lsidemo --yes --front console
```

The demo installs under `/config/.local`, adds a reversible PATH block, installs
and validates a desktop entry, and records everything.

## Cleanup

```sh
docker rm -f lsinst-wm-ubuntu-openbox
```

The validation script removes its temporary container before starting the fresh
session. No test container is left behind unless it is the session you are
testing.

## Why not real FreeRDP on every CI runner?

FreeRDP needs an X11 or Wayland display, and CI runners are usually headless.
The verification step runs `xfreerdp` inside a disposable Ubuntu container with
Xvfb. That proves the RDP server, authentication, desktop session, and window
rendering. The visual user test remains a manual step on your workstation or on
the Azure desktop VM.
