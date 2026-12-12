package lua

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/lsinst/internal/model"
	"github.com/waypointmu/lsinst/internal/record"
)

type fakeHost struct {
	logs []string
	runs []CommandSpec
}

func (h *fakeHost) Log(level, msg string) {
	h.logs = append(h.logs, level+": "+msg)
}

func (h *fakeHost) Run(ctx context.Context, spec CommandSpec) (CommandResult, error) {
	h.runs = append(h.runs, spec)
	return CommandResult{ExitCode: 0}, nil
}

func (h *fakeHost) Download(ctx context.Context, spec DownloadSpec) (string, error) {
	return spec.Dest, nil
}

func (h *fakeHost) InstallFile(spec FileSpec) error { return nil }

func (h *fakeHost) AtUninstall(argv []string, timeout time.Duration) error { return nil }

func (h *fakeHost) Shortcut(spec ShortcutSpec) (string, error) { return "", nil }

func (h *fakeHost) Unpack(ctx context.Context, archivePath, dest string) error { return nil }

func (h *fakeHost) Record() (*record.Record, error) { return nil, nil }

func (h *fakeHost) InstallFiles(ctx context.Context, actions []model.FileAction) error { return nil }

func TestLoadExamples(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "installer.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, path := range files {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			s, err := Load(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.Product.Meta.ID == "" || s.Product.Meta.Name == "" {
				t.Fatalf("meta = %+v", s.Product.Meta)
			}
			if len(s.Product.Components) == 0 {
				t.Fatal("no components")
			}
			if len(s.Product.Pages) == 0 {
				t.Fatal("no pages")
			}
		})
	}
}

func TestHookAssetAndCommand(t *testing.T) {
	dir := t.TempDir()
	asset := filepath.Join(dir, "pre.sh")
	if err := os.WriteFile(asset, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "installer.lua")
	body := `
installer.meta{
  id = "com.example.test",
  short = "test",
  name = "Test",
  version = "1.0.0",
  capabilities = { "filesystem", "process" },
}
installer.layout{ kind = "xdg" }
installer.assets{ { key = "pre", path = "pre.sh", mode = "0755" } }
installer.component{
  id = "app",
  source = { provider = "path", path = ".", asset = "app.tar.gz", checksums = "SHA256SUMS" },
  payload = { kind = "archive" },
  install = { binary = { from = "app", to = "bin/app" } },
}
installer.on("pre_install", function(ctx)
  ctx:log("info", "hook")
  local p = ctx:asset("pre")
  ctx:run{ argv = { "echo", p }, capability = "process" }
end)
installer.pages{ "welcome" }
`
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(script, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	host := &fakeHost{}
	s.SetHost(host)
	if err := s.CallHook(context.Background(), "pre_install", Context{}); err != nil {
		t.Fatal(err)
	}
	if len(host.logs) != 1 || !strings.Contains(host.logs[0], "hook") {
		t.Fatalf("logs = %#v", host.logs)
	}
	if len(host.runs) != 1 {
		t.Fatalf("runs = %#v", host.runs)
	}
	if host.runs[0].Argv[1] != asset {
		t.Fatalf("asset path = %q, want %q", host.runs[0].Argv[1], asset)
	}
}

func TestCapabilityRequired(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "installer.lua")
	body := `
installer.meta{ id = "com.example.test", name = "Test", version = "1.0.0", capabilities = {} }
installer.component{
  id = "app",
  source = { provider = "path", path = ".", asset = "app.tar.gz", checksums = "SHA256SUMS" },
  payload = { kind = "archive" },
}
installer.on("pre_install", function(ctx)
  ctx:run{ argv = { "echo", "hi" }, capability = "process" }
end)
`
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(script, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetHost(&fakeHost{})
	if err := s.CallHook(context.Background(), "pre_install", Context{}); err == nil || !strings.Contains(err.Error(), "capability") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"unknown_hook", `installer.meta{ id="a", name="a", version="1" } installer.component{ id="c", source={provider="path",path=".",asset="a",checksums="S"} } installer.on("bogus", function() end)`},
		{"duplicate_asset", `installer.meta{ id="a", name="a", version="1" } installer.assets{ {key="x",path="a"}, {key="x",path="b"} } installer.component{ id="c", source={provider="path",path=".",asset="a",checksums="S"} }`},
		{"missing_meta", `installer.component{ id="c", source={provider="path",path=".",asset="a",checksums="S"} }`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "installer.lua")
			if err := os.WriteFile(path, []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if s, err := Load(path, nil); err == nil {
				s.Close()
				t.Fatal("Load succeeded, want error")
			}
		})
	}
}
