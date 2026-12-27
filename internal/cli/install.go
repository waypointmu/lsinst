package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/plat"
	"github.com/waypointmu/lsinst/internal/tui"
	"github.com/waypointmu/lsinst/internal/wizard"
)

func runInstall(args []string, cfg Config, planning bool) int {
	args = reorderArgs(args)
	fs := newFlags("run", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !planning && c.dryRun {
		planning = true
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(cfg.Stderr, "lsinst: %s requires one installer.lua path\n", fs.Name())
		return 2
	}
	script, err := lua.Load(fs.Arg(0), nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer script.Close()

	answers, err := c.answers()
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 2
	}
	opt := c.options(nil, cfg)
	opt.DryRun = planning
	sess := wizard.New(script, opt)

	mode := chooseMode(*c, cfg, planning)
	switch mode {
	case modeTUI:
		runner := wizard.Runner{Self: selfExecutable(), Script: fs.Arg(0), App: script.Product.Meta.ID, Graphical: detect.HasGUI(cfg.Env)}
		if err := tui.Run(tui.Config{Session: sess, Runner: runner, Answers: answers, Stdin: cfg.Stdin, Stdout: cfg.Stdout}); err != nil {
			if errors.Is(err, tui.ErrCancelled) {
				return 130
			}
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
		return 0
	case modePlain:
		a, err := plainWizard(sess, answers, cfg)
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			if errors.Is(err, errCancelled) {
				return 130
			}
			return 3
		}
		answers = a
		if answers.Action == "uninstall" {
			if answers.Scope == "global" && !plat.IsRoot() {
				// the system's files need root: a process of its own, elevated
				r := wizard.Runner{Self: selfExecutable(), Script: fs.Arg(0), App: script.Product.Meta.ID, Graphical: false, Terminal: true}
				return installViaRunner(cfg, r, answers)
			}
			c.scope = answers.Scope
			store, err := stateStore(*c, cfg.Env)
			if err != nil {
				return fail(cfg, nil, err, 1)
			}
			f := front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, false)
			if err := lifecycle.Uninstall(context.Background(), store, f, script.Product.Meta.ID); err != nil {
				return fail(cfg, nil, err, exitCode(err))
			}
			return 0
		}
	}

	if answers.Scope == "global" && !plat.IsRoot() && !planning && mode != modeTUI {
		if mode != modePlain {
			return fail(cfg, nil, errors.New("a global install needs root; run it with sudo"), 4)
		}
		r := wizard.Runner{Self: selfExecutable(), Script: fs.Arg(0), App: script.Product.Meta.ID, Graphical: false, Terminal: true}
		return installViaRunner(cfg, r, answers)
	}

	var f front.Front
	var events *front.Events
	switch mode {
	case modeEvents:
		events = front.NewEvents(cfg.Stdout)
		f = events
	case modeSilent:
		f = front.NewSilent(cfg.Stderr)
	default:
		f = front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, mode == modePlain && cfg.Interactive)
	}
	opt = sess.Options(answers)
	opt.Front = f
	opt.DryRun = planning
	engine, err := lifecycle.New(script, opt)
	if err != nil {
		return fail(cfg, events, err, 1)
	}
	if planning {
		plan, err := engine.ResolveAll(context.Background())
		if err != nil {
			return fail(cfg, events, err, exitCode(err))
		}
		if c.jsonOut {
			return writeJSON(cfg.Stdout, plan)
		}
		printPlan(cfg.Stdout, plan)
		return 0
	}
	if err := engine.Install(context.Background()); err != nil {
		return fail(cfg, events, err, exitCode(err))
	}
	if events != nil {
		events.Done(true, "")
	}
	return 0
}

func fail(cfg Config, events *front.Events, err error, code int) int {
	if events != nil {
		events.Done(false, err.Error())
	} else {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
	}
	return code
}

type mode int

const (
	modeConsole mode = iota
	modePlain
	modeTUI
	modeEvents
	modeSilent
)

// chooseMode picks how this run talks to the user. Anything asked for with
// flags wins; otherwise a terminal gets the full-screen UI when it can show it,
// and a pipe or script gets plain output with the defaults.
func chooseMode(c common, cfg Config, planning bool) mode {
	switch {
	case c.events == "json":
		return modeEvents
	case planning:
		return modeConsole
	case c.front == "silent":
		return modeSilent
	case c.yes || !cfg.Interactive:
		return modeConsole
	case c.front == "plain" || c.front == "console":
		return modePlain
	case c.front == "tui":
		return modeTUI
	}
	if detect.TerminalCapable(cfg.Env) {
		return modeTUI
	}
	return modePlain
}

func selfExecutable() string {
	exe, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

func loadEngine(scriptPath string, c common, cfg Config, needFront bool) (*lua.Script, *lifecycle.Engine, int) {
	script, err := lua.Load(scriptPath, nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return nil, nil, 1
	}
	var f front.Front = front.NewSilent(cfg.Stderr)
	if needFront {
		var err error
		f, err = chooseFront(c, cfg)
		if err != nil {
			script.Close()
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return nil, nil, 6
		}
	}
	engine, err := lifecycle.New(script, c.options(f, cfg))
	if err != nil {
		script.Close()
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return nil, nil, 1
	}
	return script, engine, 0
}

func chooseFront(c common, cfg Config) (front.Front, error) {
	switch c.front {
	case "silent":
		return front.NewSilent(cfg.Stderr), nil
	case "", "auto", "console", "plain", "tui":
		return front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, cfg.Interactive && !c.yes), nil
	case "gui":
		return nil, errors.New("the graphical installer is started by the baked installer; run it without arguments on a desktop")
	}
	return nil, fmt.Errorf("unknown front %q", c.front)
}

func requiredMissing(components []model.Component) []string {
	var missing []string
	for _, c := range components {
		for _, cmd := range c.Requires.Commands {
			name := strings.SplitN(cmd, ">=", 2)[0]
			name = strings.SplitN(name, "=", 2)[0]
			if _, err := exec.LookPath(name); err != nil {
				missing = append(missing, cmd)
			}
		}
	}
	return missing
}

func printPlan(w io.Writer, plan *lifecycle.ProductPlan) {
	fmt.Fprintf(w, "%s %s\n", plan.Name, plan.Version)
	fmt.Fprintf(w, "  app: %s\n  scope: %s\n  method: %s\n  layout: %s\n  prefix: %s\n",
		plan.App, plan.Scope, plan.Method, plan.Layout.Kind, plan.Layout.Prefix)
	for _, c := range plan.Components {
		fmt.Fprintf(w, "  component %s: %s (%s)\n", c.Component, c.Version, c.Asset.Name)
		for _, entry := range c.PathEntries {
			fmt.Fprintf(w, "    PATH %s: %s\n", entry.Dir, entry.Status)
		}
	}
	for _, key := range []string{"bin", "lib", "data", "config", "state", "cache", "opt"} {
		fmt.Fprintf(w, "  %s: %s\n", key, plan.Paths[key])
	}
}
