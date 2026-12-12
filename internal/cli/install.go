package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/model"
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

	f, err := chooseFront(*c, cfg)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 6
	}
	if !planning && !c.yes && cfg.Interactive && (c.front == "" || c.front == "auto" || c.front == "console" || c.front == "tui") {
		if err := consoleWizard(script, c, cfg); err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 3
		}
	}
	opt := c.options(f, cfg)
	opt.BundleRoot = cfg.Env["LSINST_BUNDLE_ROOT"]
	opt.DryRun = planning
	engine, err := lifecycle.New(script, opt)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if planning {
		plan, err := engine.ResolveAll(context.Background())
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return exitCode(err)
		}
		if c.jsonOut {
			return writeJSON(cfg.Stdout, plan)
		}
		printPlan(cfg.Stdout, plan)
		return 0
	}
	if err := engine.Install(context.Background()); err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return exitCode(err)
	}
	return 0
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
	case "", "auto":
		if cfg.Interactive {
			return front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, true), nil
		}
		return front.NewSilent(cfg.Stderr), nil
	case "console":
		return front.NewConsole(cfg.Stdin, cfg.Stdout, cfg.Stderr, cfg.Interactive), nil
	case "silent":
		return front.NewSilent(cfg.Stderr), nil
	case "gui":
		return nil, errors.New("the GUI front is not implemented in this build")
	default:
		return nil, fmt.Errorf("unknown front %q", c.front)
	}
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
