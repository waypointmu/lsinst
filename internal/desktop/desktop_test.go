package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validEntry() string {
	return "[Desktop Entry]\nType=Application\nName=Test\nExec=/bin/sh\nIcon=test\n"
}

func TestParseAndValidate(t *testing.T) {
	e, err := Parse(validEntry())
	if err != nil {
		t.Fatal(err)
	}
	if e.Name != "Test" || e.Exec != "/bin/sh" || e.Type != "Application" {
		t.Fatalf("entry = %+v", e)
	}
	if err := ValidateString(validEntry()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []string{
		"Name=Test\nExec=/bin/sh\n",
		"[Desktop Entry]\nName=Test\nExec=/bin/sh\n",
		"[Desktop Entry]\nType=Link\nName=Test\nExec=/bin/sh\n",
		"[Desktop Entry]\nType=Application\nExec=/bin/sh\n",
		"[Desktop Entry]\nType=Application\nName=Test\n",
		"[Desktop Entry]\nType=Application\nName=Test\nExec=/does/not/exist\n",
	}
	for _, data := range tests {
		if err := ValidateString(data); err == nil {
			t.Errorf("ValidateString(%q) succeeded", data)
		}
	}
}

func TestReplaceExecPreservesArguments(t *testing.T) {
	in := "[Desktop Entry]\nType=Application\nName=Test\nExec=test --flag %U\n"
	got := ReplaceExec(in, "/opt/Test App/bin/test")
	want := `Exec="/opt/Test App/bin/test" --flag %U`
	if !strings.Contains(got, want) {
		t.Fatalf("got = %q, want %q", got, want)
	}
}

func TestReplaceExecAddsMissing(t *testing.T) {
	in := "[Desktop Entry]\nType=Application\nName=Test\n"
	got := ReplaceExec(in, "/bin/sh")
	if !strings.Contains(got, "Exec=/bin/sh") {
		t.Fatalf("got = %q", got)
	}
}

func TestValidateFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.desktop")
	if err := os.WriteFile(path, []byte(validEntry()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateFile(path); err != nil {
		t.Fatal(err)
	}
}
