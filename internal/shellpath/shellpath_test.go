package shellpath

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/lsinst/internal/record"
)

func TestEnsureAndRemove(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "bin")
	req := Request{
		Dir:       dir,
		Shell:     "bash",
		Home:      home,
		Target:    TargetLogin,
		BackupDir: filepath.Join(home, "backups"),
	}
	res, err := Ensure(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("entries = %d", len(res.Entries))
	}
	entry := res.Entries[0]
	if entry.Status != record.PathAdded || !entry.CreatedFile {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.Profile != filepath.Join(home, ".profile") {
		t.Fatalf("profile = %q", entry.Profile)
	}
	body, err := os.ReadFile(entry.Profile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), markerStart) || !strings.Contains(string(body), dir) {
		t.Fatalf("profile = %q", body)
	}

	res, err = Ensure(req)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(body), markerStart) != 1 {
		t.Fatalf("unexpected markers: %q", body)
	}
	if res.Entries[0].Status != record.PathAdded {
		t.Fatalf("status = %q", res.Entries[0].Status)
	}

	if err := Remove(entry); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(entry.Profile); !os.IsNotExist(err) {
		t.Fatalf("profile still exists: %v", err)
	}
}

func TestRemovePreservesUserContent(t *testing.T) {
	home := t.TempDir()
	profile := filepath.Join(home, ".bash_profile")
	if err := os.WriteFile(profile, []byte("export EDITOR=vim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Ensure(Request{
		Dir:       filepath.Join(home, ".local", "bin"),
		Shell:     "bash",
		Home:      home,
		Target:    TargetLogin,
		BackupDir: filepath.Join(home, "backups"),
	})
	if err != nil {
		t.Fatal(err)
	}
	entry := res.Entries[0]
	if entry.CreatedFile {
		t.Fatal("created_file = true")
	}
	if entry.Backup == "" {
		t.Fatal("backup path is empty")
	}
	if err := Remove(entry); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "EDITOR=vim") || strings.Contains(string(body), markerStart) {
		t.Fatalf("profile = %q", body)
	}
}

func TestAlreadyPresent(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "bin")
	profile := filepath.Join(home, ".profile")
	if err := os.WriteFile(profile, []byte("export PATH=\""+dir+":$PATH\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Ensure(Request{Dir: dir, Shell: "sh", Home: home, Target: TargetLogin})
	if err != nil {
		t.Fatal(err)
	}
	if res.Entries[0].Status != record.PathAlreadyPresent {
		t.Fatalf("status = %q", res.Entries[0].Status)
	}
	body, _ := os.ReadFile(profile)
	if strings.Contains(string(body), markerStart) {
		t.Fatal("marker was added")
	}
}

func TestEscaping(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "a b'c")
	res, err := Ensure(Request{Dir: dir, Shell: "bash", Home: home, Target: TargetLogin})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Block, `a b'\''c`) {
		t.Fatalf("block = %q", res.Block)
	}
}

func TestFishAndCshBlocks(t *testing.T) {
	fish, err := Block("fish", "/home/u/.local/bin")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fish, "set -gx PATH") {
		t.Fatalf("fish block = %q", fish)
	}
	csh, err := Block("tcsh", "/home/u/.local/bin")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csh, "setenv PATH") {
		t.Fatalf("csh block = %q", csh)
	}
}

func TestSymlinkProfile(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "dotfiles", "profile")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("export EDITOR=vim\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, ".profile")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	res, err := Ensure(Request{Dir: filepath.Join(home, ".local", "bin"), Shell: "bash", Home: home, Target: TargetLogin})
	if err != nil {
		t.Fatal(err)
	}
	if res.Entries[0].Profile != target {
		t.Fatalf("profile = %q, want %q", res.Entries[0].Profile, target)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink was replaced")
	}
	if err := Remove(res.Entries[0]); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(target)
	if !strings.Contains(string(body), "EDITOR=vim") || strings.Contains(string(body), markerStart) {
		t.Fatalf("target = %q", body)
	}
}

func TestRemoveEditedBlock(t *testing.T) {
	home := t.TempDir()
	res, err := Ensure(Request{Dir: filepath.Join(home, ".local", "bin"), Shell: "bash", Home: home, Target: TargetLogin})
	if err != nil {
		t.Fatal(err)
	}
	entry := res.Entries[0]
	body, _ := os.ReadFile(entry.Profile)
	edited := strings.Replace(string(body), "_lsinst_path=", "_lsinst_path=changed_", 1)
	if err := os.WriteFile(entry.Profile, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Remove(entry); err == nil {
		t.Fatal("Remove succeeded on edited block")
	}
}

func TestProfileSelection(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Profile("bash", home, TargetLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join(home, ".bash_profile") {
		t.Fatalf("bash login = %q", p)
	}
	rc, err := Profile("bash", home, TargetRC, "")
	if err != nil {
		t.Fatal(err)
	}
	if rc != filepath.Join(home, ".bashrc") {
		t.Fatalf("bash rc = %q", rc)
	}
	fish, err := Profile("fish", home, TargetLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	if fish != filepath.Join(home, ".config", "fish", "config.fish") {
		t.Fatalf("fish = %q", fish)
	}
	if _, err := Profile("nushell", home, TargetLogin, ""); err == nil {
		t.Fatal("unsupported shell accepted")
	}
}

func TestUnsafeDir(t *testing.T) {
	home := t.TempDir()
	for _, dir := range []string{"relative", "/bad:dir", "/a/../b"} {
		if _, err := Ensure(Request{Dir: dir, Shell: "bash", Home: home, Target: TargetLogin}); err == nil {
			t.Fatalf("unsafe dir %q accepted", dir)
		}
	}
}
