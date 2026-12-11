package registry

import (
	"testing"
	"time"

	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/record"
)

func testRecord(app string) record.Record {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	return record.Record{
		Format:       record.FormatV1,
		App:          app,
		Name:         "Test",
		Version:      "1.0.0",
		Scope:        record.ScopeUser,
		Method:       record.MethodTar,
		UpdatePolicy: record.UpdateSelf,
		Prefix:       "/home/u/.local",
		Layout:       layout.XDG,
		Paths:        map[string]string{"bin": "/home/u/.local/bin"},
		Components:   []record.Component{{ID: "app", Version: "1.0.0"}},
		Files:        []record.FileEntry{{Type: record.FileRegular, Path: "/home/u/.local/bin/app"}},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func TestStore(t *testing.T) {
	base := t.TempDir()
	s, err := New(base)
	if err != nil {
		t.Fatal(err)
	}
	r := testRecord("com.example.app")
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load(r.App)
	if err != nil {
		t.Fatal(err)
	}
	if got.App != r.App || got.Version != r.Version {
		t.Fatalf("loaded %+v", got)
	}
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].App != r.App {
		t.Fatalf("list = %+v", list)
	}
	if err := s.Delete(r.App); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(r.App); err == nil {
		t.Fatal("record still loads after delete")
	}
}

func TestNewRejectsRelative(t *testing.T) {
	if _, err := New("relative"); err == nil {
		t.Fatal("relative base accepted")
	}
}
