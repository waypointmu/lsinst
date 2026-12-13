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
// has already answered stays.
func (i InstalledInfo) Preload(a Answers) Answers {
	if a.Scope == "" {
		a.Scope = i.Scope
	}
	if a.Prefix == "" {
		a.Prefix = i.Prefix
	}
	if len(a.Components) == 0 {
		a.Components = append([]string(nil), i.Components...)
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
