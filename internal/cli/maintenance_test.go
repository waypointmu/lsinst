package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/lsinst/internal/record"
)

// run runs the installer script with these answers on stdin, as a person at a terminal would.
func runPlain(t *testing.T, home, state, cache, script, stdin string, extra ...string) (int, string, string) {
	t.Helper()
	cfg := testConfig(home)
	cfg.Stdin = strings.NewReader(stdin)
	cfg.Interactive = true
	args := append([]string{"run", "--front", "plain", "--state-home", state, "--cache-home", cache}, extra...)
	code := Run(append(args, script), cfg)
	return code, cfg.Stdout.(*bytes.Buffer).String(), cfg.Stderr.(*bytes.Buffer).String()
}

func installFirst(t *testing.T) (home, state, cache, script string) {
	t.Helper()
	home, state, cache = t.TempDir(), t.TempDir(), t.TempDir()
	script = makeScript(t, makeRelease(t))
	cfg := testConfig(home)
	if code := Run([]string{"run", "--yes", "--front", "silent", "--state-home", state, "--cache-home", cache, script}, cfg); code != 0 {
		t.Fatalf("first install exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	return
}

func loadRecord(t *testing.T, state string) record.Record {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(state, "lsinst", "records", "com.example.app.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r record.Record
	if err := jsonUnmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// A second run of an installed app offers update/repair, change and uninstall before anything else.
func TestSecondRunOffersMaintenance(t *testing.T) {
	home, state, cache, script := installFirst(t)
	// 4 is "Quit" (there are three actions)
	code, out, _ := runPlain(t, home, state, cache, script, "4\n")
	if code != 130 {
		t.Errorf("quitting exit = %d, want 130\n%s", code, out)
	}
	for _, want := range []string{"is installed for you", "Repair", "Change what is installed", "Uninstall", "Quit"} {
		if !strings.Contains(out, want) {
			t.Errorf("the maintenance page lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "app")); err != nil {
		t.Errorf("quitting changed the install: %v", err)
	}
}

// Repair puts the same version back, keeping the choices, and does not grow the record with every run.
func TestRepairKeepsChoicesAndTheRecordSmall(t *testing.T) {
	home, state, cache, script := installFirst(t)
	bin := filepath.Join(home, ".local", "bin", "app")
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for i := 0; i < 3; i++ {
		code, out, errOut := runPlain(t, home, state, cache, script, "1\ny\n")
		if code != 0 {
			t.Fatalf("repair %d exit = %d\n%s\n%s", i, code, out, errOut)
		}
		if !strings.Contains(out, "Repair now?") {
			t.Errorf("repair %d did not ask to repair:\n%s", i, out)
		}
		if _, err := os.Stat(bin); err != nil {
			t.Fatalf("repair %d did not put the program back: %v", i, err)
		}
		b, _ := os.ReadFile(filepath.Join(state, "lsinst", "records", "com.example.app.json"))
		sizes = append(sizes, len(b))
	}
	if sizes[2] > sizes[1]+200 {
		t.Errorf("the record grows with every run: %v", sizes)
	}
	r := loadRecord(t, state)
	if r.Previous == nil || r.Previous.Previous != nil {
		t.Errorf("the record should keep one step back, no more: %+v", r.Previous)
	}
	if r.Selection == nil || len(r.Selection.Components) != 1 || r.Selection.Components[0] != "app" {
		t.Errorf("the choices were not recorded: %+v", r.Selection)
	}
	if len(r.Selection.Offered) != 1 || r.Selection.Offered[0] != "app" {
		t.Errorf("what was offered was not recorded: %+v", r.Selection.Offered)
	}
}

// Uninstall from the second run's page removes the program, its PATH block and the record.
func TestUninstallFromTheSecondRun(t *testing.T) {
	home, state, cache, script := installFirst(t)
	if !hasMarker(home) {
		t.Fatal("the first install added no PATH block")
	}
	code, out, errOut := runPlain(t, home, state, cache, script, "3\ny\n")
	if code != 0 {
		t.Fatalf("uninstall exit = %d\n%s\n%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "app")); !os.IsNotExist(err) {
		t.Errorf("the program is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(state, "lsinst", "records", "com.example.app.json")); !os.IsNotExist(err) {
		t.Errorf("the record is still there: %v", err)
	}
	if hasMarker(home) {
		t.Error("the PATH block is still there")
	}
	// and with nothing installed the wizard is the ordinary one
	code, out, _ = runPlain(t, home, state, cache, script, "n\n")
	if strings.Contains(out, "is installed") {
		t.Errorf("an uninstalled app is offered maintenance:\n%s", out)
	}
	_ = code
}

// Saying no to the confirmation changes nothing.
func TestUninstallAsksFirst(t *testing.T) {
	home, state, cache, script := installFirst(t)
	code, _, _ := runPlain(t, home, state, cache, script, "3\nn\n")
	if code != 130 {
		t.Errorf("declined uninstall exit = %d, want 130", code)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "app")); err != nil {
		t.Errorf("the program went though uninstall was declined: %v", err)
	}
}

// A reinstall from a shell that already has the program's folder on PATH must not forget the PATH block the first
// install added (it is how uninstall knows to remove it).
func TestReinstallKeepsThePathBlockForUninstall(t *testing.T) {
	home, state, cache, script := installFirst(t)
	cfg := testConfig(home)
	cfg.Env["PATH"] = filepath.Join(home, ".local", "bin") + ":/usr/bin:/bin" // the folder is on PATH this time
	if code := Run([]string{"run", "--yes", "--front", "silent", "--state-home", state, "--cache-home", cache, script}, cfg); code != 0 {
		t.Fatalf("reinstall exit = %d, stderr = %s", code, cfg.Stderr.(*bytes.Buffer).String())
	}
	r := loadRecord(t, state)
	added := 0
	for _, p := range r.Integration.PathEntries {
		if p.Status == record.PathAdded {
			added++
		}
	}
	if added == 0 {
		t.Fatalf("the reinstall forgot the PATH block: %+v", r.Integration.PathEntries)
	}
	cfg2 := testConfig(home)
	if code := Run([]string{"uninstall", "--yes", "--front", "silent", "--state-home", state, "--app", "com.example.app"}, cfg2); code != 0 {
		t.Fatalf("uninstall exit = %d, stderr = %s", code, cfg2.Stderr.(*bytes.Buffer).String())
	}
	if hasMarker(home) {
		t.Error("the PATH block was left behind")
	}
}
