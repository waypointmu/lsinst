// Package wizard holds the state shared by every front end: what the user has
// answered so far, and the engine that answers questions about it. The graphical
// session, the terminal UI, the plain prompts and unattended runs all use it, so
// they offer the same choices and produce the same install.
package wizard

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/record"
	"github.com/waypointmu/lsinst/internal/uistate"
)

type (
	Answers = uistate.Answers
	Preview = uistate.Preview
)

type Session struct {
	Script *lua.Script
	Base   lifecycle.Options
}

func New(script *lua.Script, base lifecycle.Options) *Session {
	return &Session{Script: script, Base: base}
}

// Options merges the answers into the base options.
func (s *Session) Options(a Answers) lifecycle.Options {
	o := s.Base
	if a.Scope != "" {
		o.Scope = record.Scope(a.Scope)
	}
	if o.Scope == "" {
		o.Scope = record.ScopeUser
	}
	if a.Prefix != "" {
		o.Prefix = a.Prefix
	}
	if a.Source != "" {
		o.SourceMode = a.Source
	}
	o.Components, o.Exclude = a.Components, a.Exclude
	o.Opts = a.Options
	if a.AddPath != nil {
		o.AddPath, o.NoAddPath = *a.AddPath, !*a.AddPath
	}
	return o
}

// Engine builds an engine for the answers. It does not choose components.
func (s *Session) Engine(a Answers) (*lifecycle.Engine, error) {
	o := s.Options(a)
	o.Lazy = true
	return lifecycle.New(s.Script, o)
}

func (s *Session) Describe(a Answers) (lifecycle.Description, error) {
	e, err := s.Engine(a)
	if err != nil {
		return lifecycle.Description{}, err
	}
	d, err := e.Describe()
	if err != nil {
		return d, err
	}
	if d.Installed = s.Installed(); d.Installed != nil {
		d.Pages = withMaintenance(d.Pages)
	}
	return d, nil
}

// Installed is the install of this app that is already there, or nil.
func (s *Session) Installed() *uistate.InstalledInfo {
	p := s.Script.Product
	return lifecycle.FindInstalled(p.Meta.ID, p.Meta.Version, s.Base)
}

// withMaintenance puts the maintenance page where the welcome page is (or first): what to do about an install that
// is already there comes before any question about a new one.
func withMaintenance(pages []string) []string {
	out := make([]string, 0, len(pages)+1)
	done := false
	for _, p := range pages {
		if p == "welcome" || p == "maintenance" {
			if !done {
				out = append(out, "maintenance")
				done = true
			}
			continue
		}
		out = append(out, p)
	}
	if !done {
		out = append([]string{"maintenance"}, out...)
	}
	return out
}

// Choose applies an action chosen on the maintenance page: the answers start from what was chosen at install, and
// the action is kept so the rest of the wizard (and the process that runs it) knows what is being done.
func (s *Session) Choose(a Answers, action string) (Answers, error) {
	info := s.Installed()
	if info == nil {
		return a, errors.New("nothing is installed")
	}
	if info.Locked != "" {
		return a, errors.New(info.Locked)
	}
	a.Action = action
	switch action {
	case uistate.ActionUpdate, uistate.ActionReinstall, uistate.ActionChange:
		probe := a // described for the install's own scope, so what is unavailable here is judged as it will be
		if probe.Scope == "" {
			probe.Scope = info.Scope
		}
		d, err := s.Describe(probe)
		if err != nil {
			return a, err
		}
		a = info.Preload(a, d)
	case uistate.ActionUninstall:
		a.Scope = info.Scope
	default:
		return a, fmt.Errorf("unknown action %q", action)
	}
	return a, nil
}

// Preview says what installing the chosen components would involve: the order,
// and which extra components are pulled in and by what.
func (s *Session) Preview(a Answers, want []string) (Preview, error) {
	e, err := s.Engine(a)
	if err != nil {
		return Preview{}, err
	}
	res, rerr := e.Preview(want)
	p := Preview{Order: res.Order, Locked: map[string][]string{}, Needed: res.Needed}
	for id := range res.Chosen {
		p.Chosen = append(p.Chosen, id)
	}
	sort.Strings(p.Chosen)
	for id, by := range res.Needed {
		if res.Locked(id) {
			p.Locked[id] = by
		}
	}
	if rerr != nil {
		p.Error = rerr.Error()
	}
	return p, nil
}

// Install runs the install for the answers, reporting through f.
func (s *Session) Install(ctx context.Context, a Answers, f front.Front) error {
	o := s.Options(a)
	o.Front = f
	e, err := lifecycle.New(s.Script, o)
	if err != nil {
		return err
	}
	return e.Install(ctx)
}
