package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/lsinst/internal/checksum"
)

type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

type Client struct {
	HTTP      Doer
	MaxSize   int64
	UserAgent string
	CacheDir  string
	Offline   bool
	AllowHTTP bool
}

func (c *Client) Download(ctx context.Context, source, dest, wantSHA string) (string, error) {
	if dest == "" {
		f, err := os.CreateTemp("", "lsinst-download-*")
		if err != nil {
			return "", err
		}
		dest = f.Name()
		f.Close()
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}

	if wantSHA != "" && c.CacheDir != "" {
		cache := filepath.Join(c.CacheDir, strings.ToLower(wantSHA))
		if _, err := os.Stat(cache); err == nil {
			if err := copyFile(cache, dest); err != nil {
				return "", err
			}
			if err := checksum.VerifyFile(dest, wantSHA); err != nil {
				return "", err
			}
			return dest, nil
		}
	}

	if local, ok := localPath(source); ok {
		if err := copyFile(local, dest); err != nil {
			return "", err
		}
	} else {
		if c.Offline {
			return "", fmt.Errorf("fetch: offline and %s is not cached", source)
		}
		if err := c.downloadHTTP(ctx, source, dest); err != nil {
			return "", err
		}
	}

	if wantSHA != "" {
		if err := checksum.VerifyFile(dest, wantSHA); err != nil {
			return "", err
		}
		if c.CacheDir != "" {
			if err := os.MkdirAll(c.CacheDir, 0o755); err == nil {
				_ = copyFile(dest, filepath.Join(c.CacheDir, strings.ToLower(wantSHA)))
			}
		}
	}
	return dest, nil
}

func (c *Client) downloadHTTP(ctx context.Context, source, dest string) error {
	u, err := url.Parse(source)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !c.AllowHTTP && !isLoopback(u.Hostname()) {
			return fmt.Errorf("fetch: refusing plain HTTP for %s", u.Host)
		}
	default:
		return fmt.Errorf("fetch: unsupported scheme %q", u.Scheme)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return err
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "lsinst"
	}
	req.Header.Set("User-Agent", ua)
	doer := c.HTTP
	if doer == nil {
		doer = http.DefaultClient
	}
	resp, err := doer.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch: %s: %s", source, resp.Status)
	}
	limit := c.MaxSize
	if limit <= 0 {
		limit = 200 << 20
	}
	tmp := dest + ".part"
	_ = os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	n, err := io.Copy(f, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("fetch: %s exceeds %d bytes", source, limit)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	ok = true
	return nil
}

func (c *Client) Bytes(ctx context.Context, source string) ([]byte, error) {
	if local, ok := localPath(source); ok {
		return os.ReadFile(local)
	}
	if c.Offline {
		return nil, fmt.Errorf("fetch: offline")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	ua := c.UserAgent
	if ua == "" {
		ua = "lsinst"
	}
	req.Header.Set("User-Agent", ua)
	doer := c.HTTP
	if doer == nil {
		doer = http.DefaultClient
	}
	resp, err := doer.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch: %s: %s", source, resp.Status)
	}
	limit := c.MaxSize
	if limit <= 0 {
		limit = 200 << 20
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("fetch: response too large")
	}
	return body, nil
}

func localPath(source string) (string, bool) {
	if strings.HasPrefix(source, "file://") {
		u, err := url.Parse(source)
		if err != nil {
			return "", false
		}
		return u.Path, true
	}
	if strings.Contains(source, "://") {
		return "", false
	}
	return source, true
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	_ = os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			out.Close()
			os.Remove(tmp)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	ok = true
	return nil
}

func isLoopback(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	return strings.HasPrefix(host, "127.")
}

func Sum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
