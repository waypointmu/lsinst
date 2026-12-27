package lua

import (
	"path/filepath"
	"runtime"
	"strings"

	glua "github.com/waypointmu/gopher-lua"

	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/model"
)

var knownHooks = map[string]bool{
	"probe": true, "resolve": true, "fetch": true, "verify": true,
	"pre_install": true, "install": true, "post_install": true,
	"pre_upgrade": true, "upgrade": true, "post_upgrade": true,
	"migrate": true, "repair": true,
	"pre_uninstall": true, "uninstall": true, "post_uninstall": true,
	"verify_install": true,
}

var knownCaps = map[string]bool{
	"network": true, "filesystem": true, "process": true,
	"privilege": true, "package-manager": true,
}

var knownPolicies = map[string]bool{
	"": true, "auto": true, "self": true, "package_manager": true,
	"manual": true, "none": true,
}

func (s *Script) register() {
	L := s.L
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring", "require", "module", "newproxy"} {
		L.SetGlobal(name, glua.LNil)
	}
	L.SetGlobal("print", L.NewFunction(func(L *glua.LState) int {
		parts := make([]string, 0, L.GetTop())
		for i := 1; i <= L.GetTop(); i++ {
			parts = append(parts, L.ToStringMeta(L.Get(i)).String())
		}
		if s.host != nil {
			s.host.Log("info", strings.Join(parts, "\t"))
		}
		return 0
	}))

	mod := L.CreateTable(0, 16)
	mod.RawSetString("meta", L.NewFunction(s.luaMeta))
	mod.RawSetString("layout", L.NewFunction(s.luaLayout))
	mod.RawSetString("assets", L.NewFunction(s.luaAssets))
	mod.RawSetString("component", L.NewFunction(s.luaComponent))
	mod.RawSetString("group", L.NewFunction(s.luaGroup))
	mod.RawSetString("option", L.NewFunction(s.luaOption))
	mod.RawSetString("ui", L.NewFunction(s.luaUI))
	mod.RawSetString("finish", L.NewFunction(s.luaFinish))
	mod.RawSetString("tool", L.NewFunction(s.luaTool))
	mod.RawSetString("components_from", L.NewFunction(s.luaComponentsFrom))
	mod.RawSetString("pages", L.NewFunction(s.luaPages))
	mod.RawSetString("on", L.NewFunction(s.luaOn))
	mod.RawSetString("on_component", L.NewFunction(s.luaOn))
	mod.RawSetString("pipeline", L.NewFunction(s.luaPipeline))
	L.SetGlobal("installer", mod)
}

func (s *Script) luaMeta(L *glua.LState) int {
	t := L.CheckTable(1)
	m := &s.Product.Meta
	m.ID = stringField(t, "id")
	m.Short = stringField(t, "short")
	m.Name = stringField(t, "name")
	m.Version = stringField(t, "version")
	m.License = stringField(t, "license")
	m.Homepage = stringField(t, "homepage")
	m.Summary = stringField(t, "summary")
	m.Capabilities = map[string]bool{}
	for _, cap := range stringArray(t.RawGetString("capabilities")) {
		if !knownCaps[cap] {
			L.RaiseError("installer.meta: unknown capability %q", cap)
			return 0
		}
		m.Capabilities[cap] = true
	}
	m.Platforms = stringArray(t.RawGetString("platforms"))
	m.Source = stringField(t, "source")
	m.Channel = stringField(t, "channel")
	if m.Source != "" && m.Source != "auto" && m.Source != "bundled" && m.Source != "fetch" && m.Source != "ask" {
		L.RaiseError("installer.meta: source must be auto, bundled, fetch, or ask")
		return 0
	}
	return 0
}

func (s *Script) luaLayout(L *glua.LState) int {
	t := L.CheckTable(1)
	// a declaration with os = "windows" (or "linux", ...) applies on that system only
	if only := stringField(t, "os"); only != "" && only != runtime.GOOS {
		return 0
	}
	l := &s.Product.Layout
	l.GlobalPrefix = stringField(t, "global_prefix")
	l.Kind = layout.Kind(stringField(t, "kind"))
	l.Home = stringField(t, "home")
	l.Prefix = stringField(t, "prefix")
	l.Bin = stringField(t, "bin")
	l.Lib = stringField(t, "lib")
	l.Data = stringField(t, "data")
	l.Config = stringField(t, "config")
	l.State = stringField(t, "state")
	l.Cache = stringField(t, "cache")
	l.Opt = stringField(t, "opt")
	return 0
}

func (s *Script) luaAssets(L *glua.LState) int {
	t := L.CheckTable(1)
	for i := 1; i <= t.Len(); i++ {
		item, ok := t.RawGetInt(i).(*glua.LTable)
		if !ok {
			L.RaiseError("installer.assets: entry %d must be a table", i)
			return 0
		}
		asset := model.Asset{Key: stringField(item, "key"), Path: stringField(item, "path"), Mode: stringField(item, "mode")}
		if asset.Key == "" {
			asset.Key = asset.Path
		}
		if asset.Path == "" {
			L.RaiseError("installer.assets: entry %d has no path", i)
			return 0
		}
		s.Product.Assets = append(s.Product.Assets, asset)
	}
	return 0
}

func (s *Script) luaComponent(L *glua.LState) int {
	t := L.CheckTable(1)
	if c, ok := s.parseComponent(L, t, false); ok {
		s.Product.Components = append(s.Product.Components, c)
	}
	return 0
}

func (s *Script) luaGroup(L *glua.LState) int {
	t := L.CheckTable(1)
	if c, ok := s.parseComponent(L, t, true); ok {
		s.Product.Components = append(s.Product.Components, c)
	}
	return 0
}

// parseComponent reads one component or group table. It raises a Lua error and
// reports false when the table is invalid.
func (s *Script) parseComponent(L *glua.LState, t *glua.LTable, group bool) (model.Component, bool) {
	c := model.Component{
		ID:          stringField(t, "id"),
		Title:       stringField(t, "title"),
		Description: stringField(t, "description"),
		Parent:      stringField(t, "parent"),
		Group:       group,
		Default:     boolField(t, "default"),
		Required:    boolField(t, "required"),
		RequiresGUI: boolField(t, "gui") || boolField(t, "requires_gui"),
		Depends:     stringArray(t.RawGetString("depends")),
		DependsAny:  stringArray(t.RawGetString("depends_any")),
		Conflicts:   stringArray(t.RawGetString("conflicts")),
		Scopes:      stringArray(t.RawGetString("scopes")),
	}
	if n, ok := t.RawGetString("size").(glua.LNumber); ok {
		c.Size = int64(n)
	}
	if c.Title == "" {
		c.Title = c.ID
	}
	if src := tableField(t, "source"); src != nil {
		c.Source = s.parseSource(L, src)
	}
	if src := tableField(t, "bundled"); src != nil {
		b := s.parseSource(L, src)
		if b.Provider == "" {
			b.Provider = "local"
		}
		c.Bundled = &b
	}
	if payload := tableField(t, "payload"); payload != nil {
		c.Payload.Kind = stringField(payload, "kind")
	}
	if install := tableField(t, "install"); install != nil {
		c.Install = s.parseInstall(L, install)
	}
	if requires := tableField(t, "requires"); requires != nil {
		c.Requires = parseRequires(L, requires)
	}
	if update := tableField(t, "update"); update != nil {
		c.Update.Policy = stringField(update, "policy")
	}
	if !knownPolicies[c.Update.Policy] {
		L.RaiseError("installer.component: unknown update policy %q", c.Update.Policy)
		return c, false
	}
	if fn, ok := t.RawGetString("when").(*glua.LFunction); ok && c.ID != "" {
		s.When[c.ID] = fn
	}
	if hooks := tableField(t, "hooks"); hooks != nil && c.ID != "" {
		hooks.ForEach(func(k, v glua.LValue) {
			name, kok := k.(glua.LString)
			fn, fok := v.(*glua.LFunction)
			if !kok || !fok || !knownHooks[string(name)] {
				L.RaiseError("installer.component %s: hooks must map a hook name to a function", c.ID)
				return
			}
			if s.ComponentHooks[c.ID] == nil {
				s.ComponentHooks[c.ID] = map[string]*glua.LFunction{}
			}
			s.ComponentHooks[c.ID][string(name)] = fn
		})
	}
	return c, true
}

func (s *Script) luaPages(L *glua.LState) int {
	t := L.CheckTable(1)
	s.Product.Pages = stringArray(t)
	return 0
}

func (s *Script) luaOn(L *glua.LState) int {
	if L.GetTop() >= 3 {
		component := L.CheckString(1)
		name := L.CheckString(2)
		if !knownHooks[name] {
			L.RaiseError("installer.on: unknown hook %q", name)
			return 0
		}
		fn, ok := L.Get(3).(*glua.LFunction)
		if !ok {
			L.RaiseError("installer.on: %s requires a function", name)
			return 0
		}
		if s.ComponentHooks[component] == nil {
			s.ComponentHooks[component] = map[string]*glua.LFunction{}
		}
		s.ComponentHooks[component][name] = fn
		return 0
	}
	name := L.CheckString(1)
	if !knownHooks[name] {
		L.RaiseError("installer.on: unknown hook %q", name)
		return 0
	}
	fn, ok := L.Get(2).(*glua.LFunction)
	if !ok {
		L.RaiseError("installer.on: %s requires a function", name)
		return 0
	}
	s.Hooks[name] = fn
	return 0
}

func (s *Script) luaPipeline(L *glua.LState) int {
	t := L.CheckTable(1)
	steps := tableField(t, "steps")
	if steps == nil {
		return 0
	}
	for i := 1; i <= steps.Len(); i++ {
		item, ok := steps.RawGetInt(i).(*glua.LTable)
		if !ok {
			L.RaiseError("installer.pipeline: step %d must be a table", i)
			return 0
		}
		step := model.PipelineStep{
			Argv:    stringArray(item.RawGetString("run")),
			Workdir: stringField(item, "workdir"),
		}
		if env := tableField(item, "env"); env != nil {
			step.Env = stringMap(L, env)
		}
		if len(step.Argv) == 0 {
			L.RaiseError("installer.pipeline: step %d requires run", i)
			return 0
		}
		s.Product.Pipeline.Steps = append(s.Product.Pipeline.Steps, step)
	}
	s.Product.Pipeline.Outputs = stringArray(t.RawGetString("outputs"))
	return 0
}

func (s *Script) parseSource(L *glua.LState, t *glua.LTable) model.Source {
	src := model.Source{
		Provider:  stringField(t, "provider"),
		Repo:      stringField(t, "repo"),
		Path:      stringField(t, "path"),
		URL:       stringField(t, "url"),
		Asset:     stringField(t, "asset"),
		Checksums: stringField(t, "checksums"),
		Version:   stringField(t, "version"),
	}
	if src.Provider == "" && src.Path != "" {
		src.Provider = "local"
	}
	if v := t.RawGetString("asset"); v.Type() == glua.LTFunction {
		L.RaiseError("installer.component: asset functions are not supported yet")
	}
	if channels := tableField(t, "channels"); channels != nil {
		src.Channels = stringMap(L, channels)
	}
	if (src.Provider == "path" || src.Provider == "local") && src.Path != "" && !filepath.IsAbs(src.Path) {
		src.Path = filepath.Join(s.dir, src.Path)
	}
	return src
}

func (s *Script) parseInstall(L *glua.LState, t *glua.LTable) model.Install {
	var in model.Install
	if b := tableField(t, "binary"); b != nil {
		in.Binary = &model.BinaryAction{From: stringField(b, "from"), To: stringField(b, "to")}
	}
	if files := tableField(t, "files"); files != nil {
		for i := 1; i <= files.Len(); i++ {
			item, ok := files.RawGetInt(i).(*glua.LTable)
			if !ok {
				L.RaiseError("installer.component: files entry %d must be a table", i)
				return in
			}
			in.Files = append(in.Files, model.FileAction{
				From: stringField(item, "from"),
				To:   stringField(item, "to"),
				Mode: stringField(item, "mode"),
			})
		}
	}
	in.Man = stringArray(t.RawGetString("man"))
	if c := tableField(t, "completion"); c != nil {
		in.Completion = stringMap(L, c)
	}
	if d := tableField(t, "desktop"); d != nil {
		in.Desktop = &model.DesktopAction{File: stringField(d, "file"), Icon: stringField(d, "icon")}
	}
	if icon := tableField(t, "icon"); icon != nil {
		in.Icon = &model.IconAction{Sizes: stringArray(icon.RawGetString("sizes"))}
	}
	if path := t.RawGetString("path"); path != glua.LNil {
		in.Path = parsePathAction(L, path)
	}
	if svc := tableField(t, "service"); svc != nil {
		in.Service = &model.ServiceAction{User: stringField(svc, "user"), System: stringField(svc, "system")}
	}
	if env := tableField(t, "env"); env != nil {
		in.Env = stringMap(L, env)
	}
	return in
}

func parsePathAction(L *glua.LState, v glua.LValue) *model.PathAction {
	switch x := v.(type) {
	case glua.LString:
		return &model.PathAction{Dirs: []string{string(x)}}
	case *glua.LTable:
		p := &model.PathAction{Target: stringField(x, "target")}
		if dirs := tableField(x, "dirs"); dirs != nil {
			p.Dirs = stringArray(dirs)
		} else {
			p.Dirs = stringArray(x)
		}
		return p
	}
	L.RaiseError("installer.component: path must be a string or table")
	return nil
}

func parseRequires(L *glua.LState, t *glua.LTable) model.Requires {
	var r model.Requires
	r.Commands = stringArray(t.RawGetString("commands"))
	r.Libs = stringArray(t.RawGetString("libs"))
	if pkgs := tableField(t, "packages"); pkgs != nil {
		r.Packages = map[string][]string{}
		pkgs.ForEach(func(k, v glua.LValue) {
			key, ok := k.(glua.LString)
			if !ok {
				L.RaiseError("installer.component: requires.packages keys must be strings")
				return
			}
			r.Packages[string(key)] = stringArray(v)
		})
	}
	return r
}

func stringField(t *glua.LTable, key string) string {
	if v, ok := t.RawGetString(key).(glua.LString); ok {
		return string(v)
	}
	return ""
}

func boolField(t *glua.LTable, key string) bool {
	if v, ok := t.RawGetString(key).(glua.LBool); ok {
		return bool(v)
	}
	return false
}

func tableField(t *glua.LTable, key string) *glua.LTable {
	if v, ok := t.RawGetString(key).(*glua.LTable); ok {
		return v
	}
	return nil
}

func stringArray(v glua.LValue) []string {
	switch x := v.(type) {
	case glua.LString:
		return []string{string(x)}
	case *glua.LTable:
		out := make([]string, 0, x.Len())
		for i := 1; i <= x.Len(); i++ {
			if s, ok := x.RawGetInt(i).(glua.LString); ok {
				out = append(out, string(s))
			}
		}
		return out
	}
	return nil
}

func stringMap(L *glua.LState, t *glua.LTable) map[string]string {
	out := map[string]string{}
	t.ForEach(func(k, v glua.LValue) {
		key, kok := k.(glua.LString)
		val, vok := v.(glua.LString)
		if !kok || !vok {
			L.RaiseError("expected a table of strings")
			return
		}
		out[string(key)] = string(val)
	})
	return out
}
