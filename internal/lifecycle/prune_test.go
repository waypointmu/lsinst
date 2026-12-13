package lifecycle

import (
	"os"
	"path/filepath"
	"testing"
)

// The folders an install made go with their last file; a shared folder, or one that holds anything else, stays.
func TestPruneEmptyDirs(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "lib")
	mine := filepath.Join(shared, "app", "docs", "deep")
	if err := os.MkdirAll(mine, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(shared, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	pruneEmptyDirs(mine, map[string]bool{shared: true})
	if _, err := os.Stat(filepath.Join(shared, "app")); !os.IsNotExist(err) {
		t.Errorf("the folders the install made are still there: %v", err)
	}
	if _, err := os.Stat(shared); err != nil {
		t.Errorf("the protected folder was removed: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("a folder of something else was removed: %v", err)
	}

	// one that still holds a file of someone else is left
	keep := filepath.Join(shared, "app2", "docs")
	if err := os.MkdirAll(keep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "app2", "mine.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	pruneEmptyDirs(keep, map[string]bool{shared: true})
	if _, err := os.Stat(filepath.Join(shared, "app2")); err != nil {
		t.Errorf("a folder with a file in it was removed: %v", err)
	}
	if _, err := os.Stat(keep); !os.IsNotExist(err) {
		t.Errorf("the empty folder below it stayed: %v", err)
	}
}
