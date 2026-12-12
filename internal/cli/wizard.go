package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/waypointmu/lsinst/internal/detect"
	"github.com/waypointmu/lsinst/internal/layout"
	"github.com/waypointmu/lsinst/internal/lua"
)

func consoleWizard(script *lua.Script, c *common, cfg Config) error {
	in := bufio.NewReader(cfg.Stdin)
	home := cfg.Env["HOME"]
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	kind := script.Product.Layout.Kind
	if kind == "" {
		kind = layout.XDG
	}
	layoutPrefix := script.Product.Layout.Prefix
	if layoutPrefix == "" {
		switch kind {
		case layout.HomeBin:
			layoutPrefix = home
		case layout.FHS:
			layoutPrefix = "/usr/local"
		case layout.Native:
			layoutPrefix = "/usr"
		default:
			layoutPrefix = filepath.Join(home, ".local")
		}
	}
	fmt.Fprintf(cfg.Stdout, "%s %s\n\n", script.Product.Meta.Name, script.Product.Meta.Version)
	fmt.Fprintln(cfg.Stdout, "Components:")
	hasGUI := detect.HasGUI(cfg.Env)
	c.components = nil
	for _, comp := range script.Product.Components {
		if comp.Group {
			continue
		}
		if comp.RequiresGUI && !hasGUI {
			fmt.Fprintf(cfg.Stdout, "  [ ] %s (disabled: no graphical session)\n", comp.Title)
			continue
		}
		if comp.Required {
			fmt.Fprintf(cfg.Stdout, "  [x] %s (required)\n", comp.Title)
			c.components = append(c.components, comp.ID)
			continue
		}
		def := "y"
		if !comp.Default {
			def = "n"
		}
		label := comp.Title
		if comp.RequiresGUI {
			label += " [desktop]"
		}
		if yesNo(in, cfg.Stdout, "Install "+label+"?", def) {
			c.components = append(c.components, comp.ID)
		}
	}
	if len(c.components) == 0 {
		return errors.New("no components selected")
	}
	scope := ask(in, cfg.Stdout, "Install for (u)ser or (g)lobal", "user")
	c.scope = "user"
	defaultPrefix := layoutPrefix
	if strings.HasPrefix(strings.ToLower(scope), "g") {
		c.scope = "global"
		defaultPrefix = "/usr/local"
		if script.Product.Layout.Prefix != "" {
			defaultPrefix = script.Product.Layout.Prefix
		}
	}
	c.prefix = ask(in, cfg.Stdout, "Install prefix", defaultPrefix)
	if yesNo(in, cfg.Stdout, "Add the bin directory to PATH?", "y") {
		c.addPath = true
		c.noAddPath = false
	} else {
		c.addPath = false
		c.noAddPath = true
	}
	if !yesNo(in, cfg.Stdout, "Install now?", "y") {
		return errors.New("cancelled")
	}
	return nil
}

func ask(in *bufio.Reader, out io.Writer, prompt, def string) string {
	fmt.Fprintf(out, "%s [%s]: ", prompt, def)
	line, _ := in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func yesNo(in *bufio.Reader, out io.Writer, prompt, def string) bool {
	ans := strings.ToLower(strings.TrimSpace(ask(in, out, prompt+" [y/n]", def)))
	return ans == "y" || ans == "yes"
}
