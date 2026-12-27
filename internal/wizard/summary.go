package wizard

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/plat"
	"github.com/waypointmu/lsinst/internal/uistate"
)

type Line = uistate.Line

// Summary is the review page.
func Summary(d lifecycle.Description, a Answers, order []string) []Line {
	return uistate.Summary(d, a, order)
}

// Launch starts the program the script offers at the end of an install, detached
// from the installer. $bin, $lib, $data, $config, $prefix and $home in argv are
// replaced from the installed layout.
func Launch(d lifecycle.Description, argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("nothing to launch")
	}
	r := strings.NewReplacer(
		"$bin", d.Paths["bin"], "$lib", d.Paths["lib"], "$data", d.Paths["data"],
		"$config", d.Paths["config"], "$prefix", d.Prefix, "$home", os.Getenv("HOME"),
	)
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = r.Replace(a)
	}
	cmd := exec.Command(out[0], out[1:]...)
	plat.Detach(cmd)
	plat.NoWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	// A program that dies at once (a missing library, a crash on start) is reported
	// instead of vanishing; one still running after a moment has started.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		return fmt.Errorf("%s did not start: %s", filepath.Base(out[0]), msg)
	case <-time.After(2 * time.Second):
		return nil
	}
}
