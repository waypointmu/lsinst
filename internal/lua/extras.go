package lua

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	glua "github.com/waypointmu/gopher-lua"

	"github.com/waypointmu/lsinst/internal/model"
)

type ShortcutSpec struct {
	Name       string
	Comment    string
	Exec       string
	Icon       string
	Categories string
	// Where is "desktop" or "menu".
	Where string
}

func (s *Script) luaOption(L *glua.LState) int {
	t := L.CheckTable(1)
	o := model.Option{
		ID:          stringField(t, "id"),
		Label:       stringField(t, "label"),
		Description: stringField(t, "description"),
		Type:        stringField(t, "type"),
	}
	if o.ID == "" {
		L.RaiseError("installer.option: id is required")
		return 0
	}
	if o.Type == "" {
		o.Type = "bool"
	}
	if o.Type != "bool" && o.Type != "choice" && o.Type != "string" {
		L.RaiseError("installer.option %s: type must be bool, choice, or string", o.ID)
		return 0
	}
	switch v := t.RawGetString("default").(type) {
	case glua.LBool:
		o.Default = fmt.Sprint(bool(v))
	case glua.LString:
		o.Default = string(v)
	case glua.LNumber:
		o.Default = fmt.Sprint(float64(v))
	}
	if o.Type == "bool" && o.Default == "" {
		o.Default = "false"
	}
	if choices := tableField(t, "choices"); choices != nil {
		for i := 1; i <= choices.Len(); i++ {
			switch c := choices.RawGetInt(i).(type) {
			case glua.LString:
				o.Choices = append(o.Choices, model.Choice{Value: string(c), Label: string(c)})
			case *glua.LTable:
				ch := model.Choice{Value: stringField(c, "value"), Label: stringField(c, "label")}
				if ch.Label == "" {
					ch.Label = ch.Value
				}
				o.Choices = append(o.Choices, ch)
			}
		}
	}
	if o.Type == "choice" && len(o.Choices) == 0 {
		L.RaiseError("installer.option %s: choices are required", o.ID)
		return 0
	}
	if o.Label == "" {
		o.Label = o.ID
	}
	if fn, ok := t.RawGetString("when").(*glua.LFunction); ok {
		s.When["option:"+o.ID] = fn
	}
	s.Product.Options = append(s.Product.Options, o)
	return 0
}

func (s *Script) luaUI(L *glua.LState) int {
	t := L.CheckTable(1)
	u := &s.Product.UI
	u.Title = stringField(t, "title")
	u.Subtitle = stringField(t, "subtitle")
	u.Icon = s.packagePath(stringField(t, "icon"))
	u.Logo = s.packagePath(stringField(t, "logo"))
	u.Accent = stringField(t, "accent")
	u.Background = stringField(t, "background")
	u.Welcome = stringField(t, "welcome")
	u.Finished = stringField(t, "finished")
	u.License = s.packagePath(stringField(t, "license"))
	return 0
}

func (s *Script) luaFinish(L *glua.LState) int {
	t := L.CheckTable(1)
	if l := tableField(t, "launch"); l != nil {
		s.Product.Launch = &model.Launch{
			Label:     stringField(l, "label"),
			Argv:      stringArray(l.RawGetString("argv")),
			Component: stringField(l, "component"),
			Default:   boolField(l, "default"),
		}
		if len(s.Product.Launch.Argv) == 0 {
			L.RaiseError("installer.finish: launch requires argv")
		}
	}
	return 0
}

func (s *Script) luaTool(L *glua.LState) int {
	t := L.CheckTable(1)
	tool := model.Tool{ID: stringField(t, "id"), Path: stringField(t, "path")}
	if tool.ID == "" || tool.Path == "" {
		L.RaiseError("installer.tool: id and path are required")
		return 0
	}
	s.Product.Tools = append(s.Product.Tools, tool)
	return 0
}

func (s *Script) luaComponentsFrom(L *glua.LState) int {
	fn := L.CheckFunction(1)
	s.Dynamic = append(s.Dynamic, fn)
	return 0
}

// packagePath resolves a path inside the package directory; empty stays empty.
func (s *Script) packagePath(rel string) string {
	if rel == "" {
		return ""
	}
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(s.dir, rel)
}

func (s *Script) withinPackage(rel string) (string, error) {
	path := filepath.Clean(s.packagePath(rel))
	r, err := filepath.Rel(s.dir, path)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("installer: path escapes the package: %s", rel)
	}
	return path, nil
}

func (s *Script) toolPath(id string) (string, error) {
	for _, t := range s.Product.Tools {
		if t.ID != id {
			continue
		}
		rel := strings.NewReplacer("{arch}", goArch(), "{os}", "linux").Replace(t.Path)
		path, err := s.withinPackage(rel)
		if err != nil {
			return "", err
		}
		fi, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("installer: tool %q: %w", id, err)
		}
		if fi.Mode()&0o111 == 0 {
			if err := os.Chmod(path, fi.Mode()|0o755); err != nil {
				return "", err
			}
		}
		return path, nil
	}
	return "", fmt.Errorf("installer: unknown tool %q", id)
}

// Expand runs the components_from generators and adds what they return. It is
// called once, with a context that may run tools, before components are listed.
func (s *Script) Expand(ctx context.Context, c Context) error {
	for _, fn := range s.Dynamic {
		var out glua.LValue
		err := s.withContext(ctx, 5*time.Minute, func() error {
			if err := s.L.CallByParam(glua.P{Fn: fn, NRet: 1, Protect: true}, s.contextTable(c)); err != nil {
				return err
			}
			out = s.L.Get(-1)
			s.L.Pop(1)
			return nil
		})
		if err != nil {
			return fmt.Errorf("lua: components_from: %w", err)
		}
		list, ok := out.(*glua.LTable)
		if !ok {
			if out == glua.LNil {
				continue
			}
			return fmt.Errorf("lua: components_from must return a list of components")
		}
		for i := 1; i <= list.Len(); i++ {
			item, ok := list.RawGetInt(i).(*glua.LTable)
			if !ok {
				return fmt.Errorf("lua: components_from entry %d must be a table", i)
			}
			var comp model.Component
			var parsed bool
			if perr := safely(func() { comp, parsed = s.parseComponent(s.L, item, boolField(item, "group")) }); perr != nil {
				return perr
			}
			if !parsed {
				continue
			}
			for _, existing := range s.Product.Components {
				if existing.ID == comp.ID {
					return fmt.Errorf("lua: components_from: duplicate component id %q", comp.ID)
				}
			}
			if err := validateComponent(&comp); err != nil {
				return err
			}
			s.Product.Components = append(s.Product.Components, comp)
		}
	}
	s.Dynamic = nil
	return nil
}

// EvalWhen evaluates a component's (or "option:ID") when function. ok is false
// when the item should be unavailable, with an optional reason.
func (s *Script) EvalWhen(ctx context.Context, key string, c Context) (ok bool, reason string, err error) {
	fn := s.When[key]
	if fn == nil {
		return true, "", nil
	}
	var rets []glua.LValue
	err = s.withContext(ctx, 30*time.Second, func() error {
		if err := s.L.CallByParam(glua.P{Fn: fn, NRet: 2, Protect: true}, s.contextTable(c)); err != nil {
			return err
		}
		rets = []glua.LValue{s.L.Get(-2), s.L.Get(-1)}
		s.L.Pop(2)
		return nil
	})
	if err != nil {
		return false, "", fmt.Errorf("lua: when for %s: %w", key, err)
	}
	if rets[0] == glua.LFalse || rets[0] == glua.LNil {
		if r, ok := rets[1].(glua.LString); ok {
			reason = string(r)
		}
		return false, reason, nil
	}
	return true, "", nil
}

func (s *Script) withContext(ctx context.Context, d time.Duration, fn func() error) error {
	callCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	prev := s.currentCtx
	s.currentCtx = callCtx
	defer func() { s.currentCtx = prev }()
	s.L.SetContext(callCtx)
	defer s.L.SetContext(context.Background())
	return fn()
}

func goArch() string { return runtime.GOARCH }

// safely turns a Lua error raised outside a protected call into an error.
func safely(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = e
				return
			}
			err = fmt.Errorf("%v", r)
		}
	}()
	fn()
	return nil
}

func (s *Script) luaPath(L *glua.LState) int {
	path, err := s.withinPackage(L.CheckString(2))
	if err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LString(path))
	return 1
}

func (s *Script) luaToolObject(L *glua.LState) int {
	if err := s.requireCap("process"); err != nil {
		return luaError(L, err)
	}
	id := L.CheckString(2)
	path, err := s.toolPath(id)
	if err != nil {
		return luaError(L, err)
	}
	obj := L.CreateTable(0, 3)
	obj.RawSetString("path", glua.LString(path))
	obj.RawSetString("run", L.NewFunction(func(L *glua.LState) int { return s.runSpec(L, path, false) }))
	obj.RawSetString("json", L.NewFunction(func(L *glua.LState) int { return s.runSpec(L, path, true) }))
	L.Push(obj)
	return 1
}

func (s *Script) luaRunJSON(L *glua.LState) int {
	return s.runSpec(L, "", true)
}

// runSpec runs a command whose spec is table argument 2 (a method call). With a
// tool path the spec's list is the tool's arguments. asJSON parses stdout.
func (s *Script) runSpec(L *glua.LState, tool string, asJSON bool) int {
	if err := s.requireCap("process"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	spec := L.CheckTable(2)
	argv := stringArray(spec.RawGetString("argv"))
	if len(argv) == 0 {
		argv = stringArray(spec)
	}
	if tool != "" {
		argv = append([]string{tool}, argv...)
	}
	if len(argv) == 0 {
		return luaError(L, errArgvRequired)
	}
	timeout, err := parseTimeout(L, spec.RawGetString("timeout"))
	if err != nil {
		return luaError(L, err)
	}
	cmd := CommandSpec{
		Argv:         argv,
		Workdir:      stringField(spec, "workdir"),
		Stdin:        stringField(spec, "stdin"),
		Timeout:      timeout,
		AllowFailure: boolField(spec, "allow_failure"),
	}
	if env := tableField(spec, "env"); env != nil {
		cmd.Env = stringMap(L, env)
	}
	if fn, ok := spec.RawGetString("on_line").(*glua.LFunction); ok {
		cmd.OnLine = func(line string) {
			_ = L.CallByParam(glua.P{Fn: fn, NRet: 0, Protect: true}, glua.LString(line))
		}
	}
	res, err := s.host.Run(s.commandContext(), cmd)
	if err != nil {
		return luaError(L, err)
	}
	if !asJSON {
		out := L.CreateTable(0, 3)
		out.RawSetString("exit", glua.LNumber(res.ExitCode))
		out.RawSetString("stdout", glua.LString(res.Stdout))
		out.RawSetString("stderr", glua.LString(res.Stderr))
		L.Push(out)
		return 1
	}
	var v any
	if err := json.Unmarshal([]byte(res.Stdout), &v); err != nil {
		return luaError(L, fmt.Errorf("installer: %s did not print JSON: %w", filepath.Base(argv[0]), err))
	}
	L.Push(jsonToLua(L, v))
	return 1
}

func (s *Script) luaShortcut(L *glua.LState) int {
	if err := s.requireCap("filesystem"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	t := L.CheckTable(2)
	spec := ShortcutSpec{
		Name:       stringField(t, "name"),
		Comment:    stringField(t, "comment"),
		Exec:       stringField(t, "exec"),
		Icon:       stringField(t, "icon"),
		Categories: stringField(t, "categories"),
		Where:      stringField(t, "where"),
	}
	if spec.Name == "" || spec.Exec == "" {
		return luaError(L, fmt.Errorf("installer: shortcut requires name and exec"))
	}
	if spec.Where == "" {
		spec.Where = "menu"
	}
	path, err := s.host.Shortcut(spec)
	if err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LString(path))
	return 1
}

func jsonToLua(L *glua.LState, v any) glua.LValue {
	switch x := v.(type) {
	case nil:
		return glua.LNil
	case bool:
		return glua.LBool(x)
	case float64:
		return glua.LNumber(x)
	case string:
		return glua.LString(x)
	case []any:
		t := L.CreateTable(len(x), 0)
		for _, item := range x {
			t.Append(jsonToLua(L, item))
		}
		return t
	case map[string]any:
		t := L.CreateTable(0, len(x))
		for k, item := range x {
			t.RawSetString(k, jsonToLua(L, item))
		}
		return t
	}
	return glua.LNil
}

func (s *Script) luaInstallFile(L *glua.LState) int {
	if err := s.requireCap("filesystem"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	t := L.CheckTable(2)
	from, to := stringField(t, "from"), stringField(t, "to")
	if !filepath.IsAbs(from) || to == "" {
		return luaError(L, fmt.Errorf("installer: install_file needs an absolute from and a to (see the destinations in SCRIPTING)"))
	}
	spec := FileSpec{From: from, To: to, Mode: stringField(t, "mode"), Config: boolField(t, "config")}
	if err := s.host.InstallFile(spec); err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LTrue)
	return 1
}

// luaWriteFile is ctx:write_file{ to, content, mode, config }: a file whose content the script makes.
func (s *Script) luaWriteFile(L *glua.LState) int {
	if err := s.requireCap("filesystem"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	t := L.CheckTable(2)
	to := stringField(t, "to")
	content, ok := t.RawGetString("content").(glua.LString)
	if to == "" || !ok {
		return luaError(L, fmt.Errorf("installer: write_file needs to and content"))
	}
	spec := FileSpec{Content: []byte(content), To: to, Mode: stringField(t, "mode"), Config: boolField(t, "config")}
	if err := s.host.InstallFile(spec); err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LTrue)
	return 1
}

// luaAtUninstall is ctx:at_uninstall{ argv = {...}, timeout = "60s" }: a command the uninstall runs, before
// the installed files are removed. For what the install put where the record has no file entry for (a folder
// another program filled, say). The command is stored with the install record.
func (s *Script) luaAtUninstall(L *glua.LState) int {
	if err := s.requireCap("process"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	t := L.CheckTable(2)
	argv := stringArray(t.RawGetString("argv"))
	if len(argv) == 0 {
		return luaError(L, errArgvRequired)
	}
	timeout, err := parseTimeout(L, t.RawGetString("timeout"))
	if err != nil {
		return luaError(L, err)
	}
	if err := s.host.AtUninstall(argv, timeout); err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LTrue)
	return 1
}
