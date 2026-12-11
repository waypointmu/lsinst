package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadLocalAndCache(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := Sum([]byte("hello"))
	c := &Client{CacheDir: filepath.Join(dir, "cache")}
	dest := filepath.Join(dir, "dest")
	if _, err := c.Download(context.Background(), src, dest, want); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(dest); string(body) != "hello" {
		t.Fatalf("body = %q", body)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	dest2 := filepath.Join(dir, "dest2")
	if _, err := c.Download(context.Background(), filepath.Join(dir, "missing"), dest2, want); err != nil {
		t.Fatal("cache hit failed:", err)
	}
	if body, _ := os.ReadFile(dest2); string(body) != "hello" {
		t.Fatalf("cached body = %q", body)
	}
}

func TestDownloadWrongChecksum(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Client{}
	if _, err := c.Download(context.Background(), src, filepath.Join(dir, "dest"), strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong checksum accepted")
	}
}

func TestDownloadHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("network"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := &Client{UserAgent: "test"}
	dest := filepath.Join(dir, "dest")
	want := Sum([]byte("network"))
	if _, err := c.Download(context.Background(), srv.URL, dest, want); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(dest); string(body) != "network" {
		t.Fatalf("body = %q", body)
	}
}

func TestOffline(t *testing.T) {
	c := &Client{Offline: true}
	if _, err := c.Download(context.Background(), "https://example.invalid/x", filepath.Join(t.TempDir(), "x"), ""); err == nil {
		t.Fatal("offline download succeeded")
	}
}

func TestMaxSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()
	c := &Client{MaxSize: 10}
	if _, err := c.Download(context.Background(), srv.URL, filepath.Join(t.TempDir(), "x"), ""); err == nil {
		t.Fatal("oversize download accepted")
	}
}
