// Package wizard holds the state shared by every front end: what the user has
// answered so far, and the engine that answers questions about it. The graphical
// session, the terminal UI, the plain prompts and unattended runs all use it, so
// they offer the same choices and produce the same install.
package wizard

import (
	"context"
	"sort"
	"strings"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/record"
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
}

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
	return e.Describe()
}

type Preview struct {
	Order  []string            `json:"order"`
	Chosen []string            `json:"chosen"`
	Locked map[string][]string `json:"locked,omitempty"`
	// Needed lists, for every component in the install, the components that need it.
	Needed map[string][]string `json:"needed,omitempty"`
	Error  string              `json:"error,omitempty"`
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

// Args renders the answers as the command-line flags for an unattended run,
// which is also how an elevated process is started.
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
