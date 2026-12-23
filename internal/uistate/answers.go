package uistate

import (
	"fmt"
	"sort"
	"strings"
)

type Answers struct {
	Scope      string            `json:"scope,omitempty"`
	Prefix     string            `json:"prefix,omitempty"`
	Components []string          `json:"components,omitempty"`
	Exclude    []string          `json:"exclude,omitempty"`
	Options    map[string]string `json:"options,omitempty"`
	// AddPath is nil until answered; the default is to add.
	AddPath *bool  `json:"add_path,omitempty"`
	Source  string `json:"source,omitempty"`
	// Action is what to do with an install that is already there (the Action* constants); empty is a plain install.
	Action string `json:"action,omitempty"`
	// Added are the components an update adds because this installer offers them by default and the installed
	// version did not (already part of Components); the review page lists them.
	Added []string `json:"added,omitempty"`
}

// Preview says what installing the chosen components would involve.
type Preview struct {
	Order  []string            `json:"order"`
	Chosen []string            `json:"chosen"`
	Locked map[string][]string `json:"locked,omitempty"`
	// Needed lists, for every component in the install, the components that need it.
	Needed map[string][]string `json:"needed,omitempty"`
	Error  string              `json:"error,omitempty"`
}

// Args renders the answers as the flags for an unattended run, which is also how
// an elevated process is started.
func (a Answers) Args() []string {
	args := []string{"--yes"}
	if a.Scope != "" {
		args = append(args, "--scope", a.Scope)
	}
	if a.Prefix != "" {
		args = append(args, "--prefix", a.Prefix)
	}
	if len(a.Components) > 0 {
		args = append(args, "--component", strings.Join(a.Components, ","))
	}
	if len(a.Exclude) > 0 {
		args = append(args, "--exclude", strings.Join(a.Exclude, ","))
	}
	keys := make([]string, 0, len(a.Options))
	for k := range a.Options {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, "--opt", k+"="+a.Options[k])
	}
	if a.AddPath != nil {
		if *a.AddPath {
			args = append(args, "--add-path")
		} else {
			args = append(args, "--no-add-path")
		}
	}
	if a.Source != "" && a.Source != "auto" {
		args = append(args, "--source", a.Source)
	}
	return args
}

type Line struct{ Label, Value string }

func (l Line) String() string { return fmt.Sprintf("%-12s %s", l.Label+":", l.Value) }

// Summary is the review page: what is about to happen, in plain words.
func Summary(d Description, a Answers, order []string) []Line {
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
	}
	// when the layout splits programs and data across folders, say where each goes
	for _, w := range []struct{ label, key string }{{"Programs", "bin"}, {"Libraries", "lib"}, {"Data", "data"}} {
		if p := d.Paths[w.key]; p != "" && !strings.HasPrefix(p, d.Prefix+"/") && p != d.Prefix {
			lines = append(lines, Line{w.label, p})
		}
	}
	lines = append(lines, Line{"Components", strings.Join(names, ", ")})
	if len(a.Added) > 0 {
		var added []string
		for _, id := range a.Added {
			if t := titles[id]; t != "" {
				added = append(added, t)
			} else {
				added = append(added, id)
			}
		}
		lines = append(lines, Line{"New", strings.Join(added, ", ")})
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
