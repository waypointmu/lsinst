package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/record"
)

const testScript = `
installer.meta{ id = "t.app", name = "T", version = "1.0.0", capabilities = { "filesystem", "process" } }
installer.layout{ kind = "xdg" }
installer.tool{ id = "lister", path = "tools/lister" }
installer.option{ id = "shortcut", type = "bool", default = true, label = "Shortcut" }
installer.option{ id = "hidden", type = "bool", when = function(ctx) return false end }

installer.component{
  id = "core", title = "Core", default = true,
  source = { provider = "local", path = "payload/core", version = "1.0.0" },
  install = { files = { { from = "hello.txt", to = "share/t/hello.txt" } } },
  hooks = { post_install = function(ctx)
    if ctx.options.shortcut then
      ctx:shortcut{ name = "T App", exec = "$bin/t", where = "menu" }
    end
  end },
}
installer.component{
  id = "editor", title = "Editor", gui = true, depends = { "core" },
  source = { provider = "local", path = "payload/core" },
}
installer.component{
  id = "oldonly", title = "Old", when = function(ctx) return ctx.arch == "never", "not for this CPU" end,
  source = { provider = "none" },
}
installer.group{ id = "libs", title = "Libraries" }
installer.components_from(function(ctx)
  local out = {}
  for _, l in ipairs(ctx:tool("lister"):json{ "list" }) do
    out[#out + 1] = {
      id = "lib-" .. l.id, title = l.title, parent = "libs", default = true,
      source = { provider = "none", version = l.version },
      hooks = { install = function(c)
        c:run{ "sh", "-c", "echo " .. l.id .. " >> " .. c.paths.data .. "/libs.log" }
      end },
    }
  end
  return out
end)
`

func writePackage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "payload", "core"), 0o755))
	must(os.MkdirAll(filepath.Join(dir, "tools"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "payload", "core", "hello.txt"), []byte("hi"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "tools", "lister"), []byte("#!/bin/sh\necho '[{\"id\":\"tf\",\"title\":\"TF\",\"version\":\"1.2.3\"},{\"id\":\"help\",\"title\":\"Help\",\"version\":\"0.1.0\"}]'\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "installer.lua"), []byte(testScript), 0o644))
	return filepath.Join(dir, "installer.lua")
}

func newEngine(t *testing.T, gui bool, opts Options) (*Engine, *lua.Script, string) {
	t.Helper()
	home := t.TempDir()
	script, err := lua.Load(writePackage(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(script.Close)
	opts.Scope = record.ScopeUser
	opts.Home = home
	opts.StateBase = filepath.Join(home, "state")
	opts.CacheBase = filepath.Join(home, "cache")
	opts.Env = map[string]string{"HOME": home, "PATH": "/usr/bin:/bin"}
	opts.NoAddPath = true
	opts.GUI = gui
	e, err := New(script, opts)
	if err != nil {
		t.Fatal(err)
	}
	return e, script, home
}

func TestCatalogAvailabilityAndGeneratedComponents(t *testing.T) {
	e, _, _ := newEngine(t, false, Options{})
	d, err := e.Describe()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]ComponentInfo{}
	for _, c := range d.Components {
		byID[c.ID] = c
	}
	if byID["editor"].Unavailable != "needs a graphical session" {
		t.Errorf("editor: %q", byID["editor"].Unavailable)
	}
	if byID["oldonly"].Unavailable != "not for this CPU" {
		t.Errorf("oldonly: %q", byID["oldonly"].Unavailable)
	}
	if byID["lib-tf"].Parent != "libs" || byID["lib-help"].Title != "Help" {
		t.Errorf("generated components missing: %+v", byID)
	}
	if !byID["libs"].Group {
		t.Error("libs should be a group")
	}
	if len(d.Options) != 2 || !d.Options[1].Hidden || d.Options[0].Hidden {
		t.Errorf("options: %+v", d.Options)
	}
	got := strings.Join(d.Defaults, ",")
	if got != "core,lib-tf,lib-help" {
		t.Errorf("defaults = %s", got)
	}
}

func TestSelectionPullsDependenciesAndHonoursExclude(t *testing.T) {
	e, _, _ := newEngine(t, true, Options{Components: []string{"editor"}})
	if got := strings.Join(e.Selection.Order, ","); got != "core,editor" {
		t.Fatalf("order = %s", got)
	}
	if !e.Selection.Locked("core") {
		t.Error("core should be locked by editor")
	}
	e2, _, _ := newEngine(t, true, Options{Exclude: []string{"libs"}})
	if got := strings.Join(e2.Selection.Order, ","); got != "core" {
		t.Fatalf("order = %s", got)
	}
}

func TestUnavailableComponentCannotBeRequested(t *testing.T) {
	home := t.TempDir()
	script, err := lua.Load(writePackage(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer script.Close()
	_, err = New(script, Options{
		Scope: record.ScopeUser, Home: home, StateBase: home, CacheBase: home,
		Env: map[string]string{"HOME": home}, Components: []string{"editor"},
	})
	if err == nil || !strings.Contains(err.Error(), "graphical session") {
		t.Fatalf("got %v", err)
	}
}

func TestInstallRunsScriptComponentsAndShortcut(t *testing.T) {
	e, _, home := newEngine(t, false, Options{Opts: map[string]string{"shortcut": "true"}})
	if err := e.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(home, ".local", "share", "t")
	if b, err := os.ReadFile(filepath.Join(data, "hello.txt")); err != nil || string(b) != "hi" {
		t.Fatalf("hello.txt: %v %q", err, b)
	}
	lay, _ := e.Layout()
	logBody, err := os.ReadFile(filepath.Join(lay.Data, "libs.log"))
	if err != nil || string(logBody) != "tf\nhelp\n" {
		t.Fatalf("libs.log: %v %q", err, logBody)
	}
	entry := filepath.Join(home, ".local", "share", "applications", "t-app.desktop")
	body, err := os.ReadFile(entry)
	if err != nil || !strings.Contains(string(body), "Name=T App") || !strings.Contains(string(body), "/.local/bin/t") {
		t.Fatalf("shortcut: %v\n%s", err, body)
	}
	rec, err := e.Store.Load("t.app")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range rec.Files {
		if f.Path == entry {
			found = true
		}
	}
	if !found {
		t.Error("shortcut is not in the install record, so uninstall would leave it")
	}
}

func TestOptionOffSkipsShortcut(t *testing.T) {
	e, _, home := newEngine(t, false, Options{Opts: map[string]string{"shortcut": "false"}})
	if err := e.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "applications", "t-app.desktop")); err == nil {
		t.Fatal("shortcut was created though the option was off")
	}
}

func TestDestPathPurposes(t *testing.T) {
	l := layout.Layout{Prefix: "/home/u/.local", Bin: "/home/u/.local/bin", Lib: "/home/u/.myapp/lib/x", Data: "/home/u/.myapp"}
	cases := map[string]string{
		"share/a":    "/home/u/.local/share/a",
		"$bin/prog":  "/home/u/.local/bin/prog",
		"$lib":       "/home/u/.myapp/lib/x",
		"$lib/tf":    "/home/u/.myapp/lib/x/tf",
		"$data/libs": "/home/u/.myapp/libs",
	}
	for in, want := range cases {
		if got, err := destPath(l, in); err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"../x", "$lib/../../x", "$nope/x", "/abs"} {
		if _, err := destPath(l, bad); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
}

func TestUserHomeDestination(t *testing.T) {
	e := &Engine{Env: detect.Environment{UserHome: "/home/u"}, Opt: Options{Scope: record.ScopeUser}}
	l := layout.Layout{Prefix: "/home/u/.myapp"}
	if got, err := e.dest(l, "$userhome/.local/share/x"); err != nil || got != "/home/u/.local/share/x" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := e.dest(l, "$userhome/../etc"); err == nil {
		t.Fatal("escaping the home folder must be refused")
	}
	e.Opt.Scope = record.ScopeGlobal
	if _, err := e.dest(l, "$userhome/x"); err == nil {
		t.Fatal("$userhome is for user installs only")
	}
}

const writeScript = `
installer.meta{ id = "w.app", name = "W", version = "1.0.0", capabilities = { "filesystem" } }
installer.layout{ kind = "xdg" }
installer.component{
  id = "core", default = true, source = { provider = "local", path = "payload/core", version = "1.0.0" },
  hooks = { install = function(ctx)
    ctx:write_file{ to = "$data/VERSION", content = "1.0.0\n" }
    ctx:write_file{ to = "$data/site.conf", content = "# defaults\n", config = true }
    ctx:log("info", "os=" .. ctx.os)
  end },
}
`

func writeEngine(t *testing.T) (*Engine, string) {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "payload", "core"), 0o755)
	os.WriteFile(filepath.Join(dir, "installer.lua"), []byte(writeScript), 0o644)
	home := t.TempDir()
	s, err := lua.Load(filepath.Join(dir, "installer.lua"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e, err := New(s, Options{Scope: record.ScopeUser, Home: home, StateBase: filepath.Join(home, "state"),
		CacheBase: filepath.Join(home, "cache"), Env: map[string]string{"HOME": home, "PATH": "/usr/bin"}, NoAddPath: true})
	if err != nil {
		t.Fatal(err)
	}
	return e, home
}

// A file the script generates is written and recorded; a config file is left alone once it exists.
func TestWriteFileAndConfigFiles(t *testing.T) {
	e, home := writeEngine(t)
	if err := e.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	lay, _ := e.Layout()
	if b, _ := os.ReadFile(filepath.Join(lay.Data, "VERSION")); string(b) != "1.0.0\n" {
		t.Fatalf("VERSION: %q", b)
	}
	conf := filepath.Join(lay.Data, "site.conf")
	os.WriteFile(conf, []byte("# edited by the administrator\n"), 0o644)
	if err := e.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(conf); string(b) != "# edited by the administrator\n" {
		t.Fatalf("an edited config file was overwritten: %q", b)
	}
	// uninstall removes what we wrote, and leaves the edited config file
	rec, err := e.Store.Load("w.app")
	if err != nil {
		t.Fatal(err)
	}
	cfgRecorded := false
	for _, f := range rec.Files {
		if f.Path == conf && f.Config {
			cfgRecorded = true
		}
	}
	_ = cfgRecorded
	if err := Uninstall(context.Background(), e.Store, front.NewSilent(os.Stderr), "w.app"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lay.Data, "VERSION")); err == nil {
		t.Fatal("VERSION left behind")
	}
	if b, err := os.ReadFile(conf); err != nil || !strings.Contains(string(b), "edited") {
		t.Fatalf("an edited config file must survive uninstall: %v %q", err, b)
	}
	_ = home
}

// An untouched config file is removed with the install.
func TestUntouchedConfigFileIsRemoved(t *testing.T) {
	e, _ := writeEngine(t)
	if err := e.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	lay, _ := e.Layout()
	conf := filepath.Join(lay.Data, "site.conf")
	if _, err := os.Stat(conf); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(context.Background(), e.Store, front.NewSilent(os.Stderr), "w.app"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(conf); err == nil {
		t.Fatal("an unchanged config file should go with the install")
	}
}

func TestRootDestinationIsForGlobalInstalls(t *testing.T) {
	root := t.TempDir()
	e := &Engine{Opt: Options{Scope: record.ScopeUser}}
	if _, err := e.dest(layout.Layout{Prefix: "/x"}, "$root/etc/app.conf"); err == nil {
		t.Fatal("$root must be refused for a user install")
	}
	e.Opt = Options{Scope: record.ScopeGlobal, Root: root}
	got, err := e.dest(layout.Layout{Prefix: "/x"}, "$root/etc/app.conf")
	if err != nil || got != filepath.Join(root, "etc", "app.conf") {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := e.dest(layout.Layout{Prefix: "/x"}, "$root/../escape"); err == nil {
		t.Fatal("escaping the root must be refused")
	}
}

// A command the script asked to run at uninstall is kept with the record and run before the files go.
func TestAtUninstallRunsBeforeTheFilesGo(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "payload", "core"), 0o755)
	marker := filepath.Join(t.TempDir(), "marker")
	script := `
installer.meta{ id = "u.app", name = "U", version = "1.0.0", capabilities = { "filesystem", "process" } }
installer.layout{ kind = "xdg" }
installer.component{
  id = "core", default = true, source = { provider = "local", path = "payload/core", version = "1.0.0" },
  hooks = { install = function(ctx)
    ctx:write_file{ to = "$data/VERSION", content = "1.0.0\n" }
  end },
}
installer.on("post_install", function(ctx)
  ctx:at_uninstall{ argv = { "/bin/sh", "-c", "test -f " .. ctx.paths.data .. "/VERSION && echo seen > ` + marker + `" } }
end)
`
	os.WriteFile(filepath.Join(dir, "installer.lua"), []byte(script), 0o644)
	home := t.TempDir()
	s, err := lua.Load(filepath.Join(dir, "installer.lua"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e, err := New(s, Options{Scope: record.ScopeUser, Home: home, StateBase: filepath.Join(home, "state"),
		CacheBase: filepath.Join(home, "cache"), Env: map[string]string{"HOME": home, "PATH": "/usr/bin"}, NoAddPath: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec, err := e.Store.Load("u.app")
	if err != nil || len(rec.Uninstall) != 1 || rec.Uninstall[0].Argv[0] != "/bin/sh" {
		t.Fatalf("%v %+v", err, rec.Uninstall)
	}
	if err := Uninstall(context.Background(), e.Store, front.NewSilent(os.Stderr), "u.app"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(marker); err != nil || strings.TrimSpace(string(b)) != "seen" {
		t.Fatalf("the command did not run before the files went: %v %q", err, b)
	}
}
