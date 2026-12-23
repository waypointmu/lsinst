package uistate

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// the new installer's catalogue: gui and tui are old; widgets and their library are new, and need gui.
func newCatalogue() Description {
	comps := []ComponentInfo{
		{ID: "gui", Title: "GUI", Default: true, Depends: []string{"core"}},
		{ID: "tui", Title: "TUI", Default: true, Depends: []string{"core"}},
		{ID: "libs", Title: "Libraries", Group: true},
		{ID: "core", Title: "Core", Parent: "libs", Required: true},
		{ID: "kit", Title: "Art Kit", Parent: "libs", Default: true, Depends: []string{"gui"}},
		{ID: "chat", Title: "Chat Widget", Parent: "libs", Default: true, Depends: []string{"gui", "kit"}},
		{ID: "maps", Title: "Maps", Parent: "libs", Default: true, Depends: []string{"gui"}, Unavailable: "needs a graphical session"},
		{ID: "extra", Title: "Extra", Parent: "libs"}, // not a default
		{ID: "help", Title: "Help", Parent: "libs", Default: true},
	}
	d := Description{Components: comps}
	for _, c := range comps {
		if (c.Default || c.Required) && !c.Group && c.Unavailable == "" {
			d.Defaults = append(d.Defaults, c.ID)
		}
	}
	return d
}

func added(i InstalledInfo, d Description) []string {
	a := i.Preload(Answers{Action: ActionUpdate}, d)
	got := append([]string(nil), a.Added...)
	sort.Strings(got)
	return got
}

func TestPreloadAddsNewDefaultsOnUpdate(t *testing.T) {
	d := newCatalogue()
	cases := []struct {
		name string
		info InstalledInfo
		want []string
	}{
		{"old record without the offered list: every default not recorded is new",
			InstalledInfo{Relation: "newer", Components: []string{"core", "tui", "gui"}}, []string{"chat", "help", "kit"}},
		{"widgets and their dependencies are pulled in with gui present",
			InstalledInfo{Relation: "newer", Components: []string{"core", "gui", "tui", "help"}}, []string{"chat", "kit"}},
		{"no gui installed: widgets are not added, plain defaults are",
			InstalledInfo{Relation: "newer", Components: []string{"core", "tui"}, Offered: []string{"core", "tui", "gui"}}, []string{"help"}},
		{"a component offered and left out (help) stays out, a new one is added",
			InstalledInfo{Relation: "newer", Components: []string{"core", "gui", "tui", "kit"}, Offered: []string{"core", "gui", "tui", "help", "kit"}}, []string{"chat"}},
		{"everything offered before: nothing added",
			InstalledInfo{Relation: "newer", Components: []string{"core", "gui", "tui"}, Offered: []string{"core", "gui", "tui", "help", "kit", "chat", "extra"}}, nil},
		{"unavailable here: not added", // maps is unavailable
			InstalledInfo{Relation: "newer", Components: []string{"core", "gui", "tui", "help", "kit", "chat"}}, nil},
		{"a dependency left out earlier blocks its dependents",
			InstalledInfo{Relation: "newer", Components: []string{"core", "gui", "tui", "help"}, Offered: []string{"core", "gui", "tui", "help", "kit"}}, nil},
	}
	for _, c := range cases {
		if got := added(c.info, d); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: added %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPreloadComponentsIncludeAdditions(t *testing.T) {
	d := newCatalogue()
	i := InstalledInfo{Relation: "newer", Components: []string{"core", "gui", "tui"}}
	a := i.Preload(Answers{Action: ActionUpdate}, d)
	if got := strings.Join(a.Components, ","); got != "core,gui,tui,kit,chat,help" {
		t.Errorf("components %q", got)
	}
}

func TestRepairAndChangeKeepTheRecordedChoices(t *testing.T) {
	d := newCatalogue()
	for _, c := range []struct{ action, relation string }{
		{ActionReinstall, "same"}, {ActionReinstall, "older"}, {ActionChange, "newer"}, {ActionChange, "same"},
	} {
		i := InstalledInfo{Relation: c.relation, Components: []string{"core", "tui"}}
		a := i.Preload(Answers{Action: c.action}, d)
		if strings.Join(a.Components, ",") != "core,tui" || len(a.Added) != 0 {
			t.Errorf("%s/%s: %v added %v", c.action, c.relation, a.Components, a.Added)
		}
	}
}

func TestSummaryListsWhatIsNew(t *testing.T) {
	d := newCatalogue()
	a := Answers{Added: []string{"chat", "kit"}}
	var got string
	for _, l := range Summary(d, a, []string{"core", "kit", "chat"}) {
		if l.Label == "New" {
			got = l.Value
		}
	}
	if got != "Chat Widget, Art Kit" {
		t.Errorf("New line = %q", got)
	}
}
