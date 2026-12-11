package main

import (
	"fmt"
	"io"
	"os"

	"github.com/waypointmu/lsinst/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, version.String())
		return 0
	case "help", "--help", "-h":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "lsinst: unknown command %q\n\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lsinst <command> [flags]

Commands:
  version    Print version information
  help       Show this help

Planned commands:
  run, build, package, release, check, update, uninstall, rollback,
  repair, record, list, doctor, plan

Specification: docs/SPEC.md
Development:  docs/DEVELOPMENT-PLAN.md
`)
}
