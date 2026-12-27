package wizard

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/plat"
)

// Runner starts an install as a separate process and streams what it reports.
// Fronts that show progress use it rather than installing in-process, so that a
// global install can run elevated while the interface stays the user's own.
type Runner struct {
	// Self is the lsinst executable (or the baked installer).
	Self string
	// Script is the installer.lua to run.
	Script string
	// App is the app's id, for removing it.
	App string
	// Graphical selects pkexec over sudo for elevation.
	Graphical bool
	// Terminal lets sudo ask for a password on the user's terminal; without it
	// sudo must already be authorised.
	Terminal bool
}

func (r Runner) Argv(a Answers) []string {
	if a.Action == "uninstall" {
		// the record says what to remove: no script needed
		argv := []string{r.Self, "uninstall", "--app", r.App, "--yes"}
		if a.Scope != "" {
			argv = append(argv, "--scope", a.Scope)
		}
		return append(argv, "--events", "json")
	}
	argv := []string{r.Self, "run", r.Script}
	argv = append(argv, a.Args()...)
	return append(argv, "--events", "json")
}

func NeedsRoot(a Answers) bool {
	return a.Scope == "global" && !plat.IsRoot()
}

// Elevate prefixes argv with a privilege helper: pkexec with a graphical
// session, otherwise sudo.
func Elevate(argv []string, graphical, terminal bool) ([]string, error) {
	if graphical {
		if p, err := exec.LookPath("pkexec"); err == nil {
			return append([]string{p}, argv...), nil
		}
	}
	if p, err := exec.LookPath("sudo"); err == nil {
		if terminal {
			return append([]string{p}, argv...), nil
		}
		return append([]string{p, "-n"}, argv...), nil
	}
	return nil, errors.New("a global install needs root, and neither pkexec nor sudo is available; run the installer as root")
}

// Process is a running install.
type Process struct {
	Events <-chan front.Event
	cmd    *exec.Cmd
	stderr *strings.Builder
}

// Wait returns after the install exits; its error carries the process's stderr.
func (p *Process) Wait() error {
	err := p.cmd.Wait()
	if err != nil && p.stderr.Len() > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(p.stderr.String()))
	}
	return err
}

func (p *Process) Cancel() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(os.Interrupt)
	}
}

func (r Runner) Start(ctx context.Context, a Answers) (*Process, error) {
	argv := r.Argv(a)
	if NeedsRoot(a) {
		var err error
		if argv, err = Elevate(argv, r.Graphical, r.Terminal); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ch := make(chan front.Event, 64)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var ev front.Event
			if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Event != "" {
				ch <- ev
			}
		}
	}()
	return &Process{Events: ch, cmd: cmd, stderr: &stderr}, nil
}
