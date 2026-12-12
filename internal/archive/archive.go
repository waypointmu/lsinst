package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxEntries = 100000
	maxTotal   = int64(2 << 30)
)

func Extract(src, dest string) ([]string, error) {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	lower := strings.ToLower(src)
	switch {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return extractTar(src, dest, true)
	case strings.HasSuffix(lower, ".tar"):
		return extractTar(src, dest, false)
	case strings.HasSuffix(lower, ".zip"):
		return extractZip(src, dest)
	default:
		return nil, fmt.Errorf("archive: unsupported format: %s", filepath.Base(src))
	}
}

func extractTar(src, dest string, gz bool) ([]string, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var r io.Reader = f
	if gz {
		gr, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gr.Close()
		r = gr
	}

	tr := tar.NewReader(r)
	var out []string
	var total int64
	entries := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		entries++
		if entries > maxEntries {
			return nil, fmt.Errorf("archive: too many entries")
		}
		target, err := safeJoin(dest, h.Name)
		if err != nil {
			return nil, err
		}
		if target == dest {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(h.Mode).Perm()); err != nil {
				return nil, err
			}
		case tar.TypeReg, tar.TypeRegA:
			total += h.Size
			if total > maxTotal {
				return nil, fmt.Errorf("archive: extracted size too large")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			mode := os.FileMode(h.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return nil, err
			}
			if _, err := io.Copy(outFile, io.LimitReader(tr, h.Size)); err != nil {
				outFile.Close()
				return nil, err
			}
			if err := outFile.Close(); err != nil {
				return nil, err
			}
			if err := os.Chmod(target, mode); err != nil {
				return nil, err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			if !within(dest, filepath.Join(filepath.Dir(target), h.Linkname)) {
				return nil, fmt.Errorf("archive: symlink escapes destination: %s -> %s", h.Name, h.Linkname)
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return nil, err
			}
		case tar.TypeLink:
			linkTarget, err := safeJoin(dest, h.Linkname)
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			if err := os.Link(linkTarget, target); err != nil {
				return nil, err
			}
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return nil, fmt.Errorf("archive: unsupported entry type for %s", h.Name)
		default:
			return nil, fmt.Errorf("archive: unsupported entry type %d for %s", h.Typeflag, h.Name)
		}
		out = append(out, target)
	}
	return out, nil
}

func extractZip(src, dest string) ([]string, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return ExtractZipReader(&zr.Reader, dest)
}

func ExtractZipReader(zr *zip.Reader, dest string) ([]string, error) {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	var out []string
	var total int64
	if len(zr.File) > maxEntries {
		return nil, fmt.Errorf("archive: too many entries")
	}
	for _, f := range zr.File {
		target, err := safeJoin(dest, f.Name)
		if err != nil {
			return nil, err
		}
		if target == dest {
			continue
		}
		info := f.FileInfo()
		if info.IsDir() {
			if err := os.MkdirAll(target, info.Mode().Perm()); err != nil {
				return nil, err
			}
			out = append(out, target)
			continue
		}
		total += int64(f.UncompressedSize64)
		if total > maxTotal {
			return nil, fmt.Errorf("archive: extracted size too large")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			body, err := io.ReadAll(io.LimitReader(rc, 4096))
			rc.Close()
			if err != nil {
				return nil, err
			}
			link := string(body)
			if !within(dest, filepath.Join(filepath.Dir(target), link)) {
				return nil, fmt.Errorf("archive: symlink escapes destination: %s -> %s", f.Name, link)
			}
			if err := os.Symlink(link, target); err != nil {
				return nil, err
			}
			out = append(out, target)
			continue
		}
		mode := info.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return nil, err
		}
		if _, err := io.Copy(outFile, io.LimitReader(rc, int64(f.UncompressedSize64))); err != nil {
			outFile.Close()
			rc.Close()
			return nil, err
		}
		rc.Close()
		if err := outFile.Close(); err != nil {
			return nil, err
		}
		if err := os.Chmod(target, mode); err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	return out, nil
}

func safeJoin(dest, name string) (string, error) {
	name = filepath.Clean(name)
	if name == "." || name == "" {
		return dest, nil
	}
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("archive: absolute path: %s", name)
	}
	target := filepath.Join(dest, name)
	if !within(dest, target) {
		return "", fmt.Errorf("archive: path escapes destination: %s", name)
	}
	return target, nil
}

func within(base, target string) bool {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
