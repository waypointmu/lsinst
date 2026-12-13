package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/uistate"
)

// client talks to `lsinst session`, the process that holds the installer script.
type client struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	mu   sync.Mutex
	next int64
}

func startSession(lsinst, script string) (*client, error) {
	cmd := exec.Command(lsinst, "session", script)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &client{cmd: cmd, in: in, out: bufio.NewReaderSize(out, 1<<20)}, nil
}

type request struct {
	ID      int64           `json:"id"`
	Op      string          `json:"op"`
	Answers uistate.Answers `json:"answers"`
	Want    []string        `json:"want,omitempty"`
	Argv    []string        `json:"argv,omitempty"`
}

type reply struct {
	ID     int64           `json:"id"`
	OK     bool            `json:"ok"`
	Error  string          `json:"error"`
	Result json.RawMessage `json:"result"`
}

func (c *client) call(req request, result any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	req.ID = c.next
	line, _ := json.Marshal(req)
	if _, err := c.in.Write(append(line, '\n')); err != nil {
		return err
	}
	for {
		raw, err := c.out.ReadBytes('\n')
		if err != nil {
			return fmt.Errorf("the installer session ended: %w", err)
		}
		var r reply
		if json.Unmarshal(raw, &r) != nil || r.ID != req.ID {
			continue
		}
		if !r.OK {
			return fmt.Errorf("%s", r.Error)
		}
		if result != nil {
			return json.Unmarshal(r.Result, result)
		}
		return nil
	}
}

func (c *client) describe(a uistate.Answers) (uistate.Description, error) {
	var d uistate.Description
	err := c.call(request{Op: "describe", Answers: a}, &d)
	return d, err
}

func (c *client) preview(a uistate.Answers, want []string) (uistate.Preview, error) {
	var p uistate.Preview
	err := c.call(request{Op: "preview", Answers: a, Want: want}, &p)
	return p, err
}

// choose applies an action of the maintenance page (update, reinstall, change, uninstall) to the answers.
func (c *client) choose(a uistate.Answers, action string) (uistate.Answers, error) {
	var out uistate.Answers
	err := c.call(request{Op: "choose", Answers: a, Argv: []string{action}}, &out)
	return out, err
}

// command is how to run this install: argv (elevated by pkexec or sudo when it needs root), the same without the
// elevation, and which elevation argv has.
type command struct {
	Argv      []string `json:"argv"`
	Plain     []string `json:"plain"`
	Elevation string   `json:"elevation"` // none, pkexec or sudo
}

func (c *client) command(a uistate.Answers) (command, error) {
	var r command
	err := c.call(request{Op: "command", Answers: a}, &r)
	return r, err
}

func (c *client) launch(a uistate.Answers, argv []string) error {
	return c.call(request{Op: "launch", Answers: a, Argv: argv}, nil)
}

func (c *client) close() {
	_ = c.call(request{Op: "quit"}, nil)
	_ = c.in.Close()
	_ = c.cmd.Wait()
}

// install is a running install process.
type install struct {
	cmd    *exec.Cmd
	events chan front.Event
	stderr *strings.Builder
	waitCh chan error
}

func startInstall(argv []string) (*install, error) { return startInstallWith(argv, "") }

// startInstallWith is startInstall with this text on the process's input (a password for sudo -S).
func startInstallWith(argv []string, stdin string) (*install, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	in := &install{cmd: cmd, events: make(chan front.Event, 64), stderr: &stderr, waitCh: make(chan error, 1)}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var ev front.Event
			if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Event != "" {
				in.events <- ev
			}
		}
		close(in.events)
		in.waitCh <- cmd.Wait()
	}()
	return in, nil
}
