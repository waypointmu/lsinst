package cli

import (
	"fmt"
	"os"

	"github.com/waypointmu/lsinst/internal/container"
)

func runBuild(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("build", cfg.Stderr)
	out := fs.String("out", "", "output executable")
	fs.StringVar(out, "o", "", "output executable")
	runtimePath := fs.String("runtime", "", "lsinst runtime binary")
	guiPath := fs.String("gui", "", "optional lsinst-gui binary")
	platform := fs.String("platform", "", "target platform, e.g. linux/amd64")
	force := fs.Bool("force", false, "overwrite an existing output")
	script := fs.String("script", "", "installer script (default PACKAGE/installer.lua)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: build requires one package directory")
		return 2
	}
	if *out == "" {
		fmt.Fprintln(cfg.Stderr, "lsinst: build requires -o")
		return 2
	}
	rt := *runtimePath
	if rt == "" {
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
		rt = exe
	}
	res, err := container.Build(container.Options{
		PackageDir: fs.Arg(0),
		Script:     *script,
		Out:        *out,
		Runtime:    rt,
		GUI:        *guiPath,
		Platform:   *platform,
		Force:      *force,
	})
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	fmt.Fprintf(cfg.Stdout, "%s\n", res.Path)
	fmt.Fprintf(cfg.Stdout, "  sha256 %s\n", res.SHA256)
	fmt.Fprintf(cfg.Stdout, "  %d bytes, %s\n", res.Size, res.Manifest.Platform)
	if res.Manifest.GUI {
		fmt.Fprintln(cfg.Stdout, "  gui included")
	}
	return 0
}

func runInspectBundle(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("inspect-bundle", cfg.Stderr)
	jsonOut := fs.Bool("json", false, "machine-readable output")
	extractDir := fs.String("extract", "", "extract the container to this directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: inspect-bundle requires one container path")
		return 2
	}
	r, err := container.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if r == nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: not an lsinst container: %s\n", fs.Arg(0))
		return 1
	}
	defer r.Close()
	entries, manifest, err := r.Entries()
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if *extractDir != "" {
		if err := r.ExtractTo(*extractDir); err != nil {
			fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
			return 1
		}
	}
	if *jsonOut {
		return writeJSON(cfg.Stdout, struct {
			Manifest container.Manifest `json:"manifest"`
			Entries  []container.Entry  `json:"entries"`
		}{manifest, entries})
	}
	fmt.Fprintf(cfg.Stdout, "%s %s (%s)\n", manifest.Name, manifest.Version, manifest.Platform)
	fmt.Fprintf(cfg.Stdout, "  app       %s\n", manifest.App)
	fmt.Fprintf(cfg.Stdout, "  gui       %v\n", manifest.GUI)
	fmt.Fprintf(cfg.Stdout, "  %d entries\n", len(entries))
	for _, e := range entries {
		link := ""
		if e.Link != "" {
			link = " -> " + e.Link
		}
		fmt.Fprintf(cfg.Stdout, "  %-9s %8d %s%s\n", e.Type, e.Size, e.Name, link)
	}
	return 0
}
