package detect

import (
	"strings"
	"testing"
)

func TestParseOSRelease(t *testing.T) {
	in := "NAME=Example\nID=example\nVERSION_ID=1\n"
	if got := parseOSRelease(strings.NewReader(in)); got != "example" {
		t.Fatalf("distro = %q", got)
	}
}

func TestParsePasswdShell(t *testing.T) {
	in := "root:x:0:0:root:/root:/bin/bash\n" +
		"alice:x:1000:1000:Alice:/home/alice:/bin/zsh\n"
	if got := parsePasswdShell(strings.NewReader(in), "alice"); got != "/bin/zsh" {
		t.Fatalf("shell = %q", got)
	}
	if got := parsePasswdShell(strings.NewReader(in), "missing"); got != "" {
		t.Fatalf("missing shell = %q", got)
	}
}

func TestHasPath(t *testing.T) {
	e := Environment{Path: []string{"/usr/bin", "/home/u/.local/bin"}}
	if !e.HasPath("/home/u/.local/bin/") {
		t.Fatal("expected path to be found")
	}
	if e.HasPath("/home/u/bin") {
		t.Fatal("unexpected path")
	}
}
