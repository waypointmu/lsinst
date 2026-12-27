package layout

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

type Kind string

const (
	XDG     Kind = "xdg"
	HomeBin Kind = "home-bin"
	Opt     Kind = "opt"
	FHS     Kind = "fhs"
	Native  Kind = "native"
	Staged  Kind = "staged"
	Custom  Kind = "custom"
	// Windows: a program folder (per user under %LOCALAPPDATA%\Programs, for everyone under %ProgramFiles%), with
	// the program, its helpers and its data in that one folder.
	Windows Kind = "windows"
)

type Layout struct {
	Kind   Kind   `json:"kind"`
	Home   string `json:"home,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Bin    string `json:"bin"`
	Lib    string `json:"lib"`
	Data   string `json:"data"`
	Config string `json:"config"`
	State  string `json:"state"`
	Cache  string `json:"cache"`
	Opt    string `json:"opt"`
}

type Inputs struct {
	Kind      Kind
	App       string
	UserHome  string
	AppHome   string
	Prefix    string
	Root      string
	Env       map[string]string
	Overrides Layout
	// Global is true for an install for everyone (it picks the default folder of the windows layout).
	Global bool
}

var appPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func Resolve(in Inputs) (Layout, error) {
	kind := in.Kind
	if kind == "" {
		kind = XDG
	}
	if !kind.Valid() {
		return Layout{}, fmt.Errorf("layout: unknown kind %q", kind)
	}
	if !appPattern.MatchString(in.App) {
		return Layout{}, fmt.Errorf("layout: invalid app name %q", in.App)
	}
	env := in.Env
	if env == nil {
		env = map[string]string{}
	}
	userHome := in.UserHome
	if userHome == "" {
		userHome = env["HOME"]
	}
	if userHome != "" {
		userHome = filepath.Clean(userHome)
	}
	if userHome == "" && kind != FHS && kind != Native && kind != Staged && kind != Windows {
		return Layout{}, fmt.Errorf("layout: user home is required for %s", kind)
	}

	var l Layout
	switch kind {
	case XDG:
		l = xdgDefaults(userHome, in.App, env)
	case HomeBin:
		appHome := in.AppHome
		if appHome == "" {
			appHome = filepath.Join(userHome, "."+in.App)
		}
		l = Layout{
			Kind:   HomeBin,
			Home:   appHome,
			Prefix: userHome,
			Bin:    filepath.Join(userHome, "bin"),
			Lib:    filepath.Join(appHome, "lib"),
			Data:   appHome,
			Config: appHome,
			State:  appHome,
			Cache:  filepath.Join(envOr(env, "XDG_CACHE_HOME", filepath.Join(userHome, ".cache")), in.App),
			Opt:    appHome,
		}
	case Opt:
		l = xdgDefaults(userHome, in.App, env)
		l.Kind = Opt
		l.Opt = filepath.Join(userHome, ".local", "opt", in.App)
	case FHS:
		prefix := in.Prefix
		if prefix == "" {
			prefix = "/usr/local"
		}
		l = fhs(prefix, in.App)
	case Native:
		l = Layout{
			Kind:   Native,
			Prefix: "/usr",
			Bin:    "/usr/bin",
			Lib:    filepath.Join("/usr/lib", in.App),
			Data:   filepath.Join("/usr/share", in.App),
			Config: filepath.Join("/etc", in.App),
			State:  filepath.Join("/var/lib", in.App),
			Cache:  filepath.Join("/var/cache", in.App),
			Opt:    filepath.Join("/opt", in.App),
		}
	case Staged:
		if in.Root == "" {
			return Layout{}, fmt.Errorf("layout: staged layout requires a root")
		}
		root := filepath.Clean(in.Root)
		l = Layout{
			Kind:   Staged,
			Prefix: root,
			Bin:    filepath.Join(root, "bin"),
			Lib:    filepath.Join(root, "lib", in.App),
			Data:   filepath.Join(root, "share", in.App),
			Config: filepath.Join(root, "etc", in.App),
			State:  filepath.Join(root, "var", "lib", in.App),
			Cache:  filepath.Join(root, "var", "cache", in.App),
			Opt:    filepath.Join(root, "opt", in.App),
		}
	case Windows:
		l = windowsDefaults(in.App, env, in.Global, in.Overrides.Prefix)
	case Custom:
		if in.Overrides.Bin == "" || in.Overrides.Data == "" {
			return Layout{}, fmt.Errorf("layout: custom layout requires bin and data")
		}
		l = xdgDefaults(userHome, in.App, env)
		l.Kind = Custom
	}

	apply(&l.Home, in.Overrides.Home)
	apply(&l.Prefix, in.Overrides.Prefix)
	apply(&l.Bin, in.Overrides.Bin)
	apply(&l.Lib, in.Overrides.Lib)
	apply(&l.Data, in.Overrides.Data)
	apply(&l.Config, in.Overrides.Config)
	apply(&l.State, in.Overrides.State)
	apply(&l.Cache, in.Overrides.Cache)
	apply(&l.Opt, in.Overrides.Opt)

	vars := variables(in.App, userHome, env)
	vars["prefix"] = expand(l.Prefix, vars)
	l.Prefix = vars["prefix"]
	vars["home"] = expand(l.Home, vars)
	l.Home = vars["home"]

	l.Bin = expand(l.Bin, vars)
	l.Lib = expand(l.Lib, vars)
	l.Data = expand(l.Data, vars)
	l.Config = expand(l.Config, vars)
	l.State = expand(l.State, vars)
	l.Cache = expand(l.Cache, vars)
	l.Opt = expand(l.Opt, vars)

	if l.Home != "" {
		p, err := cleanPath("home", l.Home)
		if err != nil {
			return Layout{}, err
		}
		l.Home = p
	}
	if l.Prefix != "" {
		p, err := cleanPath("prefix", l.Prefix)
		if err != nil {
			return Layout{}, err
		}
		l.Prefix = p
	}

	dirs := []struct {
		name string
		p    *string
	}{
		{"bin", &l.Bin},
		{"lib", &l.Lib},
		{"data", &l.Data},
		{"config", &l.Config},
		{"state", &l.State},
		{"cache", &l.Cache},
		{"opt", &l.Opt},
	}
	for _, d := range dirs {
		p, err := cleanPath(d.name, *d.p)
		if err != nil {
			return Layout{}, err
		}
		*d.p = p
	}
	return l, nil
}

func (k Kind) Valid() bool {
	switch k {
	case XDG, HomeBin, Opt, FHS, Native, Staged, Custom, Windows:
		return true
	}
	return false
}

func xdgDefaults(userHome, app string, env map[string]string) Layout {
	binHome := envOr(env, "XDG_BIN_HOME", filepath.Join(userHome, ".local", "bin"))
	dataHome := envOr(env, "XDG_DATA_HOME", filepath.Join(userHome, ".local", "share"))
	configHome := envOr(env, "XDG_CONFIG_HOME", filepath.Join(userHome, ".config"))
	stateHome := envOr(env, "XDG_STATE_HOME", filepath.Join(userHome, ".local", "state"))
	cacheHome := envOr(env, "XDG_CACHE_HOME", filepath.Join(userHome, ".cache"))
	return Layout{
		Kind:   XDG,
		Prefix: filepath.Join(userHome, ".local"),
		Bin:    binHome,
		Lib:    filepath.Join(dataHome, app, "lib"),
		Data:   filepath.Join(dataHome, app),
		Config: filepath.Join(configHome, app),
		State:  filepath.Join(stateHome, app),
		Cache:  filepath.Join(cacheHome, app),
		Opt:    filepath.Join(userHome, ".local", "opt", app),
	}
}

// envCI reads an environment variable the way Windows does, ignoring case.
func envCI(env map[string]string, key string) string {
	if v, ok := env[key]; ok {
		return v
	}
	for k, v := range env {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func windowsDefaults(app string, env map[string]string, global bool, prefix string) Layout {
	local := envCI(env, "LOCALAPPDATA")
	roaming := envCI(env, "APPDATA")
	if prefix == "" {
		if global {
			pf := envCI(env, "ProgramFiles")
			if pf == "" {
				pf = `C:\Program Files`
			}
			prefix = pf + `\` + app
		} else {
			if local == "" {
				local = envCI(env, "USERPROFILE") + `\AppData\Local`
			}
			prefix = local + `\Programs\` + app
		}
	}
	prefix = expand(prefix, variables(app, "", env))
	if local == "" {
		local = prefix
	}
	if roaming == "" {
		roaming = prefix
	}
	return Layout{
		Kind:   Windows,
		Prefix: prefix,
		Bin:    prefix,
		Lib:    prefix,
		Data:   prefix,
		Config: roaming + `\` + app,
		State:  local + `\` + app,
		Cache:  local + `\` + app + `\cache`,
		Opt:    prefix,
	}
}

func fhs(prefix, app string) Layout {
	return Layout{
		Kind:   FHS,
		Prefix: prefix,
		Bin:    filepath.Join(prefix, "bin"),
		Lib:    filepath.Join(prefix, "lib", app),
		Data:   filepath.Join(prefix, "share", app),
		Config: filepath.Join(prefix, "etc", app),
		State:  filepath.Join("/var/lib", app),
		Cache:  filepath.Join("/var/cache", app),
		Opt:    filepath.Join("/opt", app),
	}
}

func apply(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}

func variables(app, userHome string, env map[string]string) map[string]string {
	return map[string]string{
		"app":             app,
		"HOME":            userHome,
		"XDG_BIN_HOME":    envOr(env, "XDG_BIN_HOME", filepath.Join(userHome, ".local", "bin")),
		"XDG_DATA_HOME":   envOr(env, "XDG_DATA_HOME", filepath.Join(userHome, ".local", "share")),
		"XDG_CONFIG_HOME": envOr(env, "XDG_CONFIG_HOME", filepath.Join(userHome, ".config")),
		"XDG_STATE_HOME":  envOr(env, "XDG_STATE_HOME", filepath.Join(userHome, ".local", "state")),
		"XDG_CACHE_HOME":  envOr(env, "XDG_CACHE_HOME", filepath.Join(userHome, ".cache")),
		"XDG_RUNTIME_DIR": env["XDG_RUNTIME_DIR"],
		"LOCALAPPDATA":    envCI(env, "LOCALAPPDATA"),
		"APPDATA":         envCI(env, "APPDATA"),
		"PROGRAMFILES":    envCI(env, "ProgramFiles"),
		"PROGRAMDATA":     envCI(env, "ProgramData"),
		"USERPROFILE":     envCI(env, "USERPROFILE"),
	}
}

func expand(s string, vars map[string]string) string {
	if s == "" {
		return ""
	}
	pairs := make([]string, 0, len(vars)*3)
	for k, v := range vars {
		pairs = append(pairs, "$"+k, v, "${"+k+"}", v, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

func envOr(env map[string]string, key, fallback string) string {
	if v := env[key]; v != "" {
		return v
	}
	return fallback
}

func cleanPath(name, s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("layout: %s is empty", name)
	}
	if !filepath.IsAbs(s) {
		return "", fmt.Errorf("layout: %s must be absolute: %q", name, s)
	}
	if strings.ContainsAny(strings.TrimPrefix(s, filepath.VolumeName(s)), ":\n\r\t") {
		return "", fmt.Errorf("layout: %s contains an unsafe character: %q", name, s)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("layout: %s contains a control character", name)
		}
	}
	for _, part := range strings.Split(s, string(filepath.Separator)) {
		if part == ".." {
			return "", fmt.Errorf("layout: %s contains '..': %q", name, s)
		}
	}
	return filepath.Clean(s), nil
}
