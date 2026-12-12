package lua

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	glua "github.com/waypointmu/gopher-lua"

	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/record"
)

type CommandSpec struct {
	Argv         []string
	Workdir      string
	Env          map[string]string
	Stdin        string
	Timeout      time.Duration
	AllowFailure bool
	// OnLine, when set, receives each line of stdout as it is printed.
	OnLine func(line string)
}

type CommandResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

type DownloadSpec struct {
	URL    string
	Dest   string
	SHA256 string
}

type Host interface {
	Log(level, msg string)
	Run(ctx context.Context, spec CommandSpec) (CommandResult, error)
	Download(ctx context.Context, spec DownloadSpec) (string, error)
	Unpack(ctx context.Context, archivePath, dest string) error
	Record() (*record.Record, error)
	InstallFiles(ctx context.Context, actions []model.FileAction) error
	Shortcut(spec ShortcutSpec) (string, error)
	// InstallFile puts one file in place and records it: copied from an absolute source path, or
	// written from content.
	InstallFile(spec FileSpec) error
	// AtUninstall records a command to run when the application is uninstalled, before its files go.
	AtUninstall(argv []string, timeout time.Duration) error
}

// FileSpec is one file for Host.InstallFile. To is relative to the install prefix, or starts with
// $bin, $lib, $data, $config, $userhome/ or $root/ (see the engine's destinations).
type FileSpec struct {
	From    string // an absolute source path, or "" to write Content
	Content []byte
	To      string
	Mode    string
	Config  bool
}

type Context struct {
	Mode        string
	Scope       record.Scope
	Method      record.Method
	ManagedBy   *string
	Prefix      string
	Layout      layout.Layout
	Paths       map[string]string
	Version     string
	Channel     string
	Shell       string
	PathProfile string
	DryRun      bool
	Component   string
	GUI         bool
	OS          string
	Distro      string
	Arch        string
	Offline     bool
	Options     map[string]string
	// Selected holds the ids of the components in the install, where it is known.
	Selected map[string]bool
}

type Script struct {
	L              *glua.LState
	Product        *model.Product
	Hooks          map[string]*glua.LFunction
	ComponentHooks map[string]map[string]*glua.LFunction
	dir            string
	host           Host
	assetByKey     map[string]model.Asset
	assetByPath    map[string]model.Asset
	currentCtx     context.Context
	When           map[string]*glua.LFunction
	Dynamic        []*glua.LFunction
}

func Load(path string, host Host) (*Script, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(abs); err != nil {
		return nil, err
	} else if fi.IsDir() {
		return nil, fmt.Errorf("lua: script is a directory: %s", abs)
	}
	L := glua.NewState(glua.Options{SkipOpenLibs: true})
	glua.OpenBase(L)
	glua.OpenTable(L)
	glua.OpenString(L)
	glua.OpenMath(L)
	glua.OpenCoroutine(L)
	s := &Script{
		L:              L,
		Product:        &model.Product{},
		Hooks:          map[string]*glua.LFunction{},
		ComponentHooks: map[string]map[string]*glua.LFunction{},
		When:           map[string]*glua.LFunction{},
		dir:            filepath.Dir(abs),
		host:           host,
		assetByKey:     map[string]model.Asset{},
		assetByPath:    map[string]model.Asset{},
	}
	s.register()

	loadCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	L.SetContext(loadCtx)
	err = L.DoFile(abs)
	L.SetContext(context.Background())
	if err != nil {
		L.Close()
		return nil, fmt.Errorf("lua: load %s: %w", path, err)
	}
	if err := s.validate(); err != nil {
		L.Close()
		return nil, err
	}
	return s, nil
}

func (s *Script) Close() {
	if s.L != nil {
		s.L.Close()
	}
}

func (s *Script) Dir() string {
	return s.dir
}

func (s *Script) SetHost(h Host) {
	s.host = h
}

func (s *Script) HasHook(name string) bool {
	return s.Hooks[name] != nil
}

func (s *Script) CallComponentHook(ctx context.Context, component, name string, c Context) error {
	byHook := s.ComponentHooks[component]
	if byHook == nil {
		return nil
	}
	return s.callFunction(ctx, byHook[name], c)
}

func (s *Script) callFunction(ctx context.Context, fn *glua.LFunction, c Context) error {
	if fn == nil {
		return nil
	}
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	s.currentCtx = callCtx
	defer func() { s.currentCtx = nil }()
	s.L.SetContext(callCtx)
	defer s.L.SetContext(context.Background())
	return s.L.CallByParam(glua.P{Fn: fn, NRet: 0, Protect: true}, s.contextTable(c))
}

func (s *Script) CallHook(ctx context.Context, name string, c Context) error {
	return s.callFunction(ctx, s.Hooks[name], c)
}

func (s *Script) assetPath(name string) (string, error) {
	if !s.hasCap("filesystem") {
		return "", fmt.Errorf("installer: the script did not declare the filesystem capability")
	}
	asset, ok := s.assetByKey[name]
	if !ok {
		asset, ok = s.assetByPath[name]
	}
	if !ok {
		return "", fmt.Errorf("installer: unknown asset %q", name)
	}
	path := asset.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.dir, path)
	}
	path = filepath.Clean(path)
	if rel, err := filepath.Rel(s.dir, path); err == nil {
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("installer: asset escapes the script directory: %s", asset.Path)
		}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("installer: asset %q: %w", name, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("installer: asset %q is a directory", name)
	}
	return path, nil
}

func (s *Script) hasCap(cap string) bool {
	return s.Product != nil && s.Product.Meta.Capabilities[cap]
}

func (s *Script) requireCap(cap string) error {
	if !s.hasCap(cap) {
		return fmt.Errorf("installer: capability %q is not declared", cap)
	}
	return nil
}

func (s *Script) validate() error {
	p := s.Product
	if p.Meta.ID == "" || p.Meta.Name == "" || p.Meta.Version == "" {
		return fmt.Errorf("lua: installer.meta requires id, name, and version")
	}
	if p.Layout.Kind != "" && !p.Layout.Kind.Valid() {
		return fmt.Errorf("lua: invalid layout %q", p.Layout.Kind)
	}
	if len(p.Components) == 0 {
		return fmt.Errorf("lua: at least one installer.component is required")
	}
	seen := map[string]bool{}
	for i := range p.Components {
		c := &p.Components[i]
		if seen[c.ID] {
			return fmt.Errorf("lua: duplicate component id %q", c.ID)
		}
		seen[c.ID] = true
		if err := validateComponent(c); err != nil {
			return err
		}
	}
	for id := range s.ComponentHooks {
		found := false
		for _, c := range p.Components {
			if c.ID == id {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("lua: hooks declared for unknown component %q", id)
		}
	}
	for _, a := range p.Assets {
		if a.Key == "" || a.Path == "" {
			return fmt.Errorf("lua: assets require key and path")
		}
		if _, ok := s.assetByKey[a.Key]; ok {
			return fmt.Errorf("lua: duplicate asset key %q", a.Key)
		}
		s.assetByKey[a.Key] = a
		if _, ok := s.assetByPath[a.Path]; ok {
			return fmt.Errorf("lua: duplicate asset path %q", a.Path)
		}
		s.assetByPath[a.Path] = a
	}
	return nil
}

func validateComponent(c *model.Component) error {
	if c.ID == "" {
		return fmt.Errorf("lua: component id is required")
	}
	if c.Group {
		return nil
	}
	if c.Source.Provider == "" && c.Bundled != nil {
		c.Source = *c.Bundled
	}
	switch c.Source.Provider {
	case "github":
		if c.Source.Repo == "" {
			return fmt.Errorf("lua: component %q: github source requires repo", c.ID)
		}
	case "path", "local":
		if c.Source.Path == "" {
			return fmt.Errorf("lua: component %q: %s source requires path", c.ID, c.Source.Provider)
		}
	case "none":
	default:
		return fmt.Errorf("lua: component %q: unsupported provider %q", c.ID, c.Source.Provider)
	}
	if c.Payload.Kind == "" {
		switch c.Source.Provider {
		case "local", "none":
			c.Payload.Kind = "directory"
		default:
			c.Payload.Kind = "archive"
		}
	}
	return nil
}
