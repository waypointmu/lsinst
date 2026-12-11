#!/bin/bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

tag=${1:-ubuntu-openbox}
mode=${2:-}
name="lsinst-wm-${tag//\//-}"
image="docker.io/linuxserver/rdesktop:${tag}"
work="$root/.wm"

cleanup() {
  docker rm -f "$name" >/dev/null 2>&1 || true
}

if [ "$mode" = "--cleanup" ]; then
  cleanup
  echo "Removed $name"
  exit 0
fi

cleanup
mkdir -p "$work"
docker pull "$image" >/dev/null

start() {
  cleanup
  docker run -d \
    --name "$name" \
    --security-opt seccomp=unconfined \
    -e PUID=1000 -e PGID=1000 -e TZ=Etc/UTC \
    -p 3389:3389 \
    --shm-size=1g \
    "$image" >/dev/null
  for _ in $(seq 1 60); do
    if docker logs "$name" 2>&1 | grep -q '3389 port.*succeeded'; then
      break
    fi
    sleep 1
  done
  sleep 1
}

prepare_demo() {
  arch=$(docker image inspect "$image" --format '{{.Architecture}}')
  case "$arch" in
    amd64|arm64) ;;
    *) echo "unsupported image architecture: $arch" >&2; exit 1 ;;
  esac
  GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
    go build -trimpath -o "$work/lsinst" ./cmd/lsinst

  demo="$work/demo"
  rm -rf "$demo"
  mkdir -p "$demo/release"
  cat > "$demo/release/app" <<'SH'
#!/bin/sh
echo hello from lsinst
SH
  cat > "$demo/release/maintenance.sh" <<'SH'
#!/bin/sh
echo maintenance
SH
  cat > "$demo/release/app.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=LSI Demo
Exec=app %U
Icon=app
Categories=Utility;
DESKTOP
  chmod 0755 "$demo/release/app" "$demo/release/maintenance.sh"
  tar -C "$demo/release" -czf "$demo/release/app.tar.gz" app maintenance.sh app.desktop
  (cd "$demo/release" && sha256sum app.tar.gz > SHA256SUMS)
  cat > "$demo/installer.lua" <<'LUA'
installer.meta{
  id = "com.example.lsidemo",
  short = "lsidemo",
  name = "LSI Demo",
  version = "1.0.0",
  capabilities = { "filesystem", "process" },
}
installer.layout{ kind = "xdg" }
installer.component{
  id = "app",
  source = { provider = "path", path = "release", asset = "app.tar.gz", checksums = "SHA256SUMS" },
  payload = { kind = "archive" },
  install = {
    binary = { from = "app", to = "bin/lsidemo" },
    files = { { from = "maintenance.sh", to = "share/lsidemo/maintenance.sh", mode = "0755" } },
    desktop = { file = "app.desktop" },
    path = { dirs = { "bin" }, target = "login" },
  },
}
installer.pages{ "welcome" }
LUA

  docker cp "$work/lsinst" "$name:/config/lsinst"
  docker cp "$demo/." "$name:/config/lsinst-demo"
  docker exec "$name" chown -R abc:abc /config/lsinst /config/lsinst-demo
  docker exec "$name" chmod 0755 /config/lsinst
  docker exec "$name" chmod -R a+rX /config/lsinst-demo
}

verify_rdp() {
  rm -f "$work/rdp.png"
  echo "== verifying RDP with xfreerdp under Xvfb =="
  case "$(uname -m)" in
    arm64|aarch64) plat=linux/arm64 ;;
    x86_64|amd64) plat=linux/amd64 ;;
    *) plat=linux/amd64 ;;
  esac
  docker run --rm \
    --platform "$plat" \
    --add-host host.docker.internal:host-gateway \
    -v "$work:/out" \
    ubuntu:24.04 bash -lc '
      apt-get update -qq
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq freerdp2-x11 xvfb imagemagick >/dev/null
      Xvfb :99 -screen 0 1280x800x24 >/dev/null 2>&1 &
      sleep 1
      DISPLAY=:99 xfreerdp /v:host.docker.internal:3389 /u:abc /p:abc /cert:ignore /size:1024x768 >/tmp/xfreerdp.log 2>&1 &
      sleep 8
      DISPLAY=:99 import -window root /out/rdp.png
      echo "--- xfreerdp log ---"
      tail -20 /tmp/xfreerdp.log
    ' || true
  if [ -s "$work/rdp.png" ]; then
    echo "RDP screenshot: $work/rdp.png"
  else
    echo "RDP verification did not produce a screenshot" >&2
  fi
}

start
prepare_demo
if [ "$mode" != "--no-verify" ]; then
  verify_rdp
fi

echo "== restarting a clean session for your test =="
start
prepare_demo

cat <<EOF

RDP is running: $name
Image:         $image
User/password: abc / abc
Port:          3389

FreeRDP from this machine:
  Linux:  xfreerdp /v:127.0.0.1:3389 /u:abc /p:abc /cert:ignore /size:1280x800 /dynamic-resolution +auto-reconnect
  macOS:  sdl-freerdp /v:127.0.0.1:3389 /u:abc /p:abc /cert:ignore /size:1280x800 /dynamic-resolution +auto-reconnect

macOS note: use sdl-freerdp (shipped with the Homebrew freerdp formula); it
needs no X11. If you prefer xfreerdp, launch XQuartz by full path
(\`open /Applications/Utilities/XQuartz.app\`) and \`export DISPLAY=:0\`.
Microsoft Remote Desktop works with the same host/port/credentials.

Inside the RDP desktop, open a terminal and run:

  /config/lsinst plan --json /config/lsinst-demo/installer.lua
  /config/lsinst run --yes --front console /config/lsinst-demo/installer.lua
  /config/lsinst record --app com.example.lsidemo --json
  /config/lsinst uninstall --app com.example.lsidemo --yes --front console

This installs the demo under /config/.local, adds a reversible PATH block,
installs and validates a desktop entry, and records everything.

Cleanup when done:
  docker rm -f $name

Other window managers:
  test/wm/rdp.sh ubuntu-i3
  test/wm/rdp.sh ubuntu-xfce
  test/wm/rdp.sh ubuntu-kde
  test/wm/rdp.sh ubuntu-mate
  test/wm/rdp.sh ubuntu-icewm
EOF
