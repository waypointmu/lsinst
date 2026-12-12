package wizard

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/waypointmu/lsinst/internal/lifecycle"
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
	cmd.SysProcAttr = detach()
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
