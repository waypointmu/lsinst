package checksum

import (
	"os"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	body := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  app.tar.gz\n" +
		"short  ignored\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb *other.zip\n"
	m, err := Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if m["app.tar.gz"] != strings.Repeat("a", 64) {
		t.Fatalf("app checksum = %q", m["app.tar.gz"])
	}
	if m["other.zip"] != strings.Repeat("b", 64) {
		t.Fatalf("other checksum = %q", m["other.zip"])
	}
	if _, ok := m["ignored"]; ok {
		t.Fatal("short line was accepted")
	}
}

func TestVerifyFile(t *testing.T) {
	p := t.TempDir() + "/data"
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	// sha256("hello")
	want := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if err := VerifyFile(p, want); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(p, strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong checksum accepted")
	}
}
