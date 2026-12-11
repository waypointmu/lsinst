package main

import (
	"os"

	"github.com/waypointmu/lsinst/internal/cli"
	"github.com/waypointmu/lsinst/internal/detect"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.Config{
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Interactive: detect.IsTerminal(os.Stdin),
	}))
}
