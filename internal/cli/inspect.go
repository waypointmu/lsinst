package cli

import (
	"fmt"

	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
)

func runInspect(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("inspect", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: inspect requires one installer.lua path")
		return 2
	}
	script, err := lua.Load(fs.Arg(0), nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer script.Close()
	engine, err := lifecycle.New(script, c.options(nil, cfg))
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	d, err := engine.Describe()
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if c.jsonOut {
		return writeJSON(cfg.Stdout, d)
	}
	fmt.Fprintf(cfg.Stdout, "%s %s (%s, %s)\n", d.Name, d.Version, d.Scope, d.Prefix)
	for _, ci := range d.Components {
		indent := ""
		for p := ci.Parent; p != ""; {
			indent += "  "
			next := ""
			for _, x := range d.Components {
				if x.ID == p {
					next = x.Parent
				}
			}
			p = next
		}
		note := ""
		if ci.Unavailable != "" {
			note = "  (unavailable: " + ci.Unavailable + ")"
		}
		kind := "component"
		if ci.Group {
			kind = "group"
		}
		fmt.Fprintf(cfg.Stdout, "  %s%s [%s] %s%s\n", indent, ci.ID, kind, ci.Title, note)
	}
	for _, o := range d.Options {
		fmt.Fprintf(cfg.Stdout, "  option %s (%s, default %s): %s\n", o.ID, o.Type, o.Default, o.Label)
	}
	return 0
}
