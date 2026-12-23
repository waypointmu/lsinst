package record

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/lsinst/internal/layout"
)

func validRecord() Record {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	return Record{
		Format:       FormatV1,
		App:          "com.example.app",
		Name:         "Example App",
		Version:      "1.2.3",
		Scope:        ScopeUser,
		Method:       MethodTar,
		UpdatePolicy: UpdateSelf,
		Channel:      "stable",
		Prefix:       "/home/u/.local",
		Layout:       layout.XDG,
		Paths: map[string]string{
			"bin":    "/home/u/.local/bin",
			"data":   "/home/u/.local/share/example",
			"config": "/home/u/.config/example",
			"state":  "/home/u/.local/state/example",
			"cache":  "/home/u/.cache/example",
			"lib":    "/home/u/.local/share/example/lib",
		},
		Source: &Source{
			Provider: "github",
			Repo:     "example/app",
			Tag:      "v1.2.3-rel",
			Asset:    "app-1.2.3-linux-amd64.tar.gz",
			SHA256:   strings.Repeat("a", 64),
		},
		Components: []Component{{ID: "app", Version: "1.2.3"}},
		Files: []FileEntry{{
			Type:   FileRegular,
			Path:   "/home/u/.local/bin/app",
			SHA256: strings.Repeat("b", 64),
			Mode:   "0755",
			Size:   123,
		}},
		Integration: Integration{
			Desktop: []string{"/home/u/.local/share/applications/app.desktop"},
			PathEntries: []PathEntry{{
				Dir:     "/home/u/.local/bin",
				Shell:   "bash",
				Profile: "/home/u/.profile",
				Marker:  "lsinst path",
				Digest:  "sha256:abc",
				Status:  PathAdded,
			}},
		},
		CreatedAt: now,
		UpdatedAt: now,
		Generator: "lsinst test",
	}
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	r := validRecord()
	path, err := RecordPath(dir, r.App)
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.App != r.App || got.Version != r.Version || got.Method != r.Method {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if got.ManagedBy != nil {
		t.Fatalf("managed_by = %v, want nil", got.ManagedBy)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %o, want 644", fi.Mode().Perm())
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load(t.TempDir() + "/missing.json"); err == nil {
		t.Fatal("Load succeeded, want error")
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Record)
	}{
		{"format", func(r *Record) { r.Format = "lsi-2" }},
		{"app", func(r *Record) { r.App = "" }},
		{"scope", func(r *Record) { r.Scope = "bogus" }},
		{"method", func(r *Record) { r.Method = "bogus" }},
		{"policy", func(r *Record) { r.UpdatePolicy = "bogus" }},
		{"managed_by_empty", func(r *Record) { s := ""; r.ManagedBy = &s }},
		{"prefix_relative", func(r *Record) { r.Prefix = "relative" }},
		{"paths_empty", func(r *Record) { r.Paths = nil }},
		{"path_relative", func(r *Record) { r.Paths["bin"] = "relative" }},
		{"components_empty", func(r *Record) { r.Components = nil }},
		{"layout", func(r *Record) { r.Layout = "bogus" }},
		{"files_required", func(r *Record) { r.Files = nil }},
		{"symlink_target", func(r *Record) {
			r.Files = []FileEntry{{Type: FileSymlink, Path: "/home/u/link"}}
		}},
		{"path_status", func(r *Record) { r.Integration.PathEntries[0].Status = "bogus" }},
		{"timestamps", func(r *Record) { r.CreatedAt = time.Time{} }},
		{"bad_sha256", func(r *Record) { r.Files[0].SHA256 = "not-hex" }},
		{"bad_source_sha256", func(r *Record) { r.Source.SHA256 = "not-hex" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validRecord()
			tt.mutate(&r)
			if err := r.Validate(); err == nil {
				t.Fatal("Validate succeeded, want error")
			}
		})
	}
}

func TestValidatePackageManagedWithoutFiles(t *testing.T) {
	r := validRecord()
	r.Method = MethodDeb
	r.Layout = layout.Native
	r.ManagedBy = strptr("deb")
	r.UpdatePolicy = UpdatePackageManager
	r.Prefix = "/usr"
	r.Files = nil
	r.Paths = map[string]string{
		"bin":    "/usr/bin",
		"data":   "/usr/share/app",
		"config": "/etc/app",
		"state":  "/var/lib/app",
		"cache":  "/var/cache/app",
		"lib":    "/usr/lib/app",
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordPath(t *testing.T) {
	got, err := RecordPath("/state", "com.example.app")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/state/lsinst/records/com.example.app.json" {
		t.Fatalf("RecordPath = %q", got)
	}
	got, err = RecordPath("/state", "a/b")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/state/lsinst/records/a%2Fb.json" {
		t.Fatalf("RecordPath escaped = %q", got)
	}
	if _, err := RecordPath("/state", ".."); err == nil {
		t.Fatal("unsafe app succeeded")
	}
	if _, err := RecordPath("relative", "app"); err == nil {
		t.Fatal("relative state dir succeeded")
	}
	reg, err := RegistryPath("/state")
	if err != nil {
		t.Fatal(err)
	}
	if reg != "/state/lsinst/registry.json" {
		t.Fatalf("RegistryPath = %q", reg)
	}
}

func TestManagedByJSON(t *testing.T) {
	b, err := json.Marshal(validRecord())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"managed_by":null`) {
		t.Fatalf("managed_by null missing: %s", b)
	}
	r := validRecord()
	r.ManagedBy = strptr("deb")
	b, err = json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"managed_by":"deb"`) {
		t.Fatalf("managed_by deb missing: %s", b)
	}
}

func strptr(s string) *string { return &s }

// The offered list round-trips, and a record without it (or with fields a later version added) still loads.
func TestSelectionOfferedRoundTripAndCompat(t *testing.T) {
	r := validRecord()
	r.Selection = &Selection{Components: []string{"app"}, Offered: []string{"app", "extra"}}
	path := t.TempDir() + "/r.json"
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"offered_components"`) {
		t.Errorf("field not written:\n%s", b)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Selection.Offered, ",") != "app,extra" {
		t.Errorf("offered = %v", got.Selection.Offered)
	}
	// an older record has no such field; a newer one may have others
	r.Selection.Offered = nil
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if strings.Contains(string(b), "offered_components") {
		t.Error("an empty list should be left out")
	}
	b = []byte(strings.Replace(string(b), `"components": [
      "app"
    ]`, `"components": ["app"], "from_the_future": 1`, 1))
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err != nil || got.Selection.Offered != nil {
		t.Errorf("load: %v, offered %v", err, got.Selection.Offered)
	}
}
