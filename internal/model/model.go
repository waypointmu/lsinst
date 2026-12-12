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
}

type Layout struct {
	Kind   layout.Kind
	Home   string
	Prefix string
	Bin    string
	Lib    string
	Data   string
	Config string
	State  string
	Cache  string
	Opt    string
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
	ID                 string
	Title              string
	Description        string
	Group              string
	Parent             string
	Default            bool
	Required           bool
	RequiresGUI        bool
	RequiresComponents []string
	Scopes             []string
	Source             Source
	Payload            Payload
	Install            Install
	Requires           Requires
	Update             Update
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
	Pages      []string
	Pipeline   Pipeline
}
