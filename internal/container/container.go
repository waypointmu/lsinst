package container

import (
	"archive/tar"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/waypointmu/lsinst/internal/lua"
)

const (
	magic       = "LSINSTC1"
	footerSize  = 64
	manifestRel = "__lsinst__/manifest.json"
	guiRel      = "__lsinst__/lsinst-gui"
)

type ManifestComponent struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Description        string   `json:"description,omitempty"`
	Group              string   `json:"group,omitempty"`
	Parent             string   `json:"parent,omitempty"`
	Version            string   `json:"version"`
	Default            bool     `json:"default"`
	Required           bool     `json:"required"`
	RequiresGUI        bool     `json:"requires_gui"`
	RequiresComponents []string `json:"requires_components,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
}

type NativeEntry struct {
	Component string   `json:"component"`
	Format    string   `json:"format"`
	Distro    string   `json:"distro,omitempty"`
	Arch      string   `json:"arch"`
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	File      string   `json:"file"`
	URL       string   `json:"url,omitempty"`
	Size      int64    `json:"size"`
	SHA256    string   `json:"sha256"`
	Depends   []string `json:"depends,omitempty"`
}

type NativeManifest struct {
	Packages []NativeEntry `json:"packages"`
}

type Manifest struct {
	Format     int                 `json:"format"`
	App        string              `json:"app"`
	Name       string              `json:"name"`
	Version    string              `json:"version"`
	Platform   string              `json:"platform"`
	GUI        bool                `json:"gui"`
	Components []ManifestComponent `json:"components"`
	Native     []NativeEntry       `json:"native,omitempty"`
}

type Options struct {
	PackageDir    string
	Script        string
	Out           string
	Runtime       string
	GUI           string
	NativeDir     string
	NativeURLBase string
	Platform      string
	Force         bool
}

type Result struct {
	Path     string
	SHA256   string
	Size     int64
	Manifest Manifest
}

func Build(opt Options) (*Result, error) {
	if opt.PackageDir == "" {
		return nil, fmt.Errorf("container: package directory is required")
	}
	if opt.Out == "" {
		return nil, fmt.Errorf("container: output path is required")
	}
	pkg, err := filepath.Abs(opt.PackageDir)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(pkg); err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, fmt.Errorf("container: package path is not a directory: %s", pkg)
	}
	scriptPath := opt.Script
	if scriptPath == "" {
		scriptPath = filepath.Join(pkg, "installer.lua")
	}
	scriptPath, err = filepath.Abs(scriptPath)
	if err != nil {
		return nil, err
	}
	if !within(pkg, scriptPath) {
		return nil, fmt.Errorf("container: installer script must be inside the package directory")
	}
	if filepath.Base(scriptPath) != "installer.lua" {
		return nil, fmt.Errorf("container: installer script must be named installer.lua")
	}
	script, err := lua.Load(scriptPath, nil)
	if err != nil {
		return nil, err
	}
	defer script.Close()
	if len(script.Product.Components) == 0 {
		return nil, fmt.Errorf("container: installer has no components")
	}

	runtimePath, err := filepath.Abs(opt.Runtime)
	if err != nil {
		return nil, err
	}
	runtimePlatform, err := linuxELF(runtimePath)
	if err != nil {
		return nil, fmt.Errorf("container: runtime: %w", err)
	}
	platform := strings.TrimSpace(opt.Platform)
	if platform == "" {
		platform = runtimePlatform
	}
	if platform != runtimePlatform {
		return nil, fmt.Errorf("container: runtime is %s but target is %s", runtimePlatform, platform)
	}
	if alreadyPacked(runtimePath) {
		return nil, fmt.Errorf("container: runtime already contains a container: %s", runtimePath)
	}
	guiAbs := ""
	if opt.GUI != "" {
		guiAbs, err = filepath.Abs(opt.GUI)
		if err != nil {
			return nil, err
		}
		guiPlatform, err := linuxELF(guiAbs)
		if err != nil {
			return nil, fmt.Errorf("container: gui: %w", err)
		}
		if guiPlatform != platform {
			return nil, fmt.Errorf("container: gui is %s but target is %s", guiPlatform, platform)
		}
	}
	nativeDir := ""
	if opt.NativeDir != "" {
		nativeDir, err = filepath.Abs(opt.NativeDir)
		if err != nil {
			return nil, err
		}
		if fi, err := os.Stat(nativeDir); err != nil {
			return nil, err
		} else if !fi.IsDir() {
			return nil, fmt.Errorf("container: native artifacts path is not a directory: %s", nativeDir)
		}
	}

	meta := script.Product.Meta
	manifest := Manifest{
		Format:   1,
		App:      meta.ID,
		Name:     meta.Name,
		Version:  meta.Version,
		Platform: platform,
		GUI:      guiAbs != "",
	}
	for _, c := range script.Product.Components {
		v := c.Source.Version
		if v == "" {
			v = meta.Version
		}
		manifest.Components = append(manifest.Components, ManifestComponent{
			ID:                 c.ID,
			Title:              c.Title,
			Description:        c.Description,
			Group:              c.Group,
			Parent:             c.Parent,
			Version:            v,
			Default:            c.Default,
			Required:           c.Required,
			RequiresGUI:        c.RequiresGUI,
			RequiresComponents: c.RequiresComponents,
			Scopes:             c.Scopes,
		})
	}

	out, err := filepath.Abs(opt.Out)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(out); err == nil && !opt.Force {
		return nil, fmt.Errorf("container: output already exists: %s (use --force)", out)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return nil, err
	}

	tarFile, err := os.CreateTemp("", "lsinst-container-*.tar")
	if err != nil {
		return nil, err
	}
	tarName := tarFile.Name()
	defer os.Remove(tarName)
	native, err := writeTar(tarFile, pkg, out, guiAbs, nativeDir, opt.NativeURLBase, manifest)
	if err != nil {
		tarFile.Close()
		return nil, err
	}
	manifest.Native = native
	if err := tarFile.Close(); err != nil {
		return nil, err
	}
	tarInfo, err := os.Stat(tarName)
	if err != nil {
		return nil, err
	}
	compressed, err := os.CreateTemp("", "lsinst-container-*.zst")
	if err != nil {
		return nil, err
	}
	compName := compressed.Name()
	defer os.Remove(compName)
	zw, err := zstd.NewWriter(compressed, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderCRC(true))
	if err != nil {
		compressed.Close()
		return nil, err
	}
	tf, err := os.Open(tarName)
	if err != nil {
		zw.Close()
		compressed.Close()
		return nil, err
	}
	if _, err := io.Copy(zw, tf); err != nil {
		tf.Close()
		zw.Close()
		compressed.Close()
		return nil, err
	}
	tf.Close()
	if err := zw.Close(); err != nil {
		compressed.Close()
		return nil, err
	}
	if err := compressed.Sync(); err != nil {
		compressed.Close()
		return nil, err
	}
	if err := compressed.Close(); err != nil {
		return nil, err
	}
	compInfo, err := os.Stat(compName)
	if err != nil {
		return nil, err
	}
	sum, err := fileSHA256(compName)
	if err != nil {
		return nil, err
	}

	tmp, err := os.CreateTemp(filepath.Dir(out), ".lsinst-container-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := copyFile(tmp, runtimePath); err != nil {
		tmp.Close()
		return nil, err
	}
	cf, err := os.Open(compName)
	if err != nil {
		tmp.Close()
		return nil, err
	}
	if _, err := io.Copy(tmp, cf); err != nil {
		cf.Close()
		tmp.Close()
		return nil, err
	}
	cf.Close()
	footer := make([]byte, footerSize)
	copy(footer[0:8], magic)
	binary.LittleEndian.PutUint32(footer[8:12], 1)
	binary.LittleEndian.PutUint32(footer[12:16], 0)
	binary.LittleEndian.PutUint64(footer[16:24], uint64(compInfo.Size()))
	binary.LittleEndian.PutUint64(footer[24:32], uint64(tarInfo.Size()))
	raw, err := hex.DecodeString(sum)
	if err != nil {
		tmp.Close()
		return nil, err
	}
	copy(footer[32:64], raw)
	if _, err := tmp.Write(footer); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if opt.Force {
		_ = os.Remove(out)
	}
	if err := os.Rename(tmpName, out); err != nil {
		return nil, err
	}
	outSum, size, err := fileDigest(out)
	if err != nil {
		return nil, err
	}
	return &Result{Path: out, SHA256: outSum, Size: size, Manifest: manifest}, nil
}

func writeTar(w io.Writer, pkg, out, gui, nativeDir, nativeURLBase string, manifest Manifest) ([]NativeEntry, error) {
	tw := tar.NewWriter(w)
	skipNative := ""
	if nativeDir != "" && within(pkg, nativeDir) {
		if rel, err := filepath.Rel(pkg, nativeDir); err == nil {
			skipNative = filepath.Clean(rel)
		}
	}
	walkErr := filepath.WalkDir(pkg, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == pkg {
			return nil
		}
		rel, err := filepath.Rel(pkg, path)
		if err != nil {
			return err
		}
		if skipNative != "" && (rel == skipNative || strings.HasPrefix(rel, skipNative+string(filepath.Separator))) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(rel, "__lsinst__") {
			return fmt.Errorf("container: package contains reserved path %s", rel)
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if abs == out {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return addTarPath(tw, path, filepath.ToSlash(rel), info)
	})
	if walkErr != nil {
		tw.Close()
		return nil, walkErr
	}
	if gui != "" {
		info, err := os.Stat(gui)
		if err != nil {
			tw.Close()
			return nil, err
		}
		if err := addTarPath(tw, gui, guiRel, info); err != nil {
			tw.Close()
			return nil, err
		}
	}
	var native []NativeEntry
	if nativeDir != "" {
		body, err := os.ReadFile(filepath.Join(nativeDir, "manifest.json"))
		if err != nil {
			tw.Close()
			return nil, fmt.Errorf("container: native manifest: %w", err)
		}
		var nm NativeManifest
		if err := json.Unmarshal(body, &nm); err != nil {
			tw.Close()
			return nil, fmt.Errorf("container: native manifest: %w", err)
		}
		for _, entry := range nm.Packages {
			if nativeURLBase != "" {
				entry.URL = strings.TrimRight(nativeURLBase, "/") + "/" + filepath.ToSlash(entry.File)
				native = append(native, entry)
				continue
			}
			src := filepath.Join(nativeDir, filepath.FromSlash(entry.File))
			info, err := os.Stat(src)
			if err != nil {
				tw.Close()
				return nil, err
			}
			dest := "__lsinst__/native/" + entry.Format + "/" + filepath.Base(src)
			if err := addTarPath(tw, src, dest, info); err != nil {
				tw.Close()
				return nil, err
			}
			entry.File = dest
			native = append(native, entry)
		}
	}
	manifest.Native = native
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		tw.Close()
		return nil, err
	}
	hdr := &tar.Header{Name: manifestRel, Mode: 0o644, Size: int64(len(body) + 1), ModTime: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC), Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		tw.Close()
		return nil, err
	}
	if _, err := tw.Write(append(body, '\n')); err != nil {
		tw.Close()
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return native, nil
}

func addTarPath(tw *tar.Writer, path, name string, info fs.FileInfo) error {
	if name == "" || name == "." {
		return nil
	}
	hdr, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	hdr.Name = name
	hdr.ModTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	hdr.Uid = 0
	hdr.Gid = 0
	hdr.Uname = ""
	hdr.Gname = ""
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		hdr.Linkname = target
		return tw.WriteHeader(hdr)
	}
	if info.IsDir() {
		return tw.WriteHeader(hdr)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("container: unsupported file type: %s", name)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

func linuxELF(path string) (string, error) {
	f, err := elf.Open(path)
	if err != nil {
		return "", fmt.Errorf("not a Linux ELF binary: %w", err)
	}
	defer f.Close()
	var arch string
	switch f.Machine {
	case elf.EM_X86_64:
		arch = "amd64"
	case elf.EM_AARCH64:
		arch = "arm64"
	default:
		return "", fmt.Errorf("unsupported ELF machine %s", f.Machine)
	}
	return "linux/" + arch, nil
}

func alreadyPacked(path string) bool {
	r, err := Open(path)
	if err != nil || r == nil {
		return false
	}
	r.Close()
	return true
}

func copyFile(dst *os.File, src string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(dst, f)
	return err
}

func fileSHA256(path string) (string, error) {
	sum, _, err := fileDigest(path)
	return sum, err
}

func fileDigest(path string) (string, int64, error) {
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

func within(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
