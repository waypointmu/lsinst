package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/resolve"
)

func (e *Engine) evalContext() lua.Context {
	return lua.Context{
		Mode:     "inspect",
		Scope:    e.Opt.Scope,
		Version:  e.Script.Product.Meta.Version,
		Channel:  e.Opt.Channel,
		GUI:      e.Opt.GUI,
		Distro:   e.Env.Distro,
		Arch:     e.Env.Arch,
		Offline:  e.Opt.Offline,
		Options:  e.Opt.Opts,
		Shell:    e.Env.Shell,
		Selected: e.selectedIDs(),
	}
}

// selectedIDs is the install as chosen so far: the requested components (or the
// defaults), with what they depend on.
func (e *Engine) selectedIDs() map[string]bool {
	out := map[string]bool{}
	if e.Tree == nil {
		return out
	}
	want := e.Opt.Components
	if len(want) == 0 {
		want = e.Tree.Defaults()
	}
	if res, err := e.Tree.Resolve(want); err == nil || len(res.Order) > 0 {
		for _, id := range res.Order {
			out[id] = true
		}
	}
	return out
}

// buildCatalog expands generated components and works out which components can
// be installed here, and why not when they cannot.
func (e *Engine) buildCatalog(ctx context.Context) error {
	if err := e.Script.Expand(ctx, e.evalContext()); err != nil {
		return err
	}
	e.Unavailable = map[string]string{}
	var nodes []resolve.Node
	for _, c := range e.Script.Product.Components {
		reason := ""
		switch {
		case c.Group:
		case c.RequiresGUI && !e.Opt.GUI:
			reason = "needs a graphical session"
		case !scopeAllowed(c.Scopes, e.Opt.Scope):
			reason = fmt.Sprintf("not available for a %s install", e.Opt.Scope)
		default:
			ok, why, err := e.Script.EvalWhen(ctx, c.ID, e.evalContext())
			if err != nil {
				return err
			}
			if !ok {
				reason = why
				if reason == "" {
					reason = "not available on this system"
				}
			}
		}
		if reason != "" {
			e.Unavailable[c.ID] = reason
		}
		nodes = append(nodes, resolve.Node{
			ID: c.ID, Parent: c.Parent, Depends: c.Depends, DependsAny: c.DependsAny,
			Conflicts: c.Conflicts, Required: c.Required, Default: c.Default,
			Group: c.Group, Unavailable: reason,
		})
	}
	tree, err := resolve.New(nodes)
	if err != nil {
		return fmt.Errorf("lifecycle: %w", err)
	}
	e.Tree = tree
	return nil
}

func scopeAllowed(scopes []string, scope record.Scope) bool {
	if len(scopes) == 0 || scope == "" {
		return true
	}
	for _, s := range scopes {
		if s == string(scope) {
			return true
		}
	}
	return false
}

// Preview resolves a choice without changing the engine's selection.
func (e *Engine) Preview(want []string) (resolve.Result, error) {
	return e.Tree.Resolve(want)
}

// Select fixes the components to install. With no explicit list it uses the
// script's defaults; exclude removes components nothing else needs.
func (e *Engine) Select(want, exclude []string) error {
	if len(want) == 0 {
		want = e.Tree.Defaults()
		if len(want) == 0 {
			for _, c := range e.Script.Product.Components {
				if !c.Group && e.Unavailable[c.ID] == "" {
					want = append(want, c.ID)
				}
			}
		}
	}
	if len(exclude) > 0 {
		drop := map[string]bool{}
		for _, id := range exclude {
			if _, ok := e.Tree.Node(id); !ok {
				return fmt.Errorf("lifecycle: unknown component %q", id)
			}
			for _, leaf := range e.Tree.Leaves(id) {
				drop[leaf] = true
			}
		}
		var kept []string
		for _, id := range want {
			for _, leaf := range e.Tree.Leaves(id) {
				if !drop[leaf] {
					kept = append(kept, leaf)
				}
			}
		}
		want = kept
	}
	res, err := e.Tree.Resolve(want)
	if err != nil {
		return fmt.Errorf("lifecycle: %w", err)
	}
	if len(res.Order) == 0 {
		return errors.New("lifecycle: no components selected")
	}
	e.Selection = res
	e.components = e.components[:0]
	for _, id := range res.Order {
		c, _ := e.componentByID(id)
		e.components = append(e.components, c)
	}
	e.component = e.components[0]
	return nil
}
