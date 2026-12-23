package record

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/waypointmu/lsinst/internal/layout"
)

type Format string

const FormatV1 Format = "lsi-1"

type Scope string

const (
	ScopeUser   Scope = "user"
	ScopeGlobal Scope = "global"
	ScopeStaged Scope = "staged"
)

func (s Scope) Valid() bool {
	switch s {
	case ScopeUser, ScopeGlobal, ScopeStaged:
		return true
	}
	return false
}

type Method string

const (
	MethodTar      Method = "tar"
	MethodFiles    Method = "files"
	MethodDeb      Method = "deb"
	MethodRPM      Method = "rpm"
	MethodPacman   Method = "pacman"
	MethodAPK      Method = "apk"
	MethodAppImage Method = "appimage"
	MethodBrew     Method = "brew"
	MethodNative   Method = "native"
)

func (m Method) Valid() bool {
	switch m {
	case MethodTar, MethodFiles, MethodDeb, MethodRPM, MethodPacman, MethodAPK,
		MethodAppImage, MethodBrew, MethodNative:
		return true
	}
	return false
}

func (m Method) RequiresFiles() bool {
	switch m {
	case MethodTar, MethodFiles, MethodAppImage:
		return true
	}
	return false
}

type UpdatePolicy string

const (
	UpdateSelf           UpdatePolicy = "self"
	UpdatePackageManager UpdatePolicy = "package_manager"
	UpdateManual         UpdatePolicy = "manual"
	UpdateNone           UpdatePolicy = "none"
)

func (p UpdatePolicy) Valid() bool {
	switch p {
	case UpdateSelf, UpdatePackageManager, UpdateManual, UpdateNone:
		return true
	}
	return false
}

type FileType string

const (
	FileRegular FileType = "file"
	FileSymlink FileType = "symlink"
	FileDir     FileType = "dir"
)

func (t FileType) Valid() bool {
	switch t {
	case FileRegular, FileSymlink, FileDir:
		return true
	}
	return false
}

type PathStatus string

const (
	PathAdded          PathStatus = "added"
	PathAlreadyPresent PathStatus = "already_present"
	PathDeclined       PathStatus = "declined"
	PathUnsupported    PathStatus = "unsupported"
	PathFailed         PathStatus = "failed"
)

func (s PathStatus) Valid() bool {
	switch s {
	case PathAdded, PathAlreadyPresent, PathDeclined, PathUnsupported, PathFailed:
		return true
	}
	return false
}

type Source struct {
	Provider string `json:"provider,omitempty"`
	Repo     string `json:"repo,omitempty"`
	Path     string `json:"path,omitempty"`
	URL      string `json:"url,omitempty"`
	Tag      string `json:"tag,omitempty"`
	Asset    string `json:"asset,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
}

type Component struct {
	ID      string  `json:"id"`
	Version string  `json:"version"`
	Source  *Source `json:"source,omitempty"`
}

type FileEntry struct {
	Type   FileType `json:"type"`
	Path   string   `json:"path"`
	Target string   `json:"target,omitempty"`
	SHA256 string   `json:"sha256,omitempty"`
	Mode   string   `json:"mode,omitempty"`
	Size   int64    `json:"size,omitempty"`
	// Config marks a file the person may edit (an administrator's startup file, say): an install does
	// not overwrite one that is there, and removing the install leaves it when it was changed.
	Config bool `json:"config,omitempty"`
}

type PathEntry struct {
	Dir         string     `json:"dir"`
	Shell       string     `json:"shell,omitempty"`
	Profile     string     `json:"profile,omitempty"`
	Marker      string     `json:"marker,omitempty"`
	Digest      string     `json:"digest,omitempty"`
	CreatedFile bool       `json:"created_file,omitempty"`
	Backup      string     `json:"backup,omitempty"`
	Status      PathStatus `json:"status"`
}

type Integration struct {
	Desktop     []string    `json:"desktop,omitempty"`
	Icons       []string    `json:"icons,omitempty"`
	Services    []string    `json:"services,omitempty"`
	PathEntries []PathEntry `json:"path_entries,omitempty"`
	Env         []string    `json:"env,omitempty"`
}

type Record struct {
	Format       Format            `json:"format"`
	App          string            `json:"app"`
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Scope        Scope             `json:"scope"`
	Method       Method            `json:"method"`
	ManagedBy    *string           `json:"managed_by"`
	UpdatePolicy UpdatePolicy      `json:"update_policy"`
	Channel      string            `json:"channel,omitempty"`
	Prefix       string            `json:"prefix"`
	Layout       layout.Kind       `json:"layout,omitempty"`
	Paths        map[string]string `json:"paths"`
	Source       *Source           `json:"source,omitempty"`
	Components   []Component       `json:"components"`
	Files        []FileEntry       `json:"files,omitempty"`
	// Uninstall are commands the installer asked to have run, in order, when this is uninstalled (before its
	// files are removed): for what the install put somewhere the record has no file entry for.
	Uninstall   []Command   `json:"uninstall,omitempty"`
	Integration Integration `json:"integration"`
	// Selection is what was chosen at install, so a later run (update, repair, change) starts from it.
	Selection *Selection `json:"selection,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	Generator string     `json:"generator,omitempty"`
	Previous  *Record    `json:"previous,omitempty"`
}

// Selection is the person's choices at install: the components that went in (dependencies included), the values of the
// script's options they set, and whether PATH was to be changed (nil: not asked, the default).
type Selection struct {
	Components []string          `json:"components,omitempty"`
	Options    map[string]string `json:"options,omitempty"`
	AddPath    *bool             `json:"add_path,omitempty"`
	// Offered are the ids of the components the installer offered at that time, chosen or not (those that could
	// be installed on this system). An update adds a default component that is not here. Absent in older records:
	// then only Components count as offered.
	Offered []string `json:"offered_components,omitempty"`
}

// Command is one command to run, with the longest it may take.
type Command struct {
	Argv    []string `json:"argv"`
	Timeout string   `json:"timeout,omitempty"` // a duration like "60s"; empty is a minute
}

func (r Record) Validate() error {
	if r.Format != FormatV1 {
		return fmt.Errorf("record: unsupported format %q", r.Format)
	}
	if strings.TrimSpace(r.App) == "" {
		return fmt.Errorf("record: app is required")
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("record: name is required")
	}
	if strings.TrimSpace(r.Version) == "" {
		return fmt.Errorf("record: version is required")
	}
	if !r.Scope.Valid() {
		return fmt.Errorf("record: invalid scope %q", r.Scope)
	}
	if !r.Method.Valid() {
		return fmt.Errorf("record: invalid method %q", r.Method)
	}
	if !r.UpdatePolicy.Valid() {
		return fmt.Errorf("record: invalid update policy %q", r.UpdatePolicy)
	}
	if r.ManagedBy != nil && strings.TrimSpace(*r.ManagedBy) == "" {
		return fmt.Errorf("record: managed_by is empty")
	}
	if !validPath(r.Prefix) {
		return fmt.Errorf("record: prefix must be an absolute path: %q", r.Prefix)
	}
	if r.Layout != "" && !r.Layout.Valid() {
		return fmt.Errorf("record: invalid layout %q", r.Layout)
	}
	if r.Source != nil && r.Source.SHA256 != "" && !validSHA256(r.Source.SHA256) {
		return fmt.Errorf("record: invalid source sha256")
	}
	if len(r.Paths) == 0 {
		return fmt.Errorf("record: paths are required")
	}
	for name, p := range r.Paths {
		if name == "" || !validPath(p) {
			return fmt.Errorf("record: invalid path %q=%q", name, p)
		}
	}
	if len(r.Components) == 0 {
		return fmt.Errorf("record: components are required")
	}
	for _, c := range r.Components {
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("record: component id is required")
		}
		if strings.TrimSpace(c.Version) == "" {
			return fmt.Errorf("record: component version is required for %q", c.ID)
		}
	}
	if r.CreatedAt.IsZero() || r.UpdatedAt.IsZero() {
		return fmt.Errorf("record: created_at and updated_at are required")
	}
	if r.Method.RequiresFiles() && len(r.Files) == 0 {
		return fmt.Errorf("record: method %q requires files", r.Method)
	}
	for _, f := range r.Files {
		if !f.Type.Valid() {
			return fmt.Errorf("record: invalid file type %q", f.Type)
		}
		if !validPath(f.Path) {
			return fmt.Errorf("record: invalid file path %q", f.Path)
		}
		if f.Type == FileSymlink && strings.TrimSpace(f.Target) == "" {
			return fmt.Errorf("record: symlink %q has no target", f.Path)
		}
		if f.SHA256 != "" && !validSHA256(f.SHA256) {
			return fmt.Errorf("record: invalid sha256 for %q", f.Path)
		}
		if f.Size < 0 {
			return fmt.Errorf("record: negative size for %q", f.Path)
		}
	}
	for _, p := range r.Integration.PathEntries {
		if !p.Status.Valid() {
			return fmt.Errorf("record: invalid path status %q", p.Status)
		}
		if !validPath(p.Dir) {
			return fmt.Errorf("record: invalid PATH directory %q", p.Dir)
		}
		if p.Profile != "" && !validPath(p.Profile) {
			return fmt.Errorf("record: invalid PATH profile %q", p.Profile)
		}
	}
	return nil
}

func Save(path string, r Record) error {
	if err := r.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".lsi-record-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()

	if _, err := f.Write(b); err != nil {
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func Load(path string) (Record, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Record{}, err
	}
	var r Record
	if err := json.Unmarshal(b, &r); err != nil {
		return Record{}, fmt.Errorf("record: parse %s: %w", path, err)
	}
	if err := r.Validate(); err != nil {
		return Record{}, fmt.Errorf("record: %s: %w", path, err)
	}
	return r, nil
}

func RecordPath(stateDir, app string) (string, error) {
	if !validPath(stateDir) {
		return "", fmt.Errorf("record: state directory must be absolute: %q", stateDir)
	}
	name, err := safeName(app)
	if err != nil {
		return "", err
	}
	return filepath.Join(stateDir, "lsinst", "records", name+".json"), nil
}

func RegistryPath(stateDir string) (string, error) {
	if !validPath(stateDir) {
		return "", fmt.Errorf("record: state directory must be absolute: %q", stateDir)
	}
	return filepath.Join(stateDir, "lsinst", "registry.json"), nil
}

func safeName(app string) (string, error) {
	if strings.TrimSpace(app) == "" {
		return "", fmt.Errorf("record: app is required")
	}
	if app == "." || app == ".." {
		return "", fmt.Errorf("record: unsafe app name %q", app)
	}
	name := url.PathEscape(app)
	if name == "" || name == "." || name == ".." {
		return "", fmt.Errorf("record: unsafe app name %q", app)
	}
	return name, nil
}

func validPath(p string) bool {
	if p == "" || !filepath.IsAbs(p) {
		return false
	}
	if strings.ContainsAny(p, ":\n\r\t") {
		return false
	}
	for _, r := range p {
		if unicode.IsControl(r) {
			return false
		}
	}
	for _, part := range strings.Split(p, string(filepath.Separator)) {
		if part == ".." {
			return false
		}
	}
	return true
}

func validSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
