package wizard

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/waypointmu/lsinst/internal/lifecycle"
)

type Line struct{ Label, Value string }

// Summary is the review page: what is about to happen, in plain words.
func Summary(d lifecycle.Description, a Answers, order []string) []Line {
	titles := map[string]string{}
	for _, c := range d.Components {
		titles[c.ID] = c.Title
	}
	var names []string
	for _, id := range order {
		names = append(names, titles[id])
	}
	scope := "Just me"
	if a.Scope == "global" {
		scope = "Everyone on this computer"
	}
	lines := []Line{
		{"Install for", scope},
		{"Location", d.Prefix},
		{"Components", strings.Join(names, ", ")},
	}
	if a.AddPath == nil || *a.AddPath {
		lines = append(lines, Line{"PATH", "add the program directory to PATH"})
	} else {
		lines = append(lines, Line{"PATH", "leave unchanged"})
	}
	for _, o := range d.Options {
		if o.Hidden {
			continue
		}
		v, ok := a.Options[o.ID]
		if !ok {
			v = o.Default
		}
		switch o.Type {
		case "bool":
			if v == "true" {
				v = "yes"
			} else {
				v = "no"
			}
		case "choice":
			for _, c := range o.Choices {
				if c.Value == v {
					v = c.Label
				}
			}
		}
		lines = append(lines, Line{o.Label, v})
	}
	return lines
}

func (l Line) String() string { return fmt.Sprintf("%-12s %s", l.Label+":", l.Value) }

// Launch starts the program the script offers at the end of an install, detached
// from the installer. $bin, $lib, $data, $config, $prefix and $home in argv are
// replaced from the installed layout.
func Launch(d lifecycle.Description, argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("nothing to launch")
	}
	r := strings.NewReplacer(
		"$bin", d.Paths["bin"], "$lib", d.Paths["lib"], "$data", d.Paths["data"],
		"$config", d.Paths["config"], "$prefix", d.Prefix, "$home", os.Getenv("HOME"),
	)
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = r.Replace(a)
	}
	cmd := exec.Command(out[0], out[1:]...)
	cmd.SysProcAttr = detach()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
