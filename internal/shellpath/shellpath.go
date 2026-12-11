package shellpath

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/waypointmu/lsinst/internal/record"
)

const (
	markerStart = "# >>> lsinst path >>>"
	markerEnd   = "# <<< lsinst path <<<"
	markerName  = "lsinst path"
)

type Target string

const (
	TargetAuto  Target = "auto"
	TargetLogin Target = "login"
	TargetRC    Target = "rc"
	TargetBoth  Target = "both"
	TargetFile  Target = "file"
)

type Request struct {
	Dir       string
	Shell     string
	Home      string
	Target    Target
	Profile   string
	DryRun    bool
	BackupDir string
}

type Result struct {
	Entries  []record.PathEntry
	Block    string
	Profiles []string
}

func NormalizeShell(shell string) string {
	shell = strings.TrimPrefix(filepath.Base(shell), "-")
	switch shell {
	case "bash":
		return "bash"
	case "zsh":
		return "zsh"
	case "fish":
		return "fish"
	case "sh", "dash", "ash", "busybox":
		return "sh"
	case "ksh", "mksh", "ksh93":
		return "ksh"
	case "csh", "tcsh":
		return "csh"
	}
	return shell
}

func Profile(shell, home string, target Target, explicit string) (string, error) {
	shell = NormalizeShell(shell)
	if target == "" || target == TargetAuto {
		target = TargetLogin
	}
	if target == TargetFile {
		if explicit == "" {
			return "", fmt.Errorf("shellpath: profile file is required")
		}
		if !filepath.IsAbs(explicit) {
			return "", fmt.Errorf("shellpath: profile must be absolute: %q", explicit)
		}
		return filepath.Clean(explicit), nil
	}
	if home == "" || !filepath.IsAbs(home) {
		return "", fmt.Errorf("shellpath: home must be absolute")
	}
	switch shell {
	case "bash":
		if target == TargetRC {
			return filepath.Join(home, ".bashrc"), nil
		}
		for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
			p := filepath.Join(home, name)
			if fileExists(p) {
				return p, nil
			}
		}
		return filepath.Join(home, ".profile"), nil
	case "zsh":
		if target == TargetRC {
			return filepath.Join(home, ".zshrc"), nil
		}
		for _, name := range []string{".zprofile", ".zshrc"} {
			p := filepath.Join(home, name)
			if fileExists(p) {
				return p, nil
			}
		}
		return filepath.Join(home, ".zprofile"), nil
	case "fish":
		return filepath.Join(home, ".config", "fish", "config.fish"), nil
	case "sh":
		return filepath.Join(home, ".profile"), nil
	case "ksh":
		if target == TargetRC {
			p := filepath.Join(home, ".kshrc")
			if fileExists(p) {
				return p, nil
			}
		}
		return filepath.Join(home, ".profile"), nil
	case "csh":
		if target == TargetRC {
			return filepath.Join(home, ".cshrc"), nil
		}
		for _, name := range []string{".tcshrc", ".cshrc"} {
			p := filepath.Join(home, name)
			if fileExists(p) {
				return p, nil
			}
		}
		return filepath.Join(home, ".cshrc"), nil
	}
	return "", fmt.Errorf("shellpath: unsupported shell %q", shell)
}

func Ensure(req Request) (Result, error) {
	if !safeDir(req.Dir) {
		return Result{}, fmt.Errorf("shellpath: unsafe PATH directory %q", req.Dir)
	}
	shell := NormalizeShell(req.Shell)
	if shell == "" {
		return Result{}, fmt.Errorf("shellpath: shell is required")
	}
	block, err := Block(shell, req.Dir)
	if err != nil {
		return Result{}, err
	}
	target := req.Target
	if target == "" {
		target = TargetAuto
	}

	var profiles []string
	switch target {
	case TargetBoth:
		login, err := Profile(shell, req.Home, TargetLogin, req.Profile)
		if err != nil {
			return Result{}, err
		}
		rc, err := Profile(shell, req.Home, TargetRC, req.Profile)
		if err != nil {
			return Result{}, err
		}
		profiles = append(profiles, login)
		if rc != login {
			profiles = append(profiles, rc)
		}
	case TargetFile:
		p, err := Profile(shell, req.Home, TargetFile, req.Profile)
		if err != nil {
			return Result{}, err
		}
		profiles = append(profiles, p)
	default:
		p, err := Profile(shell, req.Home, target, req.Profile)
		if err != nil {
			return Result{}, err
		}
		profiles = append(profiles, p)
	}

	res := Result{Block: block, Profiles: profiles}
	for _, profile := range profiles {
		entry, err := ensureOne(req, shell, profile, block)
		if err != nil {
			return Result{}, err
		}
		res.Entries = append(res.Entries, entry)
	}
	return res, nil
}

func ensureOne(req Request, shell, profile, block string) (record.PathEntry, error) {
	real, err := resolveSymlink(profile)
	if err != nil {
		return record.PathEntry{}, err
	}
	content, created, mode, err := readProfile(real)
	if err != nil {
		return record.PathEntry{}, err
	}
	entry := record.PathEntry{
		Dir:         req.Dir,
		Shell:       shell,
		Profile:     real,
		Marker:      markerName,
		Digest:      digest(block),
		CreatedFile: created,
	}
	if hasMarkers(content) {
		entry.Status = record.PathAdded
	} else if strings.Contains(content, req.Dir) {
		entry.Status = record.PathAlreadyPresent
		return entry, nil
	} else {
		entry.Status = record.PathAdded
	}
	if req.DryRun {
		return entry, nil
	}

	if req.BackupDir != "" && !created {
		if err := os.MkdirAll(req.BackupDir, 0o700); err != nil {
			return record.PathEntry{}, err
		}
		name := fmt.Sprintf("%s-%s.bak", filepath.Base(real), time.Now().UTC().Format("20060102T150405"))
		backup := filepath.Join(req.BackupDir, name)
		if err := os.WriteFile(backup, []byte(content), 0o600); err != nil {
			return record.PathEntry{}, err
		}
		entry.Backup = backup
	}

	next := replaceOrAppend(content, block)
	if err := writeProfile(real, next, mode); err != nil {
		return record.PathEntry{}, err
	}
	return entry, nil
}

func Block(shell, dir string) (string, error) {
	switch NormalizeShell(shell) {
	case "bash", "zsh", "sh", "ksh":
		q := shQuote(dir)
		return markerStart + "\n" +
			"_lsinst_path=" + q + "\n" +
			"case \":$PATH:\" in\n" +
			"  *\":$_lsinst_path:\"*) ;;\n" +
			"  *) PATH=\"$_lsinst_path:$PATH\"; export PATH ;;\n" +
			"esac\n" +
			"unset _lsinst_path\n" +
			markerEnd + "\n", nil
	case "fish":
		q := fishQuote(dir)
		return markerStart + "\n" +
			"if not contains -- " + q + " $PATH\n" +
			"    set -gx PATH " + q + " $PATH\n" +
			"end\n" +
			markerEnd + "\n", nil
	case "csh":
		q := cshQuote(dir)
		return markerStart + "\n" +
			"if ( \":$PATH:\" !~ *\":\"" + q + "\":\"* ) then\n" +
			"    setenv PATH \"" + q + ":$PATH\"\n" +
			"endif\n" +
			markerEnd + "\n", nil
	}
	return "", fmt.Errorf("shellpath: unsupported shell %q", shell)
}

func Remove(entry record.PathEntry) error {
	if entry.Profile == "" {
		return nil
	}
	real, err := resolveSymlink(entry.Profile)
	if err != nil {
		return err
	}
	content, err := os.ReadFile(real)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	next, block, found := removeBlock(string(content))
	if !found {
		return nil
	}
	if entry.Digest != "" && digest(block) != entry.Digest {
		return fmt.Errorf("shellpath: %s was edited; leaving the block in place", entry.Profile)
	}
	trimmed := strings.TrimSpace(next)
	if entry.CreatedFile && trimmed == "" {
		return os.Remove(real)
	}
	fi, err := os.Stat(real)
	mode := os.FileMode(0o644)
	if err == nil {
		mode = fi.Mode().Perm()
	}
	return writeProfile(real, next, mode)
}

func replaceOrAppend(content, block string) string {
	if hasMarkers(content) {
		next, _, found := removeBlock(content)
		if found {
			content = next
		}
	}
	if content == "" {
		return block
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if !strings.HasSuffix(content, "\n\n") {
		content += "\n"
	}
	return content + block
}

func removeBlock(content string) (string, string, bool) {
	start := strings.Index(content, markerStart)
	if start < 0 {
		return content, "", false
	}
	endRel := strings.Index(content[start:], markerEnd)
	if endRel < 0 {
		return content, "", false
	}
	end := start + endRel + len(markerEnd)
	if end < len(content) && content[end] == '\n' {
		end++
	}
	block := content[start:end]
	before := strings.TrimRight(content[:start], "\n")
	after := strings.TrimLeft(content[end:], "\n")
	switch {
	case before == "" && after == "":
		return "", block, true
	case before == "":
		return after, block, true
	case after == "":
		return before + "\n", block, true
	default:
		return before + "\n\n" + after, block, true
	}
}

func readProfile(path string) (string, bool, os.FileMode, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", true, 0o644, nil
		}
		return "", false, 0, err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	return string(content), false, mode, nil
}

func writeProfile(path, content string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lsinst-profile-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func resolveSymlink(path string) (string, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return path, nil
		}
		return "", err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return path, nil
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return target, nil
}

func hasMarkers(content string) bool {
	return strings.Contains(content, markerStart) && strings.Contains(content, markerEnd)
}

func safeDir(dir string) bool {
	if dir == "" || !filepath.IsAbs(dir) {
		return false
	}
	if strings.ContainsAny(dir, ":\n\r\t") {
		return false
	}
	for _, r := range dir {
		if unicode.IsControl(r) {
			return false
		}
	}
	for _, part := range strings.Split(dir, string(filepath.Separator)) {
		if part == ".." {
			return false
		}
	}
	return true
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func fishQuote(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}

func cshQuote(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`)
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
