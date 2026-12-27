package container

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildInspectExtract(t *testing.T) {
	pkg := t.TempDir()
	write(t, filepath.Join(pkg, "installer.lua"), `installer.meta{ id = "com.example.test", name = "Test", version = "1.0.0" }
installer.component{ id = "app", title = "App", source = { provider = "local", path = "payload" }, payload = { kind = "directory" } }
`)
	write(t, filepath.Join(pkg, "payload", "bin", "app"), "hello\n")
	if err := os.Chmod(filepath.Join(pkg, "payload", "bin", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	runtime := filepath.Join(t.TempDir(), "runtime")
	if err := os.WriteFile(runtime, fakeELF(elf.EM_X86_64), 0o755); err != nil {
		t.Fatal(err)
	}
	gui := filepath.Join(t.TempDir(), "gui")
	if err := os.WriteFile(gui, fakeELF(elf.EM_X86_64), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "Setup")
	res, err := Build(Options{
		PackageDir: pkg,
		Out:        out,
		Runtime:    runtime,
		GUI:        gui,
		Platform:   "linux/amd64",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Size == 0 || res.SHA256 == "" {
		t.Fatalf("bad result: %+v", res)
	}
	r, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	if r == nil {
		t.Fatal("not recognized as a container")
	}
	defer r.Close()
	m, err := r.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Test" || !m.GUI {
		t.Fatalf("unexpected manifest: %+v", m)
	}
	entries, _, err := r.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if !hasEntry(entries, "installer.lua") || !hasEntry(entries, "__lsinst__/lsinst-gui") || !hasEntry(entries, "payload/bin/app") {
		t.Fatalf("missing entries: %+v", entries)
	}
	dest := t.TempDir()
	if err := r.ExtractTo(dest); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(dest, "payload", "bin", "app"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hello\n" {
		t.Fatalf("bad payload: %q", body)
	}
	if fi, err := os.Stat(filepath.Join(dest, "payload", "bin", "app")); err != nil || fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("payload mode not preserved: %v %v", fi, err)
	}
}

func TestOpenRejectsNormalBinary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(path, []byte("not a container"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if r != nil {
		t.Fatal("plain file recognized as container")
	}
}

func hasEntry(entries []Entry, name string) bool {
	for _, e := range entries {
		if e.Name == name {
			return true
		}
	}
	return false
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeELF(machine elf.Machine) []byte {
	b := make([]byte, 64)
	copy(b, "\x7fELF")
	b[4] = 2 // 64-bit
	b[5] = 1 // little endian
	b[6] = 1 // version
	binary.LittleEndian.PutUint16(b[16:], uint16(elf.ET_EXEC))
	binary.LittleEndian.PutUint16(b[18:], uint16(machine))
	binary.LittleEndian.PutUint32(b[20:], 1)
	binary.LittleEndian.PutUint16(b[52:], 64)
	return b
}

func TestFakeELFIsAccepted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "elf")
	if err := os.WriteFile(path, fakeELF(elf.EM_X86_64), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Machine != elf.EM_X86_64 {
		t.Fatalf("machine = %v", f.Machine)
	}
	if !strings.HasPrefix(machineString(f.Machine), "EM_X86") {
		t.Fatalf("machine = %v", f.Machine)
	}
}

func machineString(m elf.Machine) string { return m.String() }

func TestMalformedFooter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad")
	footer := make([]byte, footerSize)
	copy(footer, magic)
	binary.LittleEndian.PutUint32(footer[8:12], 1)
	binary.LittleEndian.PutUint64(footer[16:24], 1<<30)
	body := append(bytes.Repeat([]byte{0}, 16), footer...)
	if err := os.WriteFile(path, body, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("expected malformed footer error")
	}
}

// A release signs the finished setup, which puts bytes after the footer (scripts/elfsig.sh).
func TestOpenSignedContainer(t *testing.T) {
	pkg := t.TempDir()
	write(t, filepath.Join(pkg, "installer.lua"), `installer.meta{ id = "com.example.test", name = "Test", version = "1.0.0" }
installer.component{ id = "app", title = "App", source = { provider = "local", path = "payload" }, payload = { kind = "directory" } }
`)
	write(t, filepath.Join(pkg, "payload", "bin", "app"), "hello\n")
	runtime := filepath.Join(t.TempDir(), "runtime")
	if err := os.WriteFile(runtime, fakeELF(elf.EM_X86_64), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "Setup")
	if _, err := Build(Options{PackageDir: pkg, Out: out, Runtime: runtime, Platform: "linux/amd64"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(data, []byte("a signature block00000011WPMUSIG1")...), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Open(out)
	if err != nil || r == nil {
		t.Fatalf("signed setup not opened: %v", err)
	}
	defer r.Close()
	if err := r.ExtractTo(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
