// Package resolve turns a user's choices into an ordered install selection.
// It is pure: every front end (graphical, terminal, plain, unattended) calls it
// so they cannot disagree about dependencies.
package resolve

import (
	"fmt"
	"sort"
	"strings"
)

type Node struct {
	ID         string
	Parent     string
	Depends    []string
	DependsAny []string
	Conflicts  []string
	Required   bool
	Default    bool
	Group      bool
	// Unavailable is a reason the node cannot be installed here; empty means available.
	Unavailable string
}

type Result struct {
	// Order lists the installable (non-group) components, dependencies first.
	Order []string
	// Chosen is the part of the selection the user (or a default) asked for.
	Chosen map[string]bool
	// Needed maps a component to the components that pulled it in.
	Needed map[string][]string
}

// Locked reports whether id is in the result only because another component needs it.
func (r Result) Locked(id string) bool {
	return !r.Chosen[id] && len(r.Needed[id]) > 0
}

type Tree struct {
	nodes    []Node
	index    map[string]int
	children map[string][]string
}

func New(nodes []Node) (*Tree, error) {
	t := &Tree{nodes: nodes, index: map[string]int{}, children: map[string][]string{}}
	for i, n := range nodes {
		if n.ID == "" {
			return nil, fmt.Errorf("resolve: a component has no id")
		}
		if _, dup := t.index[n.ID]; dup {
			return nil, fmt.Errorf("resolve: duplicate component %q", n.ID)
		}
		t.index[n.ID] = i
	}
	for _, n := range nodes {
		if n.Parent != "" {
			p, ok := t.index[n.Parent]
			if !ok {
				return nil, fmt.Errorf("resolve: %s has unknown parent %q", n.ID, n.Parent)
			}
			if !nodes[p].Group {
				return nil, fmt.Errorf("resolve: parent %q of %s is not a group", n.Parent, n.ID)
			}
			t.children[n.Parent] = append(t.children[n.Parent], n.ID)
		}
		for _, d := range append(append([]string{}, n.Depends...), append(n.DependsAny, n.Conflicts...)...) {
			if _, ok := t.index[d]; !ok {
				return nil, fmt.Errorf("resolve: %s refers to unknown component %q", n.ID, d)
			}
		}
	}
	for _, n := range nodes {
		seen := map[string]bool{}
		for p := n.Parent; p != ""; p = nodes[t.index[p]].Parent {
			if seen[p] {
				return nil, fmt.Errorf("resolve: parent cycle at %q", p)
			}
			seen[p] = true
		}
	}
	return t, nil
}

func (t *Tree) Node(id string) (Node, bool) {
	i, ok := t.index[id]
	if !ok {
		return Node{}, false
	}
	return t.nodes[i], true
}

func (t *Tree) Children(id string) []string { return t.children[id] }

// Leaves expands a group to its installable descendants; any other id is itself.
func (t *Tree) Leaves(id string) []string {
	n := t.nodes[t.index[id]]
	if !n.Group {
		return []string{id}
	}
	var out []string
	for _, c := range t.children[id] {
		out = append(out, t.Leaves(c)...)
	}
	return out
}

// Defaults is the selection a fresh wizard starts with.
func (t *Tree) Defaults() []string {
	var out []string
	for _, n := range t.nodes {
		if n.Group || n.Unavailable != "" {
			continue
		}
		if n.Default || n.Required {
			out = append(out, n.ID)
		}
	}
	return out
}

// Resolve expands want (components or groups) into everything that must be installed.
// A group stands for its available members.
func (t *Tree) Resolve(want []string) (Result, error) {
	res := Result{Chosen: map[string]bool{}, Needed: map[string][]string{}}
	in := map[string]bool{}
	var queue []string

	add := func(id, by string) error {
		n := t.nodes[t.index[id]]
		if n.Unavailable != "" {
			if by == "" {
				return fmt.Errorf("%s is not available: %s", id, n.Unavailable)
			}
			return fmt.Errorf("%s needs %s, which is not available: %s", by, id, n.Unavailable)
		}
		if by != "" {
			res.Needed[id] = appendUnique(res.Needed[id], by)
		}
		if !in[id] {
			in[id] = true
			queue = append(queue, id)
		}
		return nil
	}

	for _, id := range want {
		if _, ok := t.index[id]; !ok {
			return res, fmt.Errorf("unknown component %q", id)
		}
		for _, leaf := range t.Leaves(id) {
			if t.nodes[t.index[leaf]].Unavailable != "" && t.nodes[t.index[id]].Group {
				continue
			}
			if err := add(leaf, ""); err != nil {
				return res, err
			}
			res.Chosen[leaf] = true
		}
	}
	for _, n := range t.nodes {
		if n.Required && !n.Group && n.Unavailable == "" {
			if err := add(n.ID, ""); err != nil {
				return res, err
			}
			res.Chosen[n.ID] = true
		}
	}

	for changed := true; changed; {
		changed = false
		for i := 0; i < len(queue); i++ {
			n := t.nodes[t.index[queue[i]]]
			before := len(queue)
			for _, d := range n.Depends {
				for _, leaf := range t.Leaves(d) {
					if err := add(leaf, n.ID); err != nil {
						return res, err
					}
				}
			}
			if len(n.DependsAny) > 0 {
				satisfied := false
				for _, d := range n.DependsAny {
					if in[d] {
						satisfied = true
						res.Needed[d] = appendUnique(res.Needed[d], n.ID)
					}
				}
				if !satisfied {
					picked := false
					for _, d := range n.DependsAny {
						if t.nodes[t.index[d]].Unavailable == "" {
							if err := add(d, n.ID); err != nil {
								return res, err
							}
							picked = true
							break
						}
					}
					if !picked {
						return res, fmt.Errorf("%s needs one of %s, and none is available", n.ID, strings.Join(n.DependsAny, ", "))
					}
				}
			}
			if len(queue) != before {
				changed = true
			}
		}
	}

	for _, id := range queue {
		for _, c := range t.nodes[t.index[id]].Conflicts {
			if in[c] {
				return res, fmt.Errorf("%s conflicts with %s", id, c)
			}
		}
	}

	order, err := t.order(queue, in)
	if err != nil {
		return res, err
	}
	res.Order = order
	return res, nil
}

func (t *Tree) order(ids []string, in map[string]bool) ([]string, error) {
	sort.SliceStable(ids, func(a, b int) bool { return t.index[ids[a]] < t.index[ids[b]] })
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var out []string
	var visit func(id string) error
	visit = func(id string) error {
		switch state[id] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("dependency cycle at %s", id)
		}
		state[id] = visiting
		n := t.nodes[t.index[id]]
		deps := append([]string{}, n.Depends...)
		deps = append(deps, n.DependsAny...)
		for _, d := range deps {
			for _, leaf := range t.Leaves(d) {
				if in[leaf] {
					if err := visit(leaf); err != nil {
						return err
					}
				}
			}
		}
		state[id] = done
		out = append(out, id)
		return nil
	}
	for _, id := range ids {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GroupState summarises a group for a tri-state checkbox: all, some, or none of its
// available members are in the selection.
func (t *Tree) GroupState(id string, selected map[string]bool) (checked, partial bool) {
	total, on := 0, 0
	for _, leaf := range t.Leaves(id) {
		if t.nodes[t.index[leaf]].Unavailable != "" {
			continue
		}
		total++
		if selected[leaf] {
			on++
		}
	}
	return total > 0 && on == total, on > 0 && on < total
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// InstallSet is the set of component ids in the result.
func (r Result) InstallSet() map[string]bool {
	out := make(map[string]bool, len(r.Order))
	for _, id := range r.Order {
		out[id] = true
	}
	return out
}
