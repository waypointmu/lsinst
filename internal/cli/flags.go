package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/wizard"
)

type common struct {
	scope           string
	method          string
	layout          string
	prefix          string
	root            string
	channel         string
	version         string
	front           string
	yes             bool
	dryRun          bool
	offline         bool
	jsonOut         bool
	addPath         bool
	noAddPath       bool
	pathTarget      string
	pathProfile     string
	shell           string
	stateBase       string
	cacheBase       string
	allowUnverified bool
	components      []string
	exclude         []string
	opts            map[string]string
	source          string
	events          string
	answersFile     string
}

func (c *common) add(fs *flag.FlagSet) {
	fs.StringVar(&c.scope, "scope", "", "user or global")
	fs.StringVar(&c.method, "method", "", "tar, files, deb, rpm, pacman, apk, appimage, brew, native")
	fs.StringVar(&c.layout, "layout", "", "xdg, home-bin, opt, fhs, native, staged, custom")
	fs.StringVar(&c.prefix, "prefix", "", "installation prefix")
	fs.StringVar(&c.root, "root", "", "staged installation root")
	fs.StringVar(&c.channel, "channel", "", "release channel")
	fs.StringVar(&c.version, "version", "", "release version")
	fs.StringVar(&c.front, "front", "auto", "auto, tui, plain, silent")
	fs.StringVar(&c.events, "events", "", "json: report progress as JSON lines")
	fs.StringVar(&c.answersFile, "answers", "", "read answers from a JSON file")
	fs.BoolVar(&c.yes, "yes", false, "accept defaults")
	fs.BoolVar(&c.yes, "y", false, "accept defaults")
	fs.BoolVar(&c.dryRun, "dry-run", false, "resolve without changing anything")
	fs.BoolVar(&c.offline, "offline", false, "use only cached or local artifacts")
	fs.BoolVar(&c.jsonOut, "json", false, "machine-readable output")
	fs.BoolVar(&c.addPath, "add-path", false, "add the bin directory to PATH")
	fs.BoolVar(&c.noAddPath, "no-add-path", false, "do not modify PATH")
	fs.StringVar(&c.pathTarget, "path-target", "", "login, rc, both, file, or auto")
	fs.StringVar(&c.pathProfile, "path-profile", "", "profile file for PATH integration")
	fs.StringVar(&c.shell, "shell", "", "shell for PATH integration")
	fs.StringVar(&c.stateBase, "state-home", "", "override the LSI state base")
	fs.StringVar(&c.cacheBase, "cache-home", "", "override the download cache base")
	fs.BoolVar(&c.allowUnverified, "allow-unverified", false, "allow a missing checksum")
	fs.Func("component", "install this component (repeatable)", func(v string) error {
		c.components = append(c.components, splitList(v)...)
		return nil
	})
	fs.Func("exclude", "leave out this component unless another needs it (repeatable)", func(v string) error {
		c.exclude = append(c.exclude, splitList(v)...)
		return nil
	})
	fs.Func("opt", "set an installer option, id=value (repeatable)", func(v string) error {
		k, val, ok := strings.Cut(v, "=")
		if !ok || k == "" {
			return fmt.Errorf("expected id=value, got %q", v)
		}
		if c.opts == nil {
			c.opts = map[string]string{}
		}
		c.opts[k] = val
		return nil
	})
	fs.StringVar(&c.source, "source", "auto", "where components come from: auto, bundled, fetch, or ask (the bundled copy unless a newer release exists and you say yes)")
}

// answers gathers what the flags (and an --answers file, which flags override) say.
func (c *common) answers() (wizard.Answers, error) {
	var a wizard.Answers
	if c.answersFile != "" {
		body, err := os.ReadFile(c.answersFile)
		if err != nil {
			return a, err
		}
		if err := json.Unmarshal(body, &a); err != nil {
			return a, fmt.Errorf("%s: %w", c.answersFile, err)
		}
	}
	if c.scope != "" {
		a.Scope = c.scope
	}
	if c.prefix != "" {
		a.Prefix = c.prefix
	}
	if len(c.components) > 0 {
		a.Components = c.components
	}
	if len(c.exclude) > 0 {
		a.Exclude = c.exclude
	}
	for k, v := range c.opts {
		if a.Options == nil {
			a.Options = map[string]string{}
		}
		a.Options[k] = v
	}
	switch {
	case c.addPath:
		t := true
		a.AddPath = &t
	case c.noAddPath:
		f := false
		a.AddPath = &f
	}
	if c.source != "" && c.source != "auto" {
		a.Source = c.source
	}
	return a, nil
}

func (c *common) scopeValue() record.Scope {
	switch record.Scope(c.scope) {
	case record.ScopeGlobal:
		return record.ScopeGlobal
	case record.ScopeStaged:
		return record.ScopeStaged
	default:
		return record.ScopeUser
	}
}

func (c *common) options(f front.Front, cfg Config) lifecycle.Options {
	return lifecycle.Options{
		Scope:           c.scopeValue(),
		Method:          record.Method(c.method),
		LayoutKind:      layout.Kind(c.layout),
		Prefix:          c.prefix,
		Root:            c.root,
		Channel:         c.channel,
		Version:         c.version,
		DryRun:          c.dryRun,
		Yes:             c.yes,
		Offline:         c.offline,
		AddPath:         c.addPath,
		NoAddPath:       c.noAddPath,
		PathTarget:      c.pathTarget,
		PathProfile:     c.pathProfile,
		Shell:           c.shell,
		AllowUnverified: c.allowUnverified,
		Interactive:     cfg.Interactive,
		Front:           f,
		Env:             cfg.Env,
		Home:            cfg.Env["HOME"],
		StateBase:       c.stateBase,
		CacheBase:       c.cacheBase,
		Components:      c.components,
		Exclude:         c.exclude,
		Opts:            c.opts,
		SourceMode:      c.source,
		GUI:             detect.HasGUI(cfg.Env),
	}
}

var valueFlags = map[string]bool{
	"scope": true, "method": true, "layout": true, "prefix": true, "root": true,
	"channel": true, "version": true, "front": true, "path-target": true,
	"path-profile": true, "shell": true, "state-home": true, "cache-home": true,
	"out": true, "o": true, "runtime": true, "gui": true, "platform": true, "script": true,
	"component": true, "extract": true, "format": true, "arch": true, "target": true,
	"exclude": true, "opt": true, "source": true, "events": true, "answers": true,
}

func reorderArgs(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			name := arg
			if j := strings.IndexByte(name, '='); j >= 0 {
				name = name[:j]
			}
			name = strings.TrimLeft(name, "-")
			if valueFlags[name] && !strings.Contains(arg, "=") && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func newFlags(name string, errOut io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() {}
	return fs
}
