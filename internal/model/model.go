package model

import "github.com/waypointmu/lsinst/internal/layout"

type Meta struct {
	ID           string
	Short        string
	Name         string
	Version      string
	License      string
	Homepage     string
	Summary      string
	Capabilities map[string]bool
	Platforms    []string
	// Source is the default for where components come from: auto, bundled, fetch, or ask.
	Source string
	// Channel is the release channel used when none is given (stable when empty).
	Channel string
}

type Layout struct {
	Kind   layout.Kind
	Home   string
	Prefix string
	// GlobalPrefix is the install folder of a machine-wide install, for the windows layout.
	GlobalPrefix string
	Bin          string
	Lib          string
	Data         string
	Config       string
	State        string
	Cache        string
	Opt          string
}

type Asset struct {
	Key  string
	Path string
	Mode string
}

type Source struct {
	Provider  string
	Repo      string
	Path      string
	URL       string
	Asset     string
	Checksums string
	Version   string
	Channels  map[string]string
}

type Payload struct {
	Kind string
}

type BinaryAction struct {
	From string
	To   string
}

type FileAction struct {
	From string
	To   string
	Mode string
}

type DesktopAction struct {
	File string
	Icon string
}

type IconAction struct {
	Sizes []string
}

type PathAction struct {
	Dirs   []string
	Target string
}

type ServiceAction struct {
	User   string
	System string
}

type Install struct {
	Binary     *BinaryAction
	Files      []FileAction
	Man        []string
	Completion map[string]string
	Desktop    *DesktopAction
	Icon       *IconAction
	Path       *PathAction
	Service    *ServiceAction
	Env        map[string]string
}

type Requires struct {
	Commands []string
	Libs     []string
	Packages map[string][]string
}

type Update struct {
	Policy string
}

type Component struct {
	ID          string
	Title       string
	Description string
	Parent      string
	// Group marks a node that only organises others; it installs nothing itself.
	Group       bool
	Default     bool
	Required    bool
	RequiresGUI bool
	Depends     []string
	DependsAny  []string
	Conflicts   []string
	Scopes      []string
	// Size is an estimate in bytes shown in the wizard; 0 when unknown.
	Size int64
	// Source is where the component is fetched from; Bundled is an optional copy
	// carried inside the installer.
	Source   Source
	Bundled  *Source
	Payload  Payload
	Install  Install
	Requires Requires
	Update   Update
}

type Choice struct {
	Value string
	Label string
}

type Option struct {
	ID          string
	Label       string
	Description string
	// Type is bool, choice, or string.
	Type    string
	Default string
	Choices []Choice
}

type UI struct {
	Title      string
	Subtitle   string
	Icon       string
	Logo       string
	Accent     string
	Background string
	Welcome    string
	Finished   string
	License    string
}

type Launch struct {
	Label string
	Argv  []string
	// Component limits the offer to installs that include it.
	Component string
	Default   bool
}

type Tool struct {
	ID   string
	Path string
}

type PipelineStep struct {
	Argv    []string
	Workdir string
	Env     map[string]string
}

type Pipeline struct {
	Steps   []PipelineStep
	Outputs []string
}

type Product struct {
	Meta       Meta
	Layout     Layout
	Assets     []Asset
	Components []Component
	Options    []Option
	UI         UI
	Launch     *Launch
	Tools      []Tool
	Pages      []string
	Pipeline   Pipeline
}
