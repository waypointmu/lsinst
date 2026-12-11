package desktop

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

type Entry struct {
	Type     string
	Name     string
	Exec     string
	Icon     string
	Comment  string
	Sections map[string]map[string]string
}

func Parse(data string) (Entry, error) {
	e := Entry{Sections: map[string]map[string]string{}}
	section := ""
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSuffix(strings.TrimPrefix(line, "["), "]")
			if e.Sections[section] == nil {
				e.Sections[section] = map[string]string{}
			}
			continue
		}
		i := strings.IndexByte(line, '=')
		if i <= 0 || section == "" {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		e.Sections[section][key] = val
		if section == "Desktop Entry" {
			switch key {
			case "Type":
				e.Type = val
			case "Name":
				e.Name = val
			case "Exec":
				e.Exec = val
			case "Icon":
				e.Icon = val
			case "Comment":
				e.Comment = val
			}
		}
	}
	if err := sc.Err(); err != nil {
		return e, err
	}
	if e.Sections["Desktop Entry"] == nil {
		return e, errors.New("desktop: missing [Desktop Entry] section")
	}
	return e, nil
}

func ValidateFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := ValidateString(string(data)); err != nil {
		return fmt.Errorf("desktop: %s: %w", path, err)
	}
	if tool, err := exec.LookPath("desktop-file-validate"); err == nil {
		out, err := exec.Command(tool, path).CombinedOutput()
		if err != nil {
			return fmt.Errorf("desktop: %s: %s: %w", path, strings.TrimSpace(string(out)), err)
		}
	}
	return nil
}

func ValidateString(data string) error {
	e, err := Parse(data)
	if err != nil {
		return err
	}
	if e.Type == "" {
		return errors.New("missing Type")
	}
	if e.Type != "Application" {
		return fmt.Errorf("unsupported Type %q", e.Type)
	}
	if e.Name == "" {
		return errors.New("missing Name")
	}
	if e.Exec == "" {
		return errors.New("missing Exec")
	}
	program := firstToken(e.Exec)
	if filepath.IsAbs(program) {
		fi, err := os.Stat(program)
		if err != nil {
			return fmt.Errorf("Exec program does not exist: %s", program)
		}
		if fi.IsDir() || fi.Mode()&0o111 == 0 {
			return fmt.Errorf("Exec program is not executable: %s", program)
		}
	}
	return nil
}

func ReplaceExec(data, program string) string {
	lines := strings.Split(data, "\n")
	done := false
	for i, line := range lines {
		if !strings.HasPrefix(line, "Exec=") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "Exec="))
		rest := value
		if value != "" {
			rest = strings.TrimSpace(value[len(firstToken(value)):])
		}
		exec := "Exec=" + quoteExec(program)
		if rest != "" {
			exec += " " + rest
		}
		lines[i] = exec
		done = true
	}
	if !done {
		out := make([]string, 0, len(lines)+1)
		for _, line := range lines {
			out = append(out, line)
			if line == "[Desktop Entry]" {
				out = append(out, "Exec="+quoteExec(program))
			}
		}
		lines = out
	}
	return strings.Join(lines, "\n")
}

func firstToken(value string) string {
	var quote rune
	for i, r := range value {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case unicode.IsSpace(r):
			return value[:i]
		}
	}
	return value
}

func quoteExec(program string) string {
	if program == "" {
		return `""`
	}
	if !strings.ContainsAny(program, " \t\"'\\`$") {
		return program
	}
	repl := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`)
	return `"` + repl.Replace(program) + `"`
}
