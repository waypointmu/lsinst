// lsinst-gui is the graphical wizard of a baked installer. It holds no installer
// logic: it asks `lsinst session` what to show and runs the install by starting
// `lsinst run --events json`, exactly as the terminal and unattended modes do.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/pwiecz/go-fltk"

	"github.com/waypointmu/lsinst/internal/uistate"
)

func init() { runtime.LockOSThread() }

func main() {
	lsinst := flag.String("lsinst", "lsinst", "the installer runtime")
	script := flag.String("script", "installer.lua", "installer script")
	page := flag.String("page", "", "start on this page (for screenshots)")
	flag.Parse()

	c, err := startSession(*lsinst, *script)
	if err != nil {
		fatal(err)
	}
	defer c.close()
	d, err := c.describe(uistate.Answers{})
	if err != nil {
		fatal(err)
	}

	fltk.Lock()
	a := &app{c: c, exe: *lsinst, d: d, a: uistate.Answers{Scope: "user"}, p: newPalette(d.UI.Accent, d.UI.Background), pages: d.Pages}
	for _, path := range []string{d.UI.Logo, d.UI.Icon} {
		if path == "" {
			continue
		}
		if img, err := fltk.NewPngImageLoad(path); err == nil {
			img.Scale(56, 56, true, true)
			a.logo = img
			break
		}
	}
	a.build()
	if *page != "" {
		a.go_(indexOf(a.pages, *page))
	}
	a.win.Show()
	fltk.Run()
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "lsinst-gui: %v\n", err)
	os.Exit(1)
}
