package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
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

func newTestModel(t *testing.T, gui bool) *model {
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
