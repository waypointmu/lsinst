package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/waypointmu/lsinst/internal/lua"
	"github.com/waypointmu/lsinst/internal/wizard"
)

type sessionRequest struct {
	ID      int64          `json:"id"`
	Op      string         `json:"op"`
	Answers wizard.Answers `json:"answers"`
	Want    []string       `json:"want"`
	Argv    []string       `json:"argv"`
}

type sessionReply struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Result any    `json:"result,omitempty"`
}

// runSession serves a graphical front end: one JSON request per line on stdin,
// one reply per line on stdout. The script and its generated components are
// loaded once, so answering a click is fast even when listing them needed a
// network call.
//
//	describe  {answers}        -> the wizard description for that scope
//	preview   {answers, want}  -> what installing `want` involves
//	choose    {answers, argv[0]=action} -> the answers for an update, repair, change or uninstall of what is installed
//	command   {answers}        -> the argv that runs this install (or uninstall), elevated if needed
//	launch    {answers, argv}  -> start the finished program
func runSession(args []string, cfg Config) int {
	args = reorderArgs(args)
	fs := newFlags("session", cfg.Stderr)
	c := &common{}
	c.add(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(cfg.Stderr, "lsinst: session requires one installer.lua path")
		return 2
	}
	script, err := lua.Load(fs.Arg(0), nil)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	defer script.Close()
	sess := wizard.New(script, c.options(nil, cfg))
	runner := wizard.Runner{Self: selfExecutable(), Script: fs.Arg(0), App: script.Product.Meta.ID, Graphical: true}

	enc := json.NewEncoder(cfg.Stdout)
	sc := bufio.NewScanner(cfg.Stdin)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var req sessionRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			_ = enc.Encode(sessionReply{Error: "bad request: " + err.Error()})
			continue
		}
		reply := sessionReply{ID: req.ID, OK: true}
		switch req.Op {
		case "describe":
			reply.Result, err = sess.Describe(req.Answers)
		case "preview":
			reply.Result, err = sess.Preview(req.Answers, req.Want)
		case "choose":
			if len(req.Argv) == 1 {
				reply.Result, err = sess.Choose(req.Answers, req.Argv[0])
			} else {
				err = fmt.Errorf("choose needs an action")
			}
		case "command":
			// argv is what to run (elevated when the install needs root); plain is the same without the
			// elevation, for a front end that asks for the password itself when the desktop has no way to
			plain := runner.Argv(req.Answers)
			argv, how := plain, "none"
			if wizard.NeedsRoot(req.Answers) {
				argv, err = wizard.Elevate(plain, true, false)
				how = "sudo"
				if err == nil && len(argv) > 0 && filepath.Base(argv[0]) == "pkexec" {
					how = "pkexec"
				}
			}
			reply.Result = map[string]any{"argv": argv, "plain": plain, "elevation": how}
		case "launch":
			desc, derr := sess.Describe(req.Answers)
			if err = derr; err == nil {
				err = wizard.Launch(desc, req.Argv)
			}
		case "quit":
			_ = enc.Encode(reply)
			return 0
		default:
			err = fmt.Errorf("unknown op %q", req.Op)
		}
		if err != nil {
			reply.OK, reply.Error = false, err.Error()
			reply.Result = nil
			err = nil
		}
		_ = enc.Encode(reply)
	}
	return 0
}
