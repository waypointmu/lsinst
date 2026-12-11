package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/waypointmu/lsinst/internal/checksum"
	"github.com/waypointmu/lsinst/internal/semver"
)

type Platform struct {
	OS     string
	Arch   string
	Libc   string
	Distro string
}

func (p Platform) Label() string {
	return p.OS + "-" + p.Arch
}

type Asset struct {
	Name string
	URL  string
}

type Release struct {
	Tag          string
	Prerelease   bool
	Draft        bool
	Assets       []Asset
	DownloadBase string
}

func (r Release) Version() string {
	return strings.TrimSuffix(strings.TrimPrefix(r.Tag, "v"), "-rel")
}

var ErrNoRelease = errors.New("release: no matching release")

type Provider interface {
	Releases(ctx context.Context) ([]Release, error)
	Checksums(ctx context.Context, r Release, name string) (map[string]string, error)
}

type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

type GitHub struct {
	Repo        string
	APIBase     string
	WebBase     string
	ReleaseBase string
	HTTP        Doer
	UserAgent   string
}

func (g *GitHub) Releases(ctx context.Context) ([]Release, error) {
	apiBase := strings.TrimRight(g.APIBase, "/")
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	body, apiErr := g.get(ctx, fmt.Sprintf("%s/repos/%s/releases?per_page=50", apiBase, g.Repo), 4<<20)
	if apiErr == nil {
		rels, err := parseAPIReleases(body)
		if err == nil {
			return rels, nil
		}
		apiErr = err
	}
	rels, feedErr := g.feedReleases(ctx)
	if feedErr != nil {
		return nil, fmt.Errorf("github: %v (feed: %v)", apiErr, feedErr)
	}
	return rels, nil
}

func (g *GitHub) Checksums(ctx context.Context, r Release, name string) (map[string]string, error) {
	url := ""
	if r.DownloadBase != "" {
		url = strings.TrimRight(r.DownloadBase, "/") + "/" + name
	} else {
		for _, a := range r.Assets {
			if a.Name == name {
				url = a.URL
				break
			}
		}
	}
	if url == "" {
		return nil, fmt.Errorf("github: release %s has no %s asset", r.Tag, name)
	}
	body, err := g.get(ctx, url, 1<<20)
	if err != nil {
		return nil, err
	}
	return checksum.Parse(strings.NewReader(string(body)))
}

type apiRelease struct {
	TagName    string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func parseAPIReleases(body []byte) ([]Release, error) {
	var in []apiRelease
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	out := make([]Release, 0, len(in))
	for _, r := range in {
		rel := Release{Tag: r.TagName, Prerelease: r.Prerelease, Draft: r.Draft}
		for _, a := range r.Assets {
			rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.URL})
		}
		out = append(out, rel)
	}
	return out, nil
}

var feedTag = regexp.MustCompile(`<id>tag:github\.com,2008:Repository/[0-9]+/([^<]+)</id>`)

func (g *GitHub) feedReleases(ctx context.Context) ([]Release, error) {
	web := strings.TrimRight(g.WebBase, "/")
	if web == "" {
		web = "https://github.com"
	}
	body, err := g.get(ctx, fmt.Sprintf("%s/%s/releases.atom", web, g.Repo), 4<<20)
	if err != nil {
		return nil, err
	}
	var out []Release
	for _, m := range feedTag.FindAllSubmatch(body, -1) {
		tag := string(m[1])
		v, err := semver.Parse(tag)
		if err != nil {
			continue
		}
		base := ""
		if g.ReleaseBase != "" {
			base = strings.TrimRight(g.ReleaseBase, "/") + "/" + tag
		} else {
			base = fmt.Sprintf("%s/%s/releases/download/%s", web, g.Repo, tag)
		}
		out = append(out, Release{Tag: tag, Prerelease: v.IsPrerelease(), DownloadBase: base})
	}
	if len(out) == 0 {
		return nil, ErrNoRelease
	}
	return out, nil
}

func (g *GitHub) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	ua := g.UserAgent
	if ua == "" {
		ua = "lsinst"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/vnd.github+json, application/octet-stream, */*")
	doer := g.HTTP
	if doer == nil {
		doer = http.DefaultClient
	}
	resp, err := doer.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github: %s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("github: %s: response too large", url)
	}
	return body, nil
}

type Path struct {
	Dir       string
	Version   string
	AssetName string
}

func (p *Path) Releases(ctx context.Context) ([]Release, error) {
	version := strings.TrimSuffix(strings.TrimPrefix(p.Version, "v"), "-rel")
	if version == "" {
		version = "0.0.0"
	}
	tag := "v" + version + "-rel"
	dir := filepath.Clean(p.Dir)
	return []Release{{
		Tag:          tag,
		Assets:       []Asset{{Name: p.AssetName, URL: filepath.Join(dir, p.AssetName)}},
		DownloadBase: dir,
	}}, nil
}

func (p *Path) Checksums(ctx context.Context, r Release, name string) (map[string]string, error) {
	f, err := os.Open(filepath.Join(filepath.Clean(p.Dir), name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return checksum.Parse(f)
}

func PickLatest(rels []Release, channel string) (Release, error) {
	if channel == "" {
		channel = "stable"
	}
	var best Release
	var bestV semver.Version
	found := false
	for _, r := range rels {
		if r.Draft {
			continue
		}
		v, err := semver.Parse(r.Tag)
		if err != nil {
			continue
		}
		pre := r.Prerelease || v.IsPrerelease()
		switch channel {
		case "stable":
			if pre {
				continue
			}
		case "beta":
			if pre && (len(v.Pre) == 0 || v.Pre[0] != "beta") {
				continue
			}
		case "alpha", "newest":
		default:
			return Release{}, fmt.Errorf("release: unknown channel %q", channel)
		}
		if !found || v.Compare(bestV) > 0 {
			best, bestV, found = r, v, true
		}
	}
	if !found {
		return Release{}, ErrNoRelease
	}
	return best, nil
}

func FindVersion(rels []Release, version string) (Release, error) {
	want, err := semver.Parse(version)
	if err != nil {
		return Release{}, err
	}
	for _, r := range rels {
		got, err := semver.Parse(r.Tag)
		if err != nil {
			continue
		}
		if got.Compare(want) == 0 {
			return r, nil
		}
	}
	return Release{}, fmt.Errorf("release: version %s not found", version)
}

func AssetFor(r Release, template string, p Platform) (Asset, error) {
	if template == "" {
		return Asset{}, fmt.Errorf("release: no asset template")
	}
	name := RenderAsset(template, r.Version(), p)
	for _, a := range r.Assets {
		if a.Name == name {
			return a, nil
		}
	}
	if r.DownloadBase != "" {
		return Asset{Name: name, URL: strings.TrimRight(r.DownloadBase, "/") + "/" + name}, nil
	}
	names := make([]string, 0, len(r.Assets))
	for _, a := range r.Assets {
		names = append(names, a.Name)
	}
	return Asset{}, fmt.Errorf("release %s has no asset %q (available: %s)", r.Tag, name, strings.Join(names, ", "))
}

func RenderAsset(template, version string, p Platform) string {
	repl := strings.NewReplacer(
		"{version}", version,
		"{os}", p.OS,
		"{arch}", p.Arch,
		"{libc}", p.Libc,
		"{distro}", p.Distro,
	)
	out := repl.Replace(template)
	if strings.Contains(out, "%s") {
		out = strings.Replace(out, "%s", version, 1)
		out = strings.Replace(out, "%s", p.Label(), 1)
	}
	return out
}
