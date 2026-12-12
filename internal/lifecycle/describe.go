package lifecycle

import (
	"context"

	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/uistate"
)

// The description types live in uistate so front ends can use them without the engine.
type (
	ComponentInfo = uistate.ComponentInfo
	ChoiceInfo    = uistate.ChoiceInfo
	OptionInfo    = uistate.OptionInfo
	UIInfo        = uistate.UIInfo
	LaunchInfo    = uistate.LaunchInfo
	Description   = uistate.Description
)

func contextBackground() context.Context { return context.Background() }

// Describe is what a front end needs to draw the wizard.
func (e *Engine) Describe() (Description, error) {
	lay, err := e.resolveLayout()
	if err != nil {
		return Description{}, err
	}
	p := e.Script.Product
	d := Description{
		App: p.Meta.ID, Name: p.Meta.Name, Version: p.Meta.Version,
		License: p.Meta.License, Homepage: p.Meta.Homepage, Summary: p.Meta.Summary,
		Scope: string(e.Opt.Scope), Layout: string(lay.Kind), Prefix: lay.Prefix, Paths: paths(lay), GUI: e.Opt.GUI,
		UI: UIInfo{
			Title: p.UI.Title, Subtitle: p.UI.Subtitle, Icon: p.UI.Icon, Logo: p.UI.Logo,
			Accent: p.UI.Accent, Background: p.UI.Background, Welcome: p.UI.Welcome,
			Finished: p.UI.Finished, License: p.UI.License,
		},
		Defaults: e.Tree.Defaults(),
	}
	d.Pages = e.pages()
	if l := p.Launch; l != nil {
		d.Launch = &LaunchInfo{Label: l.Label, Argv: l.Argv, Component: l.Component, Default: l.Default}
	}
	for _, o := range p.Options {
		ok, _, err := e.Script.EvalWhen(contextBackground(), "option:"+o.ID, e.evalContext())
		if err != nil {
			return d, err
		}
		oi := OptionInfo{ID: o.ID, Label: o.Label, Description: o.Description, Type: o.Type, Default: o.Default, Hidden: !ok}
		for _, c := range o.Choices {
			oi.Choices = append(oi.Choices, ChoiceInfo{Value: c.Value, Label: c.Label})
		}
		d.Options = append(d.Options, oi)
	}
	for _, c := range p.Components {
		d.Components = append(d.Components, componentInfo(c, e.Unavailable[c.ID]))
	}
	return d, nil
}

func componentInfo(c model.Component, unavailable string) ComponentInfo {
	return ComponentInfo{
		ID: c.ID, Title: c.Title, Description: c.Description, Parent: c.Parent, Group: c.Group,
		Default: c.Default, Required: c.Required, RequiresGUI: c.RequiresGUI,
		Depends: c.Depends, DependsAny: c.DependsAny, Conflicts: c.Conflicts,
		Size: c.Size, Bundled: c.Bundled != nil || c.Source.Provider == "local",
		Unavailable: unavailable,
	}
}

// pages turns the script's page list into the steps front ends show. The script
// names pages; "scope" and "directory" are one location step, and steps with
// nothing to ask (no license, no visible options) are dropped.
func (e *Engine) pages() []string {
	listed := e.Script.Product.Pages
	if len(listed) == 0 {
		listed = []string{"welcome", "components", "scope", "directory", "options", "review", "progress", "finish"}
	}
	hasOptions := false
	for _, o := range e.Script.Product.Options {
		if ok, _, _ := e.Script.EvalWhen(contextBackground(), "option:"+o.ID, e.evalContext()); ok {
			hasOptions = true
		}
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, p := range listed {
		switch p {
		case "scope", "directory", "location":
			add("location")
		case "license":
			if e.Script.Product.UI.License != "" {
				add("license")
			}
		case "options":
			if hasOptions {
				add("options")
			}
		case "welcome", "components", "review", "progress", "finish":
			add(p)
		}
	}
	return out
}
