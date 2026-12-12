package lifecycle

import (
	"context"

	"github.com/waypointmu/lsinst/internal/model"
)

func contextBackground() context.Context { return context.Background() }

type ComponentInfo struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Parent      string   `json:"parent,omitempty"`
	Group       bool     `json:"group,omitempty"`
	Default     bool     `json:"default"`
	Required    bool     `json:"required"`
	RequiresGUI bool     `json:"requires_gui,omitempty"`
	Depends     []string `json:"depends,omitempty"`
	DependsAny  []string `json:"depends_any,omitempty"`
	Conflicts   []string `json:"conflicts,omitempty"`
	Size        int64    `json:"size,omitempty"`
	Bundled     bool     `json:"bundled,omitempty"`
	Unavailable string   `json:"unavailable,omitempty"`
}

type ChoiceInfo struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type OptionInfo struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	Type        string       `json:"type"`
	Default     string       `json:"default"`
	Choices     []ChoiceInfo `json:"choices,omitempty"`
	Hidden      bool         `json:"hidden,omitempty"`
}

type UIInfo struct {
	Title      string `json:"title,omitempty"`
	Subtitle   string `json:"subtitle,omitempty"`
	Icon       string `json:"icon,omitempty"`
	Logo       string `json:"logo,omitempty"`
	Accent     string `json:"accent,omitempty"`
	Background string `json:"background,omitempty"`
	Welcome    string `json:"welcome,omitempty"`
	Finished   string `json:"finished,omitempty"`
	License    string `json:"license,omitempty"`
}

type LaunchInfo struct {
	Label   string   `json:"label"`
	Argv    []string `json:"argv"`
	Default bool     `json:"default"`
}

type Description struct {
	App        string            `json:"app"`
	Name       string            `json:"name"`
	Version    string            `json:"version"`
	License    string            `json:"license,omitempty"`
	Homepage   string            `json:"homepage,omitempty"`
	Summary    string            `json:"summary,omitempty"`
	Scope      string            `json:"scope"`
	Layout     string            `json:"layout"`
	Prefix     string            `json:"prefix"`
	Paths      map[string]string `json:"paths,omitempty"`
	GUI        bool              `json:"gui"`
	UI         UIInfo            `json:"ui"`
	Launch     *LaunchInfo       `json:"launch,omitempty"`
	Options    []OptionInfo      `json:"options,omitempty"`
	Components []ComponentInfo   `json:"components"`
	Defaults   []string          `json:"defaults"`
	// Pages are the wizard steps, in order: welcome, license, components, location, options, review, progress, finish.
	Pages []string `json:"pages"`
}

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
		d.Launch = &LaunchInfo{Label: l.Label, Argv: l.Argv, Default: l.Default}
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
