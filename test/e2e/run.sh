#!/bin/bash
set -euo pipefail

release=/opt/e2e/release
installer=/opt/e2e/installer.lua
root_mode=${E2E_ROOT:-0}
if [ "$root_mode" = 1 ]; then
  test_home=/root
else
  test_home=/home/test
fi
test_shell=${E2E_SHELL:-/bin/bash}

rm -rf "$release" "$installer"
mkdir -p "$release"

cat > "$release/app" <<'SH'
#!/bin/sh
echo hello
SH
cat > "$release/maintenance.sh" <<'SH'
#!/bin/sh
echo maintenance
SH
cat > "$release/app.desktop" <<'DESKTOP'
[Desktop Entry]
Type=Application
Name=Test App
Exec=app %U
Icon=app
Categories=Utility;
DESKTOP
chmod 0755 "$release/app" "$release/maintenance.sh"
tar -C "$release" -czf "$release/app.tar.gz" app maintenance.sh app.desktop
(cd "$release" && sha256sum app.tar.gz > SHA256SUMS)
chmod -R a+rX "$release"

cat > "$installer" <<'LUA'
installer.meta{
  id = "com.example.app",
  short = "app",
  name = "Test App",
  version = "1.0.0",
  capabilities = { "network", "filesystem", "process" },
}

installer.layout{ kind = "xdg" }

installer.component{
  id = "app",
  source = {
    provider = "path",
    path = "/opt/e2e/release",
    asset = "app.tar.gz",
    checksums = "SHA256SUMS",
  },
  payload = { kind = "archive" },
  install = {
    binary = { from = "app", to = "bin/app" },
    files = {
      { from = "maintenance.sh", to = "share/app/maintenance.sh", mode = "0755" },
    },
    desktop = { file = "app.desktop" },
    path = { dirs = { "bin" }, target = "login" },
  },
}

installer.pages{ "welcome" }
LUA
chmod 0644 "$installer"

rm -f "$test_home/.profile" "$test_home/.bash_profile" "$test_home/.bash_login" "$test_home/.zprofile"
rm -rf "$test_home/.local" "$test_home/.config" "$test_home/.cache"

as_test() {
  if [ "$root_mode" = 1 ]; then
    env HOME="$test_home" PATH=/usr/local/bin:/usr/bin:/bin SHELL="$test_shell" "$@"
  else
    runuser -u test -- env HOME="$test_home" PATH=/usr/local/bin:/usr/bin:/bin SHELL="$test_shell" "$@"
  fi
}

as_root() {
  env HOME=/root PATH=/usr/local/bin:/usr/bin:/bin "$@"
}

echo "== plan =="
as_test lsinst plan --json "$installer" | grep -q '"app": "com.example.app"'
as_test lsinst doctor --json "$installer" | grep -q '"kind": "xdg"'

echo "== user install =="
as_test lsinst run --yes --front silent "$installer"
test -x "$test_home/.local/bin/app"
test -f "$test_home/.local/share/app/maintenance.sh"
test -f "$test_home/.local/share/applications/app.desktop"
grep -q "Exec=$test_home/.local/bin/app %U" "$test_home/.local/share/applications/app.desktop"
test -f "$test_home/.local/state/lsinst/records/com.example.app.json"
grep -q "lsinst path" "$test_home/.profile"
as_test "$test_home/.local/bin/app" | grep -q hello
as_test lsinst record --app com.example.app --json | grep -q '"version": "1.0.0"'
as_test lsinst list --json | grep -q 'com.example.app'

echo "== user uninstall =="
as_test lsinst uninstall --app com.example.app --yes --front silent
test ! -e "$test_home/.local/bin/app"
test ! -e "$test_home/.local/share/app/maintenance.sh"
test ! -e "$test_home/.local/share/applications/app.desktop"
test ! -e "$test_home/.local/state/lsinst/records/com.example.app.json"
if grep -q "lsinst path" "$test_home/.profile" 2>/dev/null; then
  echo "PATH block was not removed" >&2
  exit 1
fi

echo "== global install =="
as_root lsinst run --scope global --method files --prefix /usr/local --yes --front silent "$installer"
test -x /usr/local/bin/app
test -f /usr/local/share/app/maintenance.sh
test -f /usr/local/share/applications/app.desktop
grep -q "Exec=/usr/local/bin/app %U" /usr/local/share/applications/app.desktop
test -f /var/lib/lsinst/records/com.example.app.json

echo "== global uninstall =="
as_root lsinst uninstall --scope global --app com.example.app --yes --front silent
test ! -e /usr/local/bin/app
test ! -e /usr/local/share/app/maintenance.sh
test ! -e /usr/local/share/applications/app.desktop
test ! -e /var/lib/lsinst/records/com.example.app.json

echo "E2E OK"
