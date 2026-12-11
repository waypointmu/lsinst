package front

import (
	"bytes"
	"strings"
	"testing"
)

func TestConsoleConfirm(t *testing.T) {
	var out, errOut bytes.Buffer
	c := NewConsole(strings.NewReader("y\n"), &out, &errOut, true)
	got, err := c.Confirm("Continue?", false)
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("confirm = false, want true")
	}
	if !strings.Contains(out.String(), "Continue?") {
		t.Fatalf("prompt not written: %q", out.String())
	}
}

func TestConsoleNonInteractive(t *testing.T) {
	var out, errOut bytes.Buffer
	c := NewConsole(strings.NewReader(""), &out, &errOut, false)
	got, err := c.Confirm("Continue?", true)
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("confirm = false, want default true")
	}
}

func TestTestFront(t *testing.T) {
	f := NewTest()
	f.Answers = []bool{true}
	got, err := f.Confirm("ok?", false)
	if err != nil || !got {
		t.Fatalf("got %v, %v", got, err)
	}
	if len(f.Prompts) != 1 || f.Prompts[0] != "ok?" {
		t.Fatalf("prompts = %#v", f.Prompts)
	}
}
