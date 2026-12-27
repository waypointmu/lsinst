package container

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

type Entry struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Mode string `json:"mode"`
	Size int64  `json:"size"`
	Link string `json:"link,omitempty"`
}

type Reader struct {
	f        *os.File
	path     string
	offset   int64
	compLen  uint64
	rawLen   uint64
	checksum string
	verified bool
}

func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	size, err := unsignedSize(f, fi.Size())
	if err != nil {
		f.Close()
		return nil, err
	}
	if size < footerSize {
		f.Close()
		return nil, nil
	}
	footer := make([]byte, footerSize)
	if _, err := f.ReadAt(footer, size-footerSize); err != nil {
		f.Close()
		return nil, err
	}
	if string(footer[0:8]) != magic {
		f.Close()
		return nil, nil
	}
	version := binary.LittleEndian.Uint32(footer[8:12])
	if version != 1 {
		f.Close()
		return nil, fmt.Errorf("container: unsupported format version %d", version)
	}
	compLen := binary.LittleEndian.Uint64(footer[16:24])
	rawLen := binary.LittleEndian.Uint64(footer[24:32])
	offset := size - footerSize - int64(compLen)
	if offset < 0 {
		f.Close()
		return nil, fmt.Errorf("container: invalid payload length")
	}
	return &Reader{
		f: f, path: path, offset: offset, compLen: compLen, rawLen: rawLen,
		checksum: hex.EncodeToString(footer[32:64]),
	}, nil
}

// unsignedSize is the file's size without a release signature at its end
// ([block][8 hex digits: its length]"WPMUSIG1", written by scripts/elfsig.sh).
func unsignedSize(f io.ReaderAt, size int64) (int64, error) {
	var t [16]byte
	if size < int64(len(t)) {
		return size, nil
	}
	if _, err := f.ReadAt(t[:], size-int64(len(t))); err != nil {
		return 0, err
	}
	if string(t[8:]) != "WPMUSIG1" {
		return size, nil
	}
	n, err := strconv.ParseUint(string(t[:8]), 16, 32)
	if err != nil || int64(n) > size-int64(len(t)) {
		return 0, fmt.Errorf("container: damaged signature at the end of the file")
	}
	return size - int64(len(t)) - int64(n), nil
}

func OpenSelf() (*Reader, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return nil, err
	}
	return Open(exe)
}

func (r *Reader) Close() error {
	if r == nil || r.f == nil {
		return nil
	}
	return r.f.Close()
}

func (r *Reader) section() *io.SectionReader {
	return io.NewSectionReader(r.f, r.offset, int64(r.compLen))
}

func (r *Reader) verify() error {
	if r.verified {
		return nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, r.section()); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != r.checksum {
		return fmt.Errorf("container: checksum mismatch; the installer file is damaged, download it again")
	}
	r.verified = true
	return nil
}

func (r *Reader) stream() (*zstd.Decoder, *tar.Reader, error) {
	if err := r.verify(); err != nil {
		return nil, nil, err
	}
	zr, err := zstd.NewReader(r.section())
	if err != nil {
		return nil, nil, err
	}
	return zr, tar.NewReader(zr), nil
}

func (r *Reader) Manifest() (Manifest, error) {
	zr, tr, err := r.stream()
	if err != nil {
		return Manifest{}, err
	}
	defer zr.Close()
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return Manifest{}, fmt.Errorf("container: manifest not found")
		}
		if err != nil {
			return Manifest{}, err
		}
		if h.Name != manifestRel {
			continue
		}
		var m Manifest
		if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&m); err != nil {
			return Manifest{}, err
		}
		return m, nil
	}
}

func (r *Reader) Entries() ([]Entry, Manifest, error) {
	zr, tr, err := r.stream()
	if err != nil {
		return nil, Manifest{}, err
	}
	defer zr.Close()
	var entries []Entry
	var m Manifest
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, Manifest{}, err
		}
		e := Entry{Name: h.Name, Mode: fmt.Sprintf("%04o", h.Mode), Size: h.Size}
		switch h.Typeflag {
		case tar.TypeDir:
			e.Type = "dir"
		case tar.TypeSymlink:
			e.Type = "symlink"
			e.Link = h.Linkname
		case tar.TypeLink:
			e.Type = "hardlink"
			e.Link = h.Linkname
		default:
			e.Type = "file"
		}
		entries = append(entries, e)
		if h.Name == manifestRel {
			var buf bytes.Buffer
			if _, err := io.Copy(&buf, io.LimitReader(tr, 1<<20)); err != nil {
				return nil, Manifest{}, err
			}
			if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
				return nil, Manifest{}, err
			}
		} else {
			if _, err := io.Copy(io.Discard, tr); err != nil {
				return nil, Manifest{}, err
			}
		}
	}
	return entries, m, nil
}

func (r *Reader) ExtractTo(dir string) error {
	_, tr, err := r.stream()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := safeJoin(dir, h.Name)
		if err != nil {
			return err
		}
		if target == dir {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(h.Mode).Perm()); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(h.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			if err := os.Chmod(target, mode); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if filepath.IsAbs(h.Linkname) || !within(dir, filepath.Join(filepath.Dir(target), h.Linkname)) {
				return fmt.Errorf("container: symlink escapes extraction directory: %s", h.Name)
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}
		case tar.TypeLink:
			linkTarget, err := safeJoin(dir, h.Linkname)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Link(linkTarget, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("container: unsupported tar entry %q", h.Name)
		}
	}
}

func ExtractTemp() (string, func(), error) {
	base := tempBase()
	cleanupStale(base, 24*time.Hour)
	root, err := os.MkdirTemp(base, "lsinst-run-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(root) }
	r, err := OpenSelf()
	if err != nil {
		cleanup()
		return "", nil, err
	}
	if r == nil {
		cleanup()
		return "", nil, fmt.Errorf("no embedded container")
	}
	defer r.Close()
	if err := r.ExtractTo(root); err != nil {
		cleanup()
		return "", nil, err
	}
	return root, cleanup, nil
}

// tempBase picks a private directory that can run programs: the runtime dir if
// it allows execution, else a cache directory in the user's home, else the system
// temp directory.
func tempBase() string {
	var candidates []string
	if v := os.Getenv("XDG_RUNTIME_DIR"); v != "" {
		candidates = append(candidates, v)
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".cache", "lsinst", "run"))
	}
	candidates = append(candidates, os.TempDir())
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			continue
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		if noExec(dir) {
			continue
		}
		return dir
	}
	return os.TempDir()
}

func safeJoin(base, name string) (string, error) {
	name = filepath.Clean(name)
	if name == "." || name == "" {
		return base, nil
	}
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("container: absolute path: %s", name)
	}
	target := filepath.Join(base, name)
	if !within(base, target) {
		return "", fmt.Errorf("container: path escapes extraction directory: %s", name)
	}
	return target, nil
}

func cleanupStale(base string, olderThan time.Duration) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-olderThan)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "lsinst-run-") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(base, e.Name()))
	}
}
