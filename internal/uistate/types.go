// Package uistate is the state every front end shares: the description of a
// wizard, the answers given so far, and the component selection tree. It has no
// dependencies on the installer engine, so the graphical front end can use it.
package uistate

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
	Label     string   `json:"label"`
	Argv      []string `json:"argv"`
	Component string   `json:"component,omitempty"`
	Default   bool     `json:"default"`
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
	// When the app is already installed the first one is "maintenance" (in place of "welcome"): what to do with it.
	Pages []string `json:"pages"`
	// Installed is set when this app is already installed (for this person or for everyone).
	Installed *InstalledInfo `json:"installed,omitempty"`
}
