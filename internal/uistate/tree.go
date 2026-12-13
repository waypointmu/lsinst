package uistate

import (
	"sort"
	"strings"
)

// Previewer answers "what would installing these involve?". The terminal UI asks
// the engine directly; the graphical UI asks the session process.
type Previewer func(want []string) (Preview, error)

type Row struct {
	Info   ComponentInfo
	Indent int
}

// Tree is the component page: a tree of choices with dependency-aware toggling,
// the same in every front end.
type Tree struct {
	D         Description
	Preview   Previewer
	Collapsed map[string]bool
	Chosen    map[string]bool
	Rows      []Row
	Current   Preview
	Status    string
}

func NewTree(d Description, initial []string, p Previewer) *Tree {
	t := &Tree{D: d, Preview: p, Collapsed: map[string]bool{}, Chosen: map[string]bool{}}
	if len(initial) == 0 {
		initial = d.Defaults
	}
	for _, id := range initial {
		t.Chosen[id] = true
	}
	t.Rebuild()
	return t
}

// SetWanted makes these the chosen components (those not available are dropped), for choices that come from what
// was installed before.
func (t *Tree) SetWanted(ids []string) {
	t.Chosen = map[string]bool{}
	for _, id := range ids {
		if t.Available(id) {
			t.Chosen[id] = true
		}
	}
	t.Rebuild()
}

// Reset swaps in a new description (the scope changed), dropping choices that are
// no longer available.
func (t *Tree) Reset(d Description) {
	t.D = d
	for id := range t.Chosen {
		if !t.Available(id) {
			delete(t.Chosen, id)
		}
	}
	t.Rebuild()
}

func (t *Tree) Rebuild() {
	t.Rows = t.Rows[:0]
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, c := range t.D.Components {
			if c.Parent != parent {
				continue
			}
			t.Rows = append(t.Rows, Row{c, depth})
			if c.Group && !t.Collapsed[c.ID] {
				walk(c.ID, depth+1)
			}
		}
	}
	walk("", 0)
	if t.Preview != nil {
		if p, err := t.Preview(t.Wanted()); err == nil {
			t.Current = p
		}
	}
}

func (t *Tree) Wanted() []string {
	var out []string
	for id, v := range t.Chosen {
		if v {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Installed is everything that would be installed: chosen plus pulled in.
func (t *Tree) Installed() map[string]bool {
	in := map[string]bool{}
	for _, id := range t.Current.Order {
		in[id] = true
	}
	return in
}

func (t *Tree) Available(id string) bool {
	for _, c := range t.D.Components {
		if c.ID == id {
			return c.Unavailable == ""
		}
	}
	return false
}

func (t *Tree) Leaves(c ComponentInfo) []string {
	if !c.Group {
		return []string{c.ID}
	}
	var out []string
	for _, o := range t.D.Components {
		if o.Parent == c.ID {
			out = append(out, t.Leaves(o)...)
		}
	}
	return out
}

// State is the check state of a row: 0 off, 1 partly, 2 on.
func (t *Tree) State(c ComponentInfo) int {
	in := t.Installed()
	if !c.Group {
		if in[c.ID] {
			return 2
		}
		return 0
	}
	on, total := 0, 0
	for _, id := range t.Leaves(c) {
		if t.Available(id) {
			total++
			if in[id] {
				on++
			}
		}
	}
	switch {
	case total > 0 && on == total:
		return 2
	case on > 0:
		return 1
	}
	return 0
}

// Note explains why a row cannot be changed, or what it is needed by.
func (t *Tree) Note(c ComponentInfo) string {
	switch {
	case c.Unavailable != "":
		return c.Unavailable
	case c.Group:
		return ""
	case len(t.Current.Locked[c.ID]) > 0:
		return "needed by " + t.Titles(t.Current.Locked[c.ID])
	case c.Required && t.Installed()[c.ID]:
		return "required"
	}
	return ""
}

// Titles joins the titles of the given component ids.
func (t *Tree) Titles(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = t.title(id)
	}
	return strings.Join(out, ", ")
}

// dependents is everything in the install that needs id, directly or not, or the
// reason it cannot be removed (a required component needs it).
func (t *Tree) dependents(id string) (map[string]bool, string) {
	out := map[string]bool{}
	var walk func(string) string
	walk = func(x string) string {
		for _, by := range t.Current.Needed[x] {
			if out[by] {
				continue
			}
			if c, ok := t.info(by); ok && c.Required {
				return t.title(x) + " is needed by " + c.Title + ", which is required"
			}
			out[by] = true
			if why := walk(by); why != "" {
				return why
			}
		}
		return ""
	}
	return out, walk(id)
}

func (t *Tree) info(id string) (ComponentInfo, bool) {
	for _, c := range t.D.Components {
		if c.ID == id {
			return c, true
		}
	}
	return ComponentInfo{}, false
}

// Toggle flips the row at index i. Ticking pulls in what the row needs. Unticking
// also unticks whatever needs it (and says so in Status), unless a required
// component does. It refuses when the row is unavailable or would conflict.
func (t *Tree) Toggle(i int) {
	if i < 0 || i >= len(t.Rows) {
		return
	}
	c := t.Rows[i].Info
	t.Status = ""
	if c.Unavailable != "" {
		t.Status = c.Title + " is not available: " + c.Unavailable
		return
	}
	in := t.Installed()
	var leaves []string
	for _, id := range t.Leaves(c) {
		if t.Available(id) {
			leaves = append(leaves, id)
		}
	}
	allOn := len(leaves) > 0
	for _, id := range leaves {
		if !in[id] {
			allOn = false
		}
	}
	old := map[string]bool{}
	for k, v := range t.Chosen {
		old[k] = v
	}
	removed := map[string]bool{}
	for _, id := range leaves {
		if !allOn {
			t.Chosen[id] = true
			continue
		}
		if ci, ok := t.info(id); ok && ci.Required {
			t.Status = ci.Title + " is required"
			continue
		}
		deps, why := t.dependents(id)
		if why != "" {
			t.Status = why
			continue
		}
		delete(t.Chosen, id)
		for d := range deps {
			delete(t.Chosen, d)
			removed[d] = true
		}
	}
	t.Rebuild()
	if t.Current.Error != "" {
		t.Status = t.Current.Error
		t.Chosen = old
		t.Rebuild()
		return
	}
	var also []string
	for d := range removed {
		if !t.Installed()[d] {
			also = append(also, d)
		}
	}
	sort.Strings(also)
	if len(also) > 0 {
		t.Status = "Also removed " + t.Titles(also) + ", which needs " + c.Title + "."
	}
}

func (t *Tree) title(id string) string {
	for _, c := range t.D.Components {
		if c.ID == id {
			return c.Title
		}
	}
	return id
}

func (t *Tree) SetAll(on bool) {
	t.Chosen = map[string]bool{}
	if on {
		for _, c := range t.D.Components {
			if !c.Group && c.Unavailable == "" {
				t.Chosen[c.ID] = true
			}
		}
	}
	t.Status = ""
	t.Rebuild()
}

func (t *Tree) SetDefaults() {
	t.Chosen = map[string]bool{}
	for _, id := range t.D.Defaults {
		t.Chosen[id] = true
	}
	t.Status = ""
	t.Rebuild()
}

func (t *Tree) Fold(i int, collapse bool) {
	if i < 0 || i >= len(t.Rows) || !t.Rows[i].Info.Group {
		return
	}
	t.Collapsed[t.Rows[i].Info.ID] = collapse
	t.Rebuild()
}

// Ready reports whether the selection can be installed, else why not.
func (t *Tree) Ready() (bool, string) {
	if t.Current.Error != "" {
		return false, t.Current.Error
	}
	if len(t.Current.Order) == 0 {
		return false, "Choose at least one component."
	}
	return true, ""
}

// LaunchOffered reports whether the finish page should offer to start the program:
// the script asked for it, and what it starts is part of this install.
func (t *Tree) LaunchOffered() bool {
	l := t.D.Launch
	return l != nil && (l.Component == "" || t.Installed()[l.Component])
}
