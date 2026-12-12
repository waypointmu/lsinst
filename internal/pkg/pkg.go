package pkg

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/goreleaser/nfpm/v2"
	_ "github.com/goreleaser/nfpm/v2/apk"
	_ "github.com/goreleaser/nfpm/v2/arch"
	_ "github.com/goreleaser/nfpm/v2/deb"
	"github.com/goreleaser/nfpm/v2/files"
	_ "github.com/goreleaser/nfpm/v2/rpm"
)

type File struct {
	Source      string
	Destination string
	Type        string
}

type Spec struct {
	Name        string
	Arch        string
	Platform    string
	Version     string
	Release     string
	Section     string
	Priority    string
	Maintainer  string
	Description string
	Vendor      string
	Homepage    string
	License     string
	Depends     []string
	Files       []File
}

type Result struct {
	Path   string
	SHA256 string
	Size   int64
}

func Build(format string, spec Spec, out string) (*Result, error) {
	packager, err := nfpm.Get(format)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}
	contents := make(files.Contents, 0, len(spec.Files))
	for _, f := range spec.Files {
		if _, err := os.Stat(f.Source); err != nil {
			return nil, fmt.Errorf("package file %s: %w", f.Source, err)
		}
		contents = append(contents, &files.Content{
			Source:      f.Source,
			Destination: f.Destination,
			Type:        f.Type,
		})
	}
	info := &nfpm.Info{
		Name:          spec.Name,
		Arch:          spec.Arch,
		Platform:      spec.Platform,
		Version:       spec.Version,
		VersionSchema: "none",
		Release:       spec.Release,
		Section:       spec.Section,
		Priority:      spec.Priority,
		Maintainer:    spec.Maintainer,
		Description:   spec.Description,
		Vendor:        spec.Vendor,
		Homepage:      spec.Homepage,
		License:       spec.License,
		MTime:         time.Unix(315532800, 0).UTC(),
		Overridables: nfpm.Overridables{
			Depends:  spec.Depends,
			Contents: contents,
		},
	}
	f, err := os.Create(out)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(out)
		}
	}()
	if err := packager.Package(info, f); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	ok = true
	sum, size, err := digest(out)
	if err != nil {
		return nil, err
	}
	return &Result{Path: out, SHA256: sum, Size: size}, nil
}

func digest(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
