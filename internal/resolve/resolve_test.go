package resolve

import (
	"reflect"
	"strings"
	"testing"
)

func tree(t *testing.T, nodes ...Node) *Tree {
	t.Helper()
	tr, err := New(nodes)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func fixture(t *testing.T) *Tree {
	return tree(t,
		Node{ID: "gui", Default: true, Depends: []string{"tf", "help"}},
		Node{ID: "tui", Default: true, Depends: []string{"tf", "help"}},
		Node{ID: "libs", Group: true},
		Node{ID: "tf", Parent: "libs", Required: true},
		Node{ID: "help", Parent: "libs", Default: true},
		Node{ID: "editor", Parent: "libs", Depends: []string{"gui"}},
	)
}

func TestDependenciesPulledInFirst(t *testing.T) {
	tr := fixture(t)
	res, err := tr.Resolve([]string{"gui"})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Order; got[len(got)-1] != "gui" {
		t.Fatalf("gui must come after its libraries: %v", got)
	}
	if !res.Locked("help") || res.Chosen["help"] {
		t.Fatalf("help should be locked by gui: %+v", res)
	}
}

func TestDependingOnAGroupBringsEveryMember(t *testing.T) {
	tr := tree(t,
		Node{ID: "app", Depends: []string{"libs"}},
		Node{ID: "libs", Group: true},
		Node{ID: "a", Parent: "libs"},
		Node{ID: "b", Parent: "libs"},
	)
	res, err := tr.Resolve([]string{"app"})
	if err != nil || !reflect.DeepEqual(res.Order, []string{"a", "b", "app"}) {
		t.Fatalf("%v %v", err, res.Order)
	}
}

func TestPullingInAnEditorPullsItsGUI(t *testing.T) {
	res, err := fixture(t).Resolve([]string{"editor"})
	if err != nil || !strings.Contains(strings.Join(res.Order, ","), "gui") {
		t.Fatalf("%v %v", err, res.Order)
	}
}

func TestOrderIsAStableTopologicalSort(t *testing.T) {
	tr := tree(t,
		Node{ID: "a", Depends: []string{"c"}},
		Node{ID: "b"},
		Node{ID: "c"},
	)
	res, err := tr.Resolve([]string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"c", "a", "b"}; !reflect.DeepEqual(res.Order, want) {
		t.Fatalf("got %v want %v", res.Order, want)
	}
}

func TestRequiredIsAlwaysIncluded(t *testing.T) {
	res, err := fixture(t).Resolve([]string{"tui"})
	if err != nil || !res.Chosen["tf"] {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestConflict(t *testing.T) {
	tr := tree(t,
		Node{ID: "a", Conflicts: []string{"b"}},
		Node{ID: "b"},
	)
	if _, err := tr.Resolve([]string{"a", "b"}); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("want a conflict, got %v", err)
	}
	if _, err := tr.Resolve([]string{"a"}); err != nil {
		t.Fatal(err)
	}
}

func TestUnavailableExplicitAndAsDependency(t *testing.T) {
	tr := tree(t,
		Node{ID: "gui", Unavailable: "needs a graphical session"},
		Node{ID: "editor", Depends: []string{"gui"}},
	)
	if _, err := tr.Resolve([]string{"gui"}); err == nil || !strings.Contains(err.Error(), "graphical") {
		t.Fatalf("got %v", err)
	}
	if _, err := tr.Resolve([]string{"editor"}); err == nil || !strings.Contains(err.Error(), "editor needs gui") {
		t.Fatalf("got %v", err)
	}
}

func TestGroupSkipsUnavailableMembers(t *testing.T) {
	tr := tree(t,
		Node{ID: "g", Group: true},
		Node{ID: "x", Parent: "g"},
		Node{ID: "y", Parent: "g", Unavailable: "no"},
	)
	res, err := tr.Resolve([]string{"g"})
	if err != nil || !reflect.DeepEqual(res.Order, []string{"x"}) {
		t.Fatalf("%v %v", err, res.Order)
	}
}

func TestDependsAnyUsesSatisfiedOrFirstAvailable(t *testing.T) {
	tr := tree(t,
		Node{ID: "app", DependsAny: []string{"jre17", "jre21"}},
		Node{ID: "jre17", Unavailable: "not for this distro"},
		Node{ID: "jre21"},
	)
	res, err := tr.Resolve([]string{"app"})
	if err != nil || !reflect.DeepEqual(res.Order, []string{"jre21", "app"}) {
		t.Fatalf("%v %v", err, res.Order)
	}
	res, err = tr.Resolve([]string{"app", "jre21"})
	if err != nil || len(res.Order) != 2 {
		t.Fatalf("%v %v", err, res.Order)
	}
}

func TestCycle(t *testing.T) {
	tr := tree(t,
		Node{ID: "a", Depends: []string{"b"}},
		Node{ID: "b", Depends: []string{"a"}},
	)
	if _, err := tr.Resolve([]string{"a"}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("got %v", err)
	}
}

func TestStructureErrors(t *testing.T) {
	cases := map[string][]Node{
		"unknown parent": {{ID: "a", Parent: "zz"}},
		"not a group":    {{ID: "a"}, {ID: "b", Parent: "a"}},
		"unknown ref":    {{ID: "a", Depends: []string{"zz"}}},
		"duplicate":      {{ID: "a"}, {ID: "a"}},
	}
	for name, nodes := range cases {
		if _, err := New(nodes); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestDefaultsAndGroupState(t *testing.T) {
	tr := fixture(t)
	if got, want := tr.Defaults(), []string{"gui", "tui", "tf", "help"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	checked, partial := tr.GroupState("libs", map[string]bool{"tf": true})
	if checked || !partial {
		t.Fatalf("checked=%v partial=%v", checked, partial)
	}
	checked, partial = tr.GroupState("libs", map[string]bool{"tf": true, "help": true, "editor": true})
	if !checked || partial {
		t.Fatalf("checked=%v partial=%v", checked, partial)
	}
}

func TestUnknownWanted(t *testing.T) {
	if _, err := fixture(t).Resolve([]string{"nope"}); err == nil {
		t.Fatal("want an error")
	}
}
