package lua

import (
	"context"
	"time"

	glua "github.com/waypointmu/gopher-lua"

	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/record"
)

func (s *Script) contextTable(c Context) *glua.LTable {
	L := s.L
	t := L.CreateTable(0, 24)
	t.RawSetString("mode", glua.LString(c.Mode))
	t.RawSetString("scope", glua.LString(string(c.Scope)))
	t.RawSetString("method", glua.LString(string(c.Method)))
	if c.ManagedBy != nil {
		t.RawSetString("managed_by", glua.LString(*c.ManagedBy))
	} else {
		t.RawSetString("managed_by", glua.LNil)
	}
	t.RawSetString("prefix", glua.LString(c.Prefix))
	t.RawSetString("layout", glua.LString(string(c.Layout.Kind)))
	t.RawSetString("version", glua.LString(c.Version))
	t.RawSetString("channel", glua.LString(c.Channel))
	t.RawSetString("shell", glua.LString(c.Shell))
	t.RawSetString("path_profile", glua.LString(c.PathProfile))
	t.RawSetString("dry_run", glua.LBool(c.DryRun))
	t.RawSetString("component", glua.LString(c.Component))
	paths := L.CreateTable(0, len(c.Paths))
	for k, v := range c.Paths {
		paths.RawSetString(k, glua.LString(v))
	}
	t.RawSetString("paths", paths)

	t.RawSetString("log", L.NewFunction(s.luaLog))
	t.RawSetString("asset", L.NewFunction(s.luaAsset))
	t.RawSetString("run", L.NewFunction(s.luaRun))
	t.RawSetString("download", L.NewFunction(s.luaDownload))
	t.RawSetString("unpack", L.NewFunction(s.luaUnpack))
	t.RawSetString("install_files", L.NewFunction(s.luaInstallFiles))
	t.RawSetString("record", L.NewFunction(s.luaRecord))
	return t
}

func (s *Script) luaLog(L *glua.LState) int {
	level := L.CheckString(2)
	msg := L.CheckString(3)
	if s.host != nil {
		s.host.Log(level, msg)
	}
	return 0
}

func (s *Script) luaAsset(L *glua.LState) int {
	name := L.CheckString(2)
	path, err := s.assetPath(name)
	if err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LString(path))
	return 1
}

func (s *Script) luaRun(L *glua.LState) int {
	if err := s.requireCap("process"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	spec := L.CheckTable(2)
	argv := stringArray(spec.RawGetString("argv"))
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
	ctx := s.commandContext()
	res, err := s.host.Run(ctx, cmd)
	if err != nil {
		return luaError(L, err)
	}
	out := L.CreateTable(0, 3)
	out.RawSetString("exit", glua.LNumber(res.ExitCode))
	out.RawSetString("stdout", glua.LString(res.Stdout))
	out.RawSetString("stderr", glua.LString(res.Stderr))
	L.Push(out)
	return 1
}

func (s *Script) luaDownload(L *glua.LState) int {
	if err := s.requireCap("network"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	spec := L.CheckTable(2)
	url := stringField(spec, "url")
	if url == "" {
		return luaError(L, errURLRequired)
	}
	path, err := s.host.Download(s.commandContext(), DownloadSpec{
		URL:    url,
		Dest:   stringField(spec, "dest"),
		SHA256: stringField(spec, "sha256"),
	})
	if err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LString(path))
	return 1
}

func (s *Script) luaUnpack(L *glua.LState) int {
	if err := s.requireCap("filesystem"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	spec := L.CheckTable(2)
	archivePath := stringField(spec, "archive")
	dest := stringField(spec, "dest")
	if archivePath == "" || dest == "" {
		return luaError(L, errArchiveDestRequired)
	}
	if err := s.host.Unpack(s.commandContext(), archivePath, dest); err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LTrue)
	return 1
}

func (s *Script) luaInstallFiles(L *glua.LState) int {
	if err := s.requireCap("filesystem"); err != nil {
		return luaError(L, err)
	}
	if s.host == nil {
		return luaError(L, errNoHost)
	}
	t := L.CheckTable(2)
	var actions []model.FileAction
	for i := 1; i <= t.Len(); i++ {
		item, ok := t.RawGetInt(i).(*glua.LTable)
		if !ok {
			return luaError(L, errFileActionTable)
		}
		actions = append(actions, model.FileAction{
			From: stringField(item, "from"),
			To:   stringField(item, "to"),
			Mode: stringField(item, "mode"),
		})
	}
	if err := s.host.InstallFiles(s.commandContext(), actions); err != nil {
		return luaError(L, err)
	}
	L.Push(glua.LTrue)
	return 1
}

func (s *Script) luaRecord(L *glua.LState) int {
	if s.host == nil {
		L.Push(glua.LNil)
		return 1
	}
	r, err := s.host.Record()
	if err != nil || r == nil {
		L.Push(glua.LNil)
		return 1
	}
	L.Push(recordTable(L, *r))
	return 1
}

func (s *Script) commandContext() context.Context {
	if s.currentCtx != nil {
		return s.currentCtx
	}
	return context.Background()
}

func parseTimeout(L *glua.LState, v glua.LValue) (time.Duration, error) {
	if v == glua.LNil {
		return 60 * time.Second, nil
	}
	switch x := v.(type) {
	case glua.LString:
		d, err := time.ParseDuration(string(x))
		if err != nil {
			return 0, err
		}
		return d, nil
	case glua.LNumber:
		return time.Duration(float64(x) * float64(time.Second)), nil
	}
	L.RaiseError("timeout must be a duration string or seconds")
	return 0, nil
}

func recordTable(L *glua.LState, r record.Record) *glua.LTable {
	t := L.CreateTable(0, 16)
	t.RawSetString("format", glua.LString(string(r.Format)))
	t.RawSetString("app", glua.LString(r.App))
	t.RawSetString("name", glua.LString(r.Name))
	t.RawSetString("version", glua.LString(r.Version))
	t.RawSetString("scope", glua.LString(string(r.Scope)))
	t.RawSetString("method", glua.LString(string(r.Method)))
	t.RawSetString("layout", glua.LString(string(r.Layout)))
	t.RawSetString("prefix", glua.LString(r.Prefix))
	t.RawSetString("update_policy", glua.LString(string(r.UpdatePolicy)))
	if r.ManagedBy != nil {
		t.RawSetString("managed_by", glua.LString(*r.ManagedBy))
	} else {
		t.RawSetString("managed_by", glua.LNil)
	}
	paths := L.CreateTable(0, len(r.Paths))
	for k, v := range r.Paths {
		paths.RawSetString(k, glua.LString(v))
	}
	t.RawSetString("paths", paths)
	return t
}

func luaError(L *glua.LState, err error) int {
	L.RaiseError("%s", err.Error())
	return 0
}

type luaErrorString string

func (e luaErrorString) Error() string { return string(e) }

const (
	errNoHost              = luaErrorString("installer: host is not available")
	errArgvRequired        = luaErrorString("installer: run requires argv")
	errURLRequired         = luaErrorString("installer: download requires url")
	errArchiveDestRequired = luaErrorString("installer: unpack requires archive and dest")
	errFileActionTable     = luaErrorString("installer: install_files entries must be tables")
)
