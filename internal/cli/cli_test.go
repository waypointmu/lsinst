package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/record"
)

func makeRelease(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := "#!/bin/sh\necho hello\n"
	if err := tw.WriteHeader(&tar.Header{Name: "app", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.tar.gz"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(hex.EncodeToString(sum[:])+"  app.tar.gz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func makeScript(t *testing.T, releaseDir string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "installer.lua")
	body := fmt.Sprintf(`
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
  source = { provider = "path", path = %q, asset = "app.tar.gz", checksums = "SHA256SUMS" },
  payload = { kind = "archive" },
  install = {
    binary = { from = "app", to = "bin/app" },
    path = { dirs = { "bin" }, target = "login" },
  },
}
installer.pages{ "welcome" }
`, releaseDir)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func testConfig(home string) Config {
	env := map[string]string{
		"HOME":  home,
		"SHELL": "/bin/bash",
		"PATH":  "/usr/bin:/bin",
	}
	return Config{Stdin: strings.NewReader(""), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Env: env, Interactive: false}
}

func TestVersionHelpUnknown(t *testing.T) {
	cfg := testConfig(t.TempDir())
	if code := Run([]string{"version"}, cfg); code != 0 {
		t.Fatalf("version exit = %d", code)
	}
	if code := Run([]string{"help"}, cfg); code != 0 {
		t.Fatalf("help exit = %d", code)
	}
	if code := Run([]string{"bogus"}, cfg); code != 2 {
		t.Fatalf("unknown exit = %d", code)
	}
}

func TestPlanJSON(t *testing.T) {
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(t.TempDir())
	code := Run([]string{"plan", "--json", script}, cfg)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	var plan lifecycle.ProductPlan
	if err := json.Unmarshal(cfg.Stdout.(*bytes.Buffer).Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.App != "com.example.app" || plan.Layout.Kind != "xdg" || len(plan.Components) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Components[0].Version != "1.0.0" || plan.Components[0].Asset.Name != "app.tar.gz" {
		t.Fatalf("component = %+v", plan.Components[0])
	}
}

func TestPlanFlagsAfterScript(t *testing.T) {
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(t.TempDir())
	if code := Run([]string{"plan", script, "--json"}, cfg); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	var plan lifecycle.ProductPlan
	if err := json.Unmarshal(cfg.Stdout.(*bytes.Buffer).Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.App != "com.example.app" || len(plan.Components) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestDoctorJSON(t *testing.T) {
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(t.TempDir())
	if code := Run([]string{"doctor", "--json", script}, cfg); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	var report map[string]any
	if err := json.Unmarshal(cfg.Stdout.(*bytes.Buffer).Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	lay, ok := report["layout"].(map[string]any)
	if !ok || lay["kind"] != "xdg" {
		t.Fatalf("layout = %#v", report["layout"])
	}
}

func TestUserInstallAndUninstall(t *testing.T) {
	home := t.TempDir()
	state := t.TempDir()
	cache := t.TempDir()
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(home)

	code := Run([]string{"run", "--yes", "--front", "silent", "--state-home", state, "--cache-home", cache, script}, cfg)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	bin := filepath.Join(home, ".local", "bin", "app")
	body, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "echo hello") {
		t.Fatalf("binary = %q", body)
	}
	recordPath := filepath.Join(state, "lsinst", "records", "com.example.app.json")
	if _, err := os.Stat(recordPath); err != nil {
		t.Fatal(err)
	}
	if !hasMarker(home) {
		t.Fatal("PATH block was not added")
	}

	cfg2 := testConfig(home)
	code = Run([]string{"uninstall", "--yes", "--front", "silent", "--state-home", state, "--app", "com.example.app"}, cfg2)
	if code != 0 {
		t.Fatalf("uninstall exit = %d, stderr = %s", code, cfg2.Stderr.(*bytes.Buffer).String())
	}
	if _, err := os.Stat(bin); !os.IsNotExist(err) {
		t.Fatalf("binary still exists: %v", err)
	}
	if _, err := os.Stat(recordPath); !os.IsNotExist(err) {
		t.Fatalf("record still exists: %v", err)
	}
	if hasMarker(home) {
		t.Fatal("PATH block was not removed")
	}
}

// A script that asks for target = "both" gets the block in the login profile and in the interactive startup file,
// so a terminal opened without logging in again finds the command; uninstall takes both out.
func TestScriptPathTargetBoth(t *testing.T) {
	home := t.TempDir()
	state := t.TempDir()
	cache := t.TempDir()
	script := makeScript(t, makeRelease(t))
	body, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte(strings.Replace(string(body), `target = "login"`, `target = "both"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".bashrc"), []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(home)
	if code := Run([]string{"run", "--yes", "--front", "silent", "--shell", "bash", "--state-home", state, "--cache-home", cache, script}, cfg); code != 0 {
		t.Fatalf("run exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	for _, f := range []string{".bashrc", ".profile"} {
		b, err := os.ReadFile(filepath.Join(home, f))
		if err != nil || !strings.Contains(string(b), "# >>> lsinst path >>>") {
			t.Errorf("%s has no PATH block (err %v): %q", f, err, b)
		}
	}
	cfg2 := testConfig(home)
	if code := Run([]string{"uninstall", "--yes", "--front", "silent", "--state-home", state, "--app", "com.example.app"}, cfg2); code != 0 {
		t.Fatalf("uninstall exit = %d, stderr = %s", code, cfg2.Stderr.(*bytes.Buffer).String())
	}
	if hasMarker(home) {
		t.Error("a PATH block is left after uninstall")
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".bashrc")); !strings.Contains(string(b), "# mine") {
		t.Errorf("the player's own .bashrc lines are gone: %q", b)
	}
}

func TestInstallRecordsList(t *testing.T) {
	home := t.TempDir()
	state := t.TempDir()
	cache := t.TempDir()
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(home)
	if code := Run([]string{"run", "--yes", "--front", "silent", "--state-home", state, "--cache-home", cache, script}, cfg); code != 0 {
		t.Fatalf("run exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	cfg2 := testConfig(home)
	if code := Run([]string{"list", "--json", "--state-home", state}, cfg2); code != 0 {
		t.Fatalf("list exit = %d, stderr = %s", code, cfg2.Stderr.(*bytes.Buffer).String())
	}
	var list []record.Record
	if err := json.Unmarshal(cfg2.Stdout.(*bytes.Buffer).Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].App != "com.example.app" {
		t.Fatalf("list = %+v", list)
	}
}

func hasMarker(home string) bool {
	found := false
	_ = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || found || d.IsDir() {
			return nil
		}
		body, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(body), "# >>> lsinst path >>>") {
			found = true
		}
		return nil
	})
	return found
}

func TestReorderComponentFlag(t *testing.T) {
	got := reorderArgs([]string{"installer.lua", "--yes", "--component", "tui", "--prefix", "/tmp/x"})
	want := []string{"--yes", "--component", "tui", "--prefix", "/tmp/x", "installer.lua"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("reorderArgs = %q, want %q", got, want)
	}
}

func bundledScript(t *testing.T, releaseDir, bundledVersion string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "payload", "app"), []byte("#!/bin/sh\necho bundled\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`
installer.meta{ id = "com.example.app", short = "app", name = "Test App", version = "1.0.0",
  capabilities = { "network", "filesystem" } }
installer.layout{ kind = "xdg" }
installer.component{
  id = "app",
  source = { provider = "path", path = %q, asset = "app.tar.gz", checksums = "SHA256SUMS" },
  bundled = { path = "payload", version = %q },
  install = { binary = { from = "app", to = "bin/app" } },
}
`, releaseDir, bundledVersion)
	path := filepath.Join(dir, "installer.lua")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func planOrigin(t *testing.T, script string, extra ...string) string {
	t.Helper()
	cfg := testConfig(t.TempDir())
	args := append([]string{"plan", "--json"}, extra...)
	if code := Run(append(args, script), cfg); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	var plan lifecycle.ProductPlan
	if err := json.Unmarshal(cfg.Stdout.(*bytes.Buffer).Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	return plan.Components[0].Origin
}

func TestSourceModes(t *testing.T) {
	rel := makeRelease(t)
	older := bundledScript(t, rel, "0.5.0")
	newer := bundledScript(t, rel, "9.0.0")
	cases := []struct {
		name, script, want string
		args               []string
	}{
		{"auto takes a newer release", older, "fetched", nil},
		{"auto keeps a bundled copy that is as new", newer, "bundled", nil},
		{"bundled forced", older, "bundled", []string{"--source", "bundled"}},
		{"fetch forced", newer, "fetched", []string{"--source", "fetch"}},
		{"offline uses the bundle", older, "bundled", []string{"--offline"}},
		{"ask without a way to ask keeps the bundle", older, "bundled", []string{"--source", "ask"}},
		{"ask with --yes keeps the bundle", older, "bundled", []string{"--source", "ask", "--yes"}},
		{"the source option takes the newer release", older, "fetched", []string{"--opt", "source=auto"}},
		{"the source option can ask", older, "bundled", []string{"--opt", "source=ask"}},
		{"unreachable release falls back to the bundle", bundledScript(t, filepath.Join(t.TempDir(), "missing"), "0.5.0"), "bundled", nil},
	}
	for _, tc := range cases {
		if got := planOrigin(t, tc.script, tc.args...); got != tc.want {
			t.Errorf("%s: origin = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestSessionProtocol(t *testing.T) {
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(t.TempDir())
	cfg.Stdin = strings.NewReader(`{"id":1,"op":"describe","answers":{}}
{"id":2,"op":"preview","answers":{},"want":["app"]}
{"id":3,"op":"command","answers":{"scope":"user","components":["app"]}}
{"id":4,"op":"nope"}
`)
	if code := Run([]string{"session", script}, cfg); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	var replies []map[string]any
	dec := json.NewDecoder(cfg.Stdout.(*bytes.Buffer))
	for dec.More() {
		var r map[string]any
		if err := dec.Decode(&r); err != nil {
			t.Fatal(err)
		}
		replies = append(replies, r)
	}
	if len(replies) != 4 {
		t.Fatalf("got %d replies", len(replies))
	}
	desc := replies[0]["result"].(map[string]any)
	if desc["app"] != "com.example.app" || len(desc["pages"].([]any)) == 0 {
		t.Fatalf("describe = %v", desc)
	}
	if order := replies[1]["result"].(map[string]any)["order"].([]any); len(order) != 1 || order[0] != "app" {
		t.Fatalf("preview = %v", replies[1])
	}
	argv := replies[2]["result"].(map[string]any)["argv"].([]any)
	joined := fmt.Sprint(argv)
	if !strings.Contains(joined, "--events json") || !strings.Contains(joined, "--component app") {
		t.Fatalf("command argv = %v", argv)
	}
	if replies[3]["ok"] != false {
		t.Fatalf("unknown op should fail: %v", replies[3])
	}
}

func TestEventsStream(t *testing.T) {
	home := t.TempDir()
	script := makeScript(t, makeRelease(t))
	cfg := testConfig(home)
	code := Run([]string{"run", "--yes", "--events", "json", "--state-home", t.TempDir(), "--cache-home", t.TempDir(), script}, cfg)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	var last map[string]any
	steps := 0
	dec := json.NewDecoder(cfg.Stdout.(*bytes.Buffer))
	for dec.More() {
		var ev map[string]any
		if err := dec.Decode(&ev); err != nil {
			t.Fatal(err)
		}
		if ev["event"] == "step" {
			steps++
		}
		last = ev
	}
	if steps == 0 || last["event"] != "done" || last["ok"] != true {
		t.Fatalf("steps=%d last=%v", steps, last)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "app")); err != nil {
		t.Fatal(err)
	}
}

func TestEventsReportFailure(t *testing.T) {
	cfg := testConfig(t.TempDir())
	script := makeScript(t, filepath.Join(t.TempDir(), "missing"))
	code := Run([]string{"run", "--yes", "--events", "json", script}, cfg)
	if code == 0 {
		t.Fatal("expected a failure")
	}
	out := cfg.Stdout.(*bytes.Buffer).String()
	if !strings.Contains(out, `"event":"done"`) || !strings.Contains(out, `"ok":false`) {
		t.Fatalf("no failure event: %s", out)
	}
}

func TestUnattendedFlagsReachTheInstall(t *testing.T) {
	cfg := testConfig(t.TempDir())
	script := makeScript(t, makeRelease(t))
	code := Run([]string{"plan", "--json", "--component", "app", "--exclude", "nothing", script}, cfg)
	if code == 0 {
		t.Fatal("an unknown --exclude should be refused")
	}
	if !strings.Contains(cfg.Stderr.(*bytes.Buffer).String(), "unknown component") {
		t.Fatalf("stderr = %s", cfg.Stderr.(*bytes.Buffer).String())
	}
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
