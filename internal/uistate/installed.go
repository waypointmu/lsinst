package uistate

import "fmt"

// What a person can do with an app that is already installed.
const (
	ActionUpdate    = "update"    // put this installer's version in place of the installed (older) one
	ActionReinstall = "reinstall" // put the same version (or an older one) in place again: repair
	ActionChange    = "change"    // go through the wizard again, starting from what was chosen
	ActionUninstall = "uninstall" // remove it
)

// InstalledInfo is an install of the app that was found: what a front end needs to offer update, repair, change and
// uninstall.
type InstalledInfo struct {
	Version  string `json:"version"`
	Scope    string `json:"scope"` // user or global
	Prefix   string `json:"prefix"`
	Updated  string `json:"updated,omitempty"`
	Relation string `json:"relation"` // this installer compared with the installed: newer, same or older
	// Locked says why lsinst may not change it (a package manager owns it); empty when it may.
	Locked string `json:"locked,omitempty"`
	// What was chosen at install.
	Components []string          `json:"components,omitempty"`
	Options    map[string]string `json:"options,omitempty"`
	AddPath    *bool             `json:"add_path,omitempty"`
	// Offered are the components the installer offered when this was installed, chosen or not. Nil for a record
	// made before that was kept: then only what was installed counts as offered.
	Offered []string `json:"offered_components,omitempty"`
}

// ActionChoice is one thing offered on the maintenance page.
type ActionChoice struct {
	Action string
	Label  string
	Note   string
}

// Choices are the actions offered, in order, for this installer's version (this).
func (i InstalledInfo) Choices(this string) []ActionChoice {
	if i.Locked != "" {
		return nil
	}
	var out []ActionChoice
	switch i.Relation {
	case "newer":
		out = append(out, ActionChoice{ActionUpdate, "Update to " + this, fmt.Sprintf("Replace version %s with %s, keeping your choices.", i.Version, this)})
	case "older":
		out = append(out, ActionChoice{ActionReinstall, "Reinstall " + this, fmt.Sprintf("Version %s is installed, which is newer than this installer. This puts %s in its place.", i.Version, this)})
	default:
		out = append(out, ActionChoice{ActionReinstall, "Repair", fmt.Sprintf("Put version %s back in place, keeping your choices: fixes missing or damaged files.", this)})
	}
	out = append(out,
		ActionChoice{ActionChange, "Change what is installed", "Go through the choices again: components, location and options."},
		ActionChoice{ActionUninstall, "Uninstall", "Remove it. Your own settings and files are kept."},
	)
	return out
}

// Preload fills answers from what was chosen at install, for an update, a repair or a change. Anything the person
// has already answered stays. d is this installer's description: on an update, a component it selects by default
// that the installed version did not offer is added (see NewDefaults).
func (i InstalledInfo) Preload(a Answers, d Description) Answers {
	if a.Scope == "" {
		a.Scope = i.Scope
	}
	if a.Prefix == "" {
		a.Prefix = i.Prefix
	}
	if len(a.Components) == 0 {
		a.Components = append([]string(nil), i.Components...)
		if a.Action == ActionUpdate && i.Relation == "newer" {
			a.Added = i.NewDefaults(d)
			a.Components = append(a.Components, a.Added...)
		}
	}
	if len(i.Options) > 0 {
		if a.Options == nil {
			a.Options = map[string]string{}
		}
		for k, v := range i.Options {
			if _, set := a.Options[k]; !set {
				a.Options[k] = v
			}
		}
	}
	if a.AddPath == nil {
		a.AddPath = i.AddPath
	}
	if a.AddPath == nil {
		yes := true // not asked before: the default, as in a first install
		a.AddPath = &yes
	}
	return a
}

// Words for the front ends, by action.
func ActionVerb(action string) string {
	switch action {
	case ActionUpdate:
		return "Update"
	case ActionReinstall:
		return "Repair"
	case ActionUninstall:
		return "Uninstall"
	case ActionChange:
		return "Apply"
	}
	return "Install"
}

// Headline says what is installed, in a sentence.
func (i InstalledInfo) Headline(name string) string {
	who := "for you"
	if i.Scope == "global" {
		who = "for everyone on this computer"
	}
	return fmt.Sprintf("%s %s is installed %s, in %s.", name, i.Version, who, i.Prefix)
}

// NewDefaults are the components an update adds: selected by default in d, not offered when the installed version
// was installed (a component the person left out then was offered, and stays out), and installable now, with
// everything they need. One that needs a component that is not installed and was offered before (the graphical
// client, say, left out) is not added.
func (i InstalledInfo) NewDefaults(d Description) []string {
	offered := map[string]bool{}
	installed := map[string]bool{}
	for _, id := range i.Components {
		offered[id] = true
		installed[id] = true
	}
	for _, id := range i.Offered {
		offered[id] = true
	}
	info := map[string]ComponentInfo{}
	for _, c := range d.Components {
		info[c.ID] = c
	}
	var leaves func(id string) []string
	leaves = func(id string) []string {
		c, ok := info[id]
		if !ok {
			return nil
		}
		if !c.Group {
			return []string{id}
		}
		var out []string
		for _, o := range d.Components {
			if o.Parent == id {
				out = append(out, leaves(o.ID)...)
			}
		}
		return out
	}
	memo := map[string]bool{}
	var ok func(id string, path map[string]bool) bool
	ok = func(id string, path map[string]bool) bool {
		if installed[id] {
			return true
		}
		if v, done := memo[id]; done {
			return v
		}
		c, known := info[id]
		if !known || c.Unavailable != "" || offered[id] || path[id] {
			return false
		}
		path[id] = true
		good := true
		for _, dep := range c.Depends {
			for _, l := range leaves(dep) {
				if !ok(l, path) {
					good = false
				}
			}
		}
		if good && len(c.DependsAny) > 0 {
			any := false
			for _, dep := range c.DependsAny {
				if ok(dep, path) {
					any = true
				}
			}
			good = any
		}
		delete(path, id)
		memo[id] = good
		return good
	}
	var out []string
	for _, id := range d.Defaults {
		if c, known := info[id]; known && !c.Group && !offered[id] && ok(id, map[string]bool{}) {
			out = append(out, id)
		}
	}
	return out
}
