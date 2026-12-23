package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/registry"
	"github.com/waypointmu/lsinst/internal/wizard"
)

const script = `
installer.meta{ id = "t.app", name = "Test App", version = "2.0.0", capabilities = { "filesystem" } }
installer.ui{ title = "Test App Setup", accent = "#FF8800" }
installer.finish{ launch = { label = "Start Test App", argv = { "$bin/t" }, default = true } }
installer.option{ id = "shortcut", type = "bool", default = true, label = "Create a desktop shortcut" }
installer.component{ id = "gui", title = "Install Test App (GUI)", default = true, gui = true,
  depends = { "tf" }, source = { provider = "local", path = "payload" } }
installer.component{ id = "tui", title = "Install Test App (terminal)", default = true,
  depends = { "tf" }, source = { provider = "local", path = "payload" } }
installer.group{ id = "libs", title = "Install Libraries" }
installer.component{ id = "tf", title = "Standard TF Library", parent = "libs", required = true,
  source = { provider = "local", path = "payload" } }
installer.component{ id = "editor", title = "Object Editor", parent = "libs", depends = { "gui" },
  description = "Edit objects graphically.", source = { provider = "local", path = "payload" } }
`

func newTestModel(t *testing.T, gui bool) *model { return newModelWith(t, gui, nil) }

// newModelWith is newTestModel with an install of the app already there, if rec is not nil.
func newModelWith(t *testing.T, gui bool, rec *record.Record) *model {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "installer.lua")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := lua.Load(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	home := t.TempDir()
	if rec != nil {
		store, err := registry.New(home)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Save(*rec); err != nil {
			t.Fatal(err)
		}
	}
	sess := wizard.New(s, lifecycle.Options{
		Home: home, StateBase: home, CacheBase: home, GUI: gui,
		Env: map[string]string{"HOME": home, "PATH": "/usr/bin"},
	})
	d, err := sess.Describe(wizard.Answers{})
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(Config{Session: sess}, d)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m
}

func press(m *model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "space":
			msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m.Update(msg)
	}
}

func TestWizardPagesFollowTheScript(t *testing.T) {
	m := newTestModel(t, true)
	want := []string{"welcome", "components", "location", "options", "review", "progress", "finish"}
	if strings.Join(m.pages, ",") != strings.Join(want, ",") {
		t.Fatalf("pages = %v", m.pages)
	}
	v := m.View()
	for _, s := range []string{"Test App Setup", "v2.0.0", "Welcome", "STEPS"} {
		if !strings.Contains(v, s) {
			t.Errorf("welcome view lacks %q:\n%s", s, v)
		}
	}
}

func TestComponentsTreeAndDependencies(t *testing.T) {
	m := newTestModel(t, true)
	press(m, "enter")
	v := m.View()
	for _, s := range []string{"Install Test App (GUI)", "Install Test App (terminal)", "Install Libraries", "Standard TF Library", "required", "Object Editor"} {
		if !strings.Contains(v, s) {
			t.Errorf("components view lacks %q:\n%s", s, v)
		}
	}
	if !m.tree.Installed()["tf"] || m.tree.Installed()["editor"] {
		t.Fatalf("installed = %v", m.tree.Installed())
	}
	// move to Object Editor (rows: gui, tui, libs, tf, editor) and tick it: pulls in gui
	press(m, "down", "down", "down", "down", "space")
	if !m.tree.Installed()["editor"] || !m.tree.Installed()["gui"] {
		t.Fatalf("editor not selected: %v", m.tree.Installed())
	}
	// unticking the GUI also unticks the editor that needs it, and says so
	press(m, "up", "up", "up", "up", "space")
	if m.tree.Installed()["gui"] || m.tree.Installed()["editor"] || !strings.Contains(m.status, "Also removed Object Editor") {
		t.Fatalf("gui and editor should both be off (status %q)", m.status)
	}
}

func TestNoGraphicalSessionDisablesGUIComponents(t *testing.T) {
	m := newTestModel(t, false)
	press(m, "enter")
	v := m.View()
	if !strings.Contains(v, "needs a graphical session") {
		t.Errorf("view should say why the GUI client is off:\n%s", v)
	}
	if m.tree.Installed()["gui"] {
		t.Error("gui must not be selected without a graphical session")
	}
	press(m, "down", "down", "down", "down", "space")
	if m.tree.Installed()["editor"] {
		t.Error("editor needs the GUI client and must stay off")
	}
}

func TestScopeSwitchAndReview(t *testing.T) {
	m := newTestModel(t, true)
	press(m, "enter", "enter")
	if m.pageName() != "location" {
		t.Fatalf("page = %s", m.pageName())
	}
	press(m, "space")
	if m.a.Scope != "global" {
		t.Fatalf("scope = %s", m.a.Scope)
	}
	press(m, "n", "n")
	if m.pageName() != "review" {
		t.Fatalf("page = %s", m.pageName())
	}
	v := m.View()
	for _, s := range []string{"Everyone on this computer", "--scope global", "--component"} {
		if !strings.Contains(v, s) {
			t.Errorf("review lacks %q:\n%s", s, v)
		}
	}
}

func TestTooSmallTerminal(t *testing.T) {
	m := newTestModel(t, true)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if !strings.Contains(m.View(), "at least") {
		t.Fatal("a tiny terminal should get an explanation")
	}
}

func TestGlyphsFollowTheLocale(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	chooseGlyphs(env(map[string]string{"LANG": "en_US.UTF-8"}))
	if g != unicodeGlyphs {
		t.Error("a UTF-8 locale should draw with Unicode")
	}
	chooseGlyphs(env(map[string]string{"LANG": "C"}))
	if g != asciiGlyphs {
		t.Error("a non-UTF-8 locale must not get Unicode glyphs")
	}
	chooseGlyphs(env(map[string]string{}))
	if g != asciiGlyphs {
		t.Error("an unset locale is not known to be UTF-8")
	}
	chooseGlyphs(env(map[string]string{"LC_ALL": "C.utf8", "LANG": "C"}))
	if g != unicodeGlyphs {
		t.Error("LC_ALL wins over LANG")
	}
}

func installedRecord(version string) *record.Record {
	now := time.Now().UTC()
	return &record.Record{
		Format: record.FormatV1, App: "t.app", Name: "Test App", Version: version,
		Scope: record.ScopeUser, Method: record.MethodTar, UpdatePolicy: record.UpdateSelf,
		Prefix: "/home/u/.local", Paths: map[string]string{"bin": "/home/u/.local/bin"}, CreatedAt: now, UpdatedAt: now,
		Components: []record.Component{{ID: "tui", Version: version}, {ID: "tf", Version: version}},
		Files:      []record.FileEntry{{Type: record.FileRegular, Path: "/home/u/.local/bin/t"}},
		Selection: &record.Selection{Components: []string{"tui", "tf"}, Options: map[string]string{"shortcut": "false"},
			Offered: []string{"gui", "tui", "tf", "editor"}},
	}
}

func TestInstalledAppStartsOnTheMaintenancePage(t *testing.T) {
	m := newModelWith(t, true, installedRecord("1.0.0"))
	if m.pages[0] != "maintenance" || strings.Contains(strings.Join(m.pages, ","), "welcome") {
		t.Fatalf("pages = %v", m.pages)
	}
	v := m.View()
	for _, s := range []string{"already installed", "Test App 1.0.0 is installed for you", "Update to 2.0.0", "Change what is installed", "Uninstall"} {
		if !strings.Contains(v, s) {
			t.Errorf("maintenance view lacks %q:\n%s", s, v)
		}
	}
}

func TestUpdateKeepsWhatWasChosenAndGoesToReview(t *testing.T) {
	m := newModelWith(t, true, installedRecord("1.0.0"))
	press(m, "enter") // Update
	if m.pageName() != "review" || m.a.Action != "update" {
		t.Fatalf("page %s, action %q", m.pageName(), m.a.Action)
	}
	if got := strings.Join(m.answers().Components, ","); !strings.Contains(got, "tui") || strings.Contains(got, "gui") {
		t.Errorf("the update does not keep the earlier choice: components %q", got)
	}
	if m.answers().Options["shortcut"] != "false" {
		t.Errorf("the option was not kept: %v", m.answers().Options)
	}
	v := m.View()
	if !strings.Contains(v, "Ready to update") {
		t.Errorf("review wording:\n%s", v)
	}
	press(m, "esc") // back goes to the choice, not to questions that were skipped
	if m.pageName() != "maintenance" || m.a.Action != "" {
		t.Errorf("back from the review: page %s action %q", m.pageName(), m.a.Action)
	}
}

// An install made before the record listed what was offered: the update adds the defaults it never had.
func TestUpdateOfAnOldRecordAddsNewDefaults(t *testing.T) {
	rec := installedRecord("1.0.0")
	rec.Selection.Offered = nil
	m := newModelWith(t, true, rec)
	press(m, "enter")
	if got := strings.Join(m.answers().Components, ","); got != "gui,tf,tui" {
		t.Errorf("components %q, want gui,tf,tui", got)
	}
	if v := m.View(); !strings.Contains(v, "New") || !strings.Contains(v, "Install Test App (GUI)") {
		t.Errorf("the review does not say what is added:\n%s", v)
	}
	// without a graphical session the new graphical component is not added
	m = newModelWith(t, false, rec)
	press(m, "enter")
	if got := strings.Join(m.answers().Components, ","); got != "tf,tui" {
		t.Errorf("no gui: components %q", got)
	}
}

func TestChangeGoesThroughTheQuestionsFromWhatWasChosen(t *testing.T) {
	m := newModelWith(t, true, installedRecord("2.0.0"))
	press(m, "down", "enter") // same version: 1 is Repair, 2 is Change
	if m.a.Action != "change" || m.pageName() == "maintenance" || m.pageName() == "review" {
		t.Fatalf("page %s action %q", m.pageName(), m.a.Action)
	}
	if !m.tree.Installed()["tui"] || m.tree.Installed()["gui"] {
		t.Errorf("the tree does not start from what was chosen: %v", m.tree.Installed())
	}
}

func TestUninstallAsksBeforeGoing(t *testing.T) {
	m := newModelWith(t, true, installedRecord("2.0.0"))
	press(m, "down", "down", "enter")
	if !m.confirming || m.a.Action != "uninstall" {
		t.Fatalf("confirming %v action %q", m.confirming, m.a.Action)
	}
	if v := m.View(); !strings.Contains(v, "Enter to uninstall") {
		t.Errorf("no confirmation shown:\n%s", v)
	}
	press(m, "x") // anything else: back to the choice
	if m.confirming || m.pageName() != "maintenance" {
		t.Errorf("declining did not go back: confirming %v page %s", m.confirming, m.pageName())
	}
}

func TestAPackageManagedInstallIsNotOffered(t *testing.T) {
	rec := installedRecord("1.0.0")
	rec.UpdatePolicy = record.UpdatePackageManager
	m := newModelWith(t, true, rec)
	if v := m.View(); !strings.Contains(v, "cannot be changed here") {
		t.Errorf("a package-managed install should say so:\n%s", v)
	}
}

// After an uninstall there is nothing to start: the finish page does not offer it, and Enter does not run it.
func TestNoLaunchAfterUninstall(t *testing.T) {
	m := newModelWith(t, true, installedRecord("2.0.0"))
	if !m.tree.LaunchOffered() {
		t.Skip("the test script offers no launch")
	}
	m.a.Action = "uninstall"
	m.finished = true
	m.page = indexOf(m.pages, "finish")
	if m.launchOffered() {
		t.Error("the launch is offered after an uninstall")
	}
	if v := m.View(); strings.Contains(v, "Start Test App") {
		t.Errorf("the finish page after an uninstall offers to start the program:\n%s", v)
	}
	m.a.Action = "update"
	if !m.launchOffered() {
		t.Error("the launch is no longer offered after an update")
	}
}
