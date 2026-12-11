package release

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderAsset(t *testing.T) {
	p := Platform{OS: "linux", Arch: "amd64", Libc: "glibc", Distro: "debian"}
	if got := RenderAsset("app-{version}-{os}-{arch}.tar.gz", "1.2.3", p); got != "app-1.2.3-linux-amd64.tar.gz" {
		t.Fatalf("named = %q", got)
	}
	if got := RenderAsset("app-%s-%s.tar.gz", "1.2.3", p); got != "app-1.2.3-linux-amd64.tar.gz" {
		t.Fatalf("legacy = %q", got)
	}
}

func TestPickLatest(t *testing.T) {
	rels := []Release{
		{Tag: "v1.0.0-rel"},
		{Tag: "v1.1.0-beta1", Prerelease: true},
		{Tag: "v1.2.0-alpha1", Prerelease: true},
		{Tag: "v1.1.0-rel"},
	}
	tests := []struct {
		channel string
		want    string
	}{
		{"stable", "1.1.0"},
		{"beta", "1.1.0"},
		{"alpha", "1.2.0-alpha1"},
		{"newest", "1.2.0-alpha1"},
	}
	for _, tt := range tests {
		got, err := PickLatest(rels, tt.channel)
		if err != nil {
			t.Fatal(err)
		}
		if got.Version() != tt.want {
			t.Errorf("%s = %s, want %s", tt.channel, got.Version(), tt.want)
		}
	}
}

func TestFindVersion(t *testing.T) {
	rels := []Release{{Tag: "v1.2.3-rel"}, {Tag: "v1.2.4-beta1"}}
	got, err := FindVersion(rels, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if got.Version() != "1.2.3" {
		t.Fatalf("version = %s", got.Version())
	}
	if _, err := FindVersion(rels, "9.9.9"); err == nil {
		t.Fatal("missing version found")
	}
}

func TestPathProvider(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.tar.gz"), []byte("artifact"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(strings.Repeat("a", 64)+"  app.tar.gz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &Path{Dir: dir, Version: "1.2.3", AssetName: "app.tar.gz"}
	rels, err := p.Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 1 || rels[0].Version() != "1.2.3" {
		t.Fatalf("releases = %+v", rels)
	}
	asset, err := AssetFor(rels[0], "app.tar.gz", Platform{})
	if err != nil {
		t.Fatal(err)
	}
	if asset.URL != filepath.Join(dir, "app.tar.gz") {
		t.Fatalf("asset URL = %q", asset.URL)
	}
	sums, err := p.Checksums(context.Background(), rels[0], "SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	if sums["app.tar.gz"] != strings.Repeat("a", 64) {
		t.Fatalf("sums = %#v", sums)
	}
}

func TestGitHubAPIAndChecksums(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases":
			fmt.Fprintf(w, `[{"tag_name":"v1.2.3-rel","assets":[{"name":"app-1.2.3-linux-amd64.tar.gz","browser_download_url":%q},{"name":"SHA256SUMS","browser_download_url":%q}]}]`, srv.URL+"/asset", srv.URL+"/sums")
		case "/asset":
			fmt.Fprint(w, "artifact")
		case "/sums":
			fmt.Fprintf(w, "%s  app-1.2.3-linux-amd64.tar.gz\n", strings.Repeat("a", 64))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := &GitHub{Repo: "o/r", APIBase: srv.URL, HTTP: srv.Client()}
	rels, err := g.Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	rel, err := PickLatest(rels, "stable")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version() != "1.2.3" {
		t.Fatalf("version = %s", rel.Version())
	}
	sums, err := g.Checksums(context.Background(), rel, "SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	if sums["app-1.2.3-linux-amd64.tar.gz"] != strings.Repeat("a", 64) {
		t.Fatalf("sums = %#v", sums)
	}
}

func TestGitHubFeedFallback(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases":
			http.Error(w, "rate limited", http.StatusForbidden)
		case "/o/r/releases.atom":
			fmt.Fprint(w, `<feed><id>tag:github.com,2008:Repository/1/v1.2.3-rel</id></feed>`)
		case "/dl/v1.2.3-rel/SHA256SUMS":
			fmt.Fprintf(w, "%s  app.tar.gz\n", strings.Repeat("b", 64))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := &GitHub{Repo: "o/r", APIBase: srv.URL, WebBase: srv.URL, ReleaseBase: srv.URL + "/dl", HTTP: srv.Client()}
	rels, err := g.Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 1 || rels[0].Version() != "1.2.3" || rels[0].DownloadBase == "" {
		t.Fatalf("releases = %+v", rels)
	}
	asset, err := AssetFor(rels[0], "app.tar.gz", Platform{})
	if err != nil {
		t.Fatal(err)
	}
	if asset.URL != srv.URL+"/dl/v1.2.3-rel/app.tar.gz" {
		t.Fatalf("asset = %+v", asset)
	}
	sums, err := g.Checksums(context.Background(), rels[0], "SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	if sums["app.tar.gz"] != strings.Repeat("b", 64) {
		t.Fatalf("sums = %#v", sums)
	}
}

func TestAssetForMissing(t *testing.T) {
	r := Release{Tag: "v1.0.0-rel", Assets: []Asset{{Name: "other"}}}
	if _, err := AssetFor(r, "missing.tar.gz", Platform{}); err == nil {
		t.Fatal("missing asset accepted")
	}
}
