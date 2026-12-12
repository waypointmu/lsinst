package main

import (
	"os"

	"github.com/waypointmu/lsinst/internal/cli"
	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/launch"
)

func main() {
	if handled, code := launch.Run(os.Args[1:], launch.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}); handled {
		os.Exit(code)
	}
	os.Exit(cli.Run(os.Args[1:], cli.Config{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Interactive: detect.IsTerminal(os.Stdin),
	}))
}
