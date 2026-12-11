#!/bin/bash
set -euo pipefail

release=/opt/e2e/release
installer=/opt/e2e/installer.lua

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
chmod 0755 "$release/app" "$release/maintenance.sh"
tar -C "$release" -czf "$release/app.tar.gz" app maintenance.sh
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
    path = { dirs = { "bin" }, target = "login" },
  },
}

installer.pages{ "welcome" }
LUA
chmod 0644 "$installer"

rm -rf /home/test/.profile /home/test/.bash_profile /home/test/.bash_login
rm -rf /home/test/.local /home/test/.config /home/test/.cache

as_test() {
  runuser -u test -- env HOME=/home/test PATH=/usr/local/bin:/usr/bin:/bin SHELL=/bin/bash "$@"
}

as_root() {
  env HOME=/root PATH=/usr/local/bin:/usr/bin:/bin "$@"
}

echo "== plan =="
as_test lsinst plan --json "$installer" | grep -q '"app": "com.example.app"'
as_test lsinst doctor --json "$installer" | grep -q '"kind": "xdg"'

echo "== user install =="
as_test lsinst run --yes --front silent "$installer"
test -x /home/test/.local/bin/app
test -f /home/test/.local/share/app/maintenance.sh
test -f /home/test/.local/state/lsinst/records/com.example.app.json
grep -q "lsinst path" /home/test/.profile
as_test /home/test/.local/bin/app | grep -q hello
as_test lsinst record --app com.example.app --json | grep -q '"version": "1.0.0"'
as_test lsinst list --json | grep -q 'com.example.app'

echo "== user uninstall =="
as_test lsinst uninstall --app com.example.app --yes --front silent
test ! -e /home/test/.local/bin/app
test ! -e /home/test/.local/share/app/maintenance.sh
test ! -e /home/test/.local/state/lsinst/records/com.example.app.json
if grep -q "lsinst path" /home/test/.profile 2>/dev/null; then
  echo "PATH block was not removed" >&2
  exit 1
fi

echo "== global install =="
as_root lsinst run --scope global --method files --prefix /usr/local --yes --front silent "$installer"
test -x /usr/local/bin/app
test -f /usr/local/share/app/maintenance.sh
test -f /var/lib/lsinst/records/com.example.app.json

echo "== global uninstall =="
as_root lsinst uninstall --scope global --app com.example.app --yes --front silent
test ! -e /usr/local/bin/app
test ! -e /usr/local/share/app/maintenance.sh
test ! -e /var/lib/lsinst/records/com.example.app.json

echo "E2E OK"
