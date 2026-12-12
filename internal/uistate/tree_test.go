package uistate

import (
	"strings"
	"testing"

	"github.com/waypointmu/lsinst/internal/resolve"
)

func fixture(t *testing.T) *Tree {
	t.Helper()
	comps := []ComponentInfo{
		{ID: "gui", Title: "GUI", Default: true, Depends: []string{"tf"}},
		{ID: "tui", Title: "TUI", Default: true, Depends: []string{"tf"}},
		{ID: "libs", Title: "Libraries", Group: true},
		{ID: "tf", Title: "TF", Parent: "libs", Required: true},
		{ID: "editor", Title: "Editor", Parent: "libs", Depends: []string{"gui"}},
		{ID: "old", Title: "Old", Parent: "libs", Unavailable: "not on this CPU"},
		{ID: "a", Title: "A", Conflicts: []string{"tui"}},
	}
	var nodes []resolve.Node
	var defaults []string
	for _, c := range comps {
		nodes = append(nodes, resolve.Node{ID: c.ID, Parent: c.Parent, Depends: c.Depends, Conflicts: c.Conflicts,
			Required: c.Required, Default: c.Default, Group: c.Group, Unavailable: c.Unavailable})
		if c.Default || c.Required {
			defaults = append(defaults, c.ID)
		}
	}
	rt, err := resolve.New(nodes)
	if err != nil {
		t.Fatal(err)
	}
	prev := func(want []string) (Preview, error) {
		res, err := rt.Resolve(want)
		p := Preview{Order: res.Order, Locked: map[string][]string{}, Needed: res.Needed}
		for id := range res.Needed {
			if res.Locked(id) {
				p.Locked[id] = res.Needed[id]
			}
		}
		if err != nil {
			p.Error = err.Error()
		}
		return p, nil
	}
	return NewTree(Description{Components: comps, Defaults: defaults}, nil, prev)
}

func rowOf(t *Tree, id string) int {
	for i, r := range t.Rows {
		if r.Info.ID == id {
			return i
		}
	}
	return -1
}

func TestStartsFromDefaultsWithLockedLibrary(t *testing.T) {
	tr := fixture(t)
	if !tr.Installed()["gui"] || !tr.Installed()["tf"] || tr.Installed()["editor"] {
		t.Fatalf("installed = %v", tr.Installed())
	}
	if got := tr.State(tr.Rows[rowOf(tr, "libs")].Info); got != 1 {
		t.Fatalf("libs should be partly on, got %d", got)
	}
}

func TestUntickingADependencyAlsoUnticksItsDependents(t *testing.T) {
	tr := fixture(t)
	tr.Toggle(rowOf(tr, "editor"))
	if !tr.Installed()["editor"] {
		t.Fatal("editor not ticked")
	}
	tr.Toggle(rowOf(tr, "gui"))
	if tr.Installed()["gui"] || tr.Installed()["editor"] {
		t.Fatalf("gui and the editor that needs it should both go: %v", tr.Installed())
	}
	if !strings.Contains(tr.Status, "Also removed Editor") || strings.Contains(tr.Status, "lib-") {
		t.Fatalf("status should name the editor by title: %q", tr.Status)
	}
	if !tr.Installed()["tui"] {
		t.Fatal("unrelated components must stay")
	}
}

func TestCannotUntickWhatARequiredComponentNeeds(t *testing.T) {
	comps := []ComponentInfo{
		{ID: "base", Title: "Base"},
		{ID: "core", Title: "Core", Required: true, Depends: []string{"base"}},
	}
	rt, _ := resolve.New([]resolve.Node{{ID: "base"}, {ID: "core", Required: true, Depends: []string{"base"}}})
	tr := NewTree(Description{Components: comps, Defaults: []string{"core"}}, nil, func(w []string) (Preview, error) {
		res, err := rt.Resolve(w)
		p := Preview{Order: res.Order, Locked: map[string][]string{}, Needed: res.Needed}
		for id := range res.Needed {
			if res.Locked(id) {
				p.Locked[id] = res.Needed[id]
			}
		}
		if err != nil {
			p.Error = err.Error()
		}
		return p, nil
	})
	tr.Toggle(rowOf(tr, "base"))
	if !tr.Installed()["base"] || !strings.Contains(tr.Status, "required") {
		t.Fatalf("base must stay: %q", tr.Status)
	}
}

func TestRequiredCannotBeRemoved(t *testing.T) {
	tr := fixture(t)
	tr.Toggle(rowOf(tr, "tf"))
	if !tr.Installed()["tf"] || tr.Status != "TF is required" {
		t.Fatal("a required component was removed")
	}
}

func TestUnavailableRowExplainsItself(t *testing.T) {
	tr := fixture(t)
	i := rowOf(tr, "old")
	tr.Toggle(i)
	if tr.Installed()["old"] || !strings.Contains(tr.Status, "not on this CPU") {
		t.Fatalf("status %q", tr.Status)
	}
	if tr.Note(tr.Rows[i].Info) != "not on this CPU" {
		t.Fatal("note should give the reason")
	}
}

func TestConflictIsRevertedWithMessage(t *testing.T) {
	tr := fixture(t)
	tr.Toggle(rowOf(tr, "a"))
	if tr.Installed()["a"] || !strings.Contains(tr.Status, "conflicts") {
		t.Fatalf("installed=%v status=%q", tr.Installed(), tr.Status)
	}
	if ok, _ := tr.Ready(); !ok {
		t.Fatal("selection should still be valid after the revert")
	}
}

func TestGroupToggleAndFold(t *testing.T) {
	tr := fixture(t)
	g := rowOf(tr, "libs")
	tr.Toggle(g)
	if !tr.Installed()["editor"] {
		t.Fatal("ticking the group should tick its available members")
	}
	if tr.Installed()["old"] {
		t.Fatal("an unavailable member must stay off")
	}
	tr.Fold(g, true)
	if rowOf(tr, "tf") != -1 {
		t.Fatal("folded group still lists its members")
	}
	tr.SetAll(false)
	if ok, _ := tr.Ready(); ok == false {
		t.Fatal("the required library keeps the selection valid")
	}
	tr.SetDefaults()
	if !tr.Installed()["tui"] {
		t.Fatal("defaults not restored")
	}
}
