package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/pwiecz/go-fltk"
)

type componentInfo struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Description        string   `json:"description,omitempty"`
	Group              string   `json:"group,omitempty"`
	Parent             string   `json:"parent,omitempty"`
	RequiresGUI        bool     `json:"requires_gui"`
	Default            bool     `json:"default"`
	Required           bool     `json:"required"`
	RequiresComponents []string `json:"requires_components,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
}

type inspectResult struct {
	App        string          `json:"app"`
	Name       string          `json:"name"`
	Version    string          `json:"version"`
	Layout     string          `json:"layout"`
	Prefix     string          `json:"prefix"`
	Components []componentInfo `json:"components"`
}

type app struct {
	win          *fltk.Window
	wiz          *fltk.Wizard
	pages        []*fltk.Group
	page         int
	back         *fltk.Button
	next         *fltk.Button
	cancel       *fltk.Button
	user         *fltk.RadioButton
	global       *fltk.RadioButton
	dir          *fltk.Input
	addPath      *fltk.CheckButton
	methodNative *fltk.RadioButton
	methodFiles  *fltk.RadioButton
	methodLabel  *fltk.Box
	methodNote   *fltk.Box
	shortcut     *fltk.CheckButton
	launch       *fltk.CheckButton
	installOK    bool
	review       *fltk.Box
	progress     *fltk.Progress
	logBuf       *fltk.TextBuffer
	finish       *fltk.Box
	script       string
	lsinst       string
	running      bool
	inspect      inspectResult
	inspectErr   error
	components   []componentInfo
	checks       []*fltk.CheckButton
	icon         *fltk.PngImage
}

const (
	pageWelcome = iota
	pageComponents
	pageScope
	pageDirectory
	pageOptions
	pageReview
	pageProgress
	pageFinish
)

func main() {
	script := flag.String("script", "installer.lua", "installer script")
	lsinst := flag.String("lsinst", "lsinst", "console installer binary")
	cleanup := flag.String("cleanup", "", "private directory to remove on exit")
	flag.Parse()
	if *cleanup != "" {
		defer os.RemoveAll(*cleanup)
	}
	a := &app{script: *script, lsinst: *lsinst}
	a.inspect, a.inspectErr = inspectComponents(*lsinst, *script)
	iconPath := filepath.Join(filepath.Dir(*script), "payload", "client", "icons", "128x128.png")
	if _, err := os.Stat(iconPath); err != nil {
		iconPath = filepath.Join(filepath.Dir(*script), "payload", "client", "WayPointMU.png")
	}
	if img, err := fltk.NewPngImageLoad(iconPath); err == nil {
		a.icon = img
	}
	a.build()
	fltk.Run()
}

func inspectComponents(lsinst, script string) (inspectResult, error) {
	out, err := exec.Command(lsinst, "inspect", "--json", script).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return inspectResult{}, fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
		}
		return inspectResult{}, err
	}
	var res inspectResult
	if err := json.Unmarshal(out, &res); err != nil {
		return inspectResult{}, err
	}
	return res, nil
}

func (a *app) build() {
	home, _ := os.UserHomeDir()
	defaultPrefix := a.inspect.Prefix
	if defaultPrefix == "" {
		defaultPrefix = filepath.Join(home, ".local")
	}
	a.components = a.inspect.Components

	a.win = fltk.NewWindow(780, 560, "LSI Installer")
	a.wiz = fltk.NewWizard(20, 20, 740, 440, "")

	// Welcome
	g := fltk.NewGroup(0, 0, 740, 440, "")
	titleX := 40
	if a.icon != nil {
		imageBox := fltk.NewBox(fltk.FLAT_BOX, 40, 35, 128, 128, "")
		imageBox.SetImage(a.icon)
		titleX = 190
	}
	title := fltk.NewBox(fltk.FLAT_BOX, titleX, 55, 510, 60, "Install "+a.inspect.Name)
	title.SetLabelSize(28)
	title.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_INSIDE)
	body := fltk.NewBox(fltk.FLAT_BOX, titleX, 125, 510, 200,
		"This wizard installs "+a.inspect.Name+".\n\n"+
			"You will choose components, whether the install is for you only or for everyone, "+
			"where it goes, and how PATH integration works.\n\n"+
			"Continue to choose components.")
	body.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_TOP | fltk.ALIGN_INSIDE | fltk.ALIGN_WRAP)
	body.SetLabelSize(15)
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Components
	g = fltk.NewGroup(0, 0, 740, 440, "")
	label(g, 40, 30, "Choose what to install")
	if a.inspectErr != nil {
		msg := fltk.NewBox(fltk.FLAT_BOX, 60, 90, 620, 140,
			"Could not read the installer components:\n\n"+a.inspectErr.Error())
		msg.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_TOP | fltk.ALIGN_INSIDE | fltk.ALIGN_WRAP)
	} else {
		y := 75
		lastGroup := ""
		for i := range a.components {
			c := a.components[i]
			if c.Group != "" && c.Group != lastGroup {
				label(g, 60, y, c.Group)
				y += 30
				lastGroup = c.Group
			}
			cb := fltk.NewCheckButton(80, y, 600, 28, c.Title)
			cb.SetValue(c.Default || c.Required)
			if c.Required {
				cb.Deactivate()
			}
			a.checks = append(a.checks, cb)
			y += 34
		}
	}
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Scope
	g = fltk.NewGroup(0, 0, 740, 440, "")
	label(g, 40, 40, "Who is this installation for?")
	a.user = fltk.NewRadioButton(60, 100, 600, 30, "Just me — install for the current user")
	a.user.SetValue(true)
	a.global = fltk.NewRadioButton(60, 140, 600, 30, "Everyone on this machine — /usr/local (needs root)")
	a.user.SetCallback(func() { a.dir.SetValue(defaultPrefix) })
	a.global.SetCallback(func() { a.dir.SetValue("/usr/local") })
	note := fltk.NewBox(fltk.FLAT_BOX, 60, 200, 620, 80,
		"Global installs use the system package manager when available. User installs use the bundled payloads.")
	note.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_TOP | fltk.ALIGN_INSIDE | fltk.ALIGN_WRAP)
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Directory
	g = fltk.NewGroup(0, 0, 740, 440, "")
	label(g, 40, 40, "Where should it be installed?")
	a.dir = fltk.NewInput(60, 100, 620, 32, "")
	a.dir.SetValue(defaultPrefix)
	label(g, 60, 145, "The installer layout uses this prefix for bin, share, and state.")
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Options
	g = fltk.NewGroup(0, 0, 740, 440, "")
	label(g, 40, 30, "Install options")
	a.addPath = fltk.NewCheckButton(60, 75, 620, 30, "Add the bin directory to PATH")
	a.addPath.SetValue(true)
	a.methodLabel = label(g, 60, 120, "Global install method")
	a.methodNative = fltk.NewRadioButton(80, 155, 600, 28, "Native package — fetched from the release page; managed by dpkg/rpm/pacman/apk")
	a.methodNative.SetValue(true)
	a.methodFiles = fltk.NewRadioButton(80, 190, 600, 28, "Files under /usr/local — managed by lsinst")
	a.methodNote = fltk.NewBox(fltk.FLAT_BOX, 60, 235, 620, 90,
		"PATH integration is reversible. User installs never require root. The method above is used only for global installs.")
	a.methodNote.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_TOP | fltk.ALIGN_INSIDE | fltk.ALIGN_WRAP)
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Review
	g = fltk.NewGroup(0, 0, 740, 440, "")
	label(g, 40, 40, "Ready to install")
	a.review = fltk.NewBox(fltk.FLAT_BOX, 60, 100, 620, 220, "")
	a.review.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_TOP | fltk.ALIGN_INSIDE | fltk.ALIGN_WRAP)
	a.review.SetLabelSize(15)
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Progress
	g = fltk.NewGroup(0, 0, 740, 440, "")
	label(g, 40, 40, "Installing")
	a.progress = fltk.NewProgress(60, 90, 620, 28, "")
	a.progress.SetMaximum(100)
	a.logBuf = fltk.NewTextBuffer()
	logView := fltk.NewTextDisplay(60, 140, 620, 250, "")
	logView.SetBuffer(a.logBuf)
	logView.SetTextSize(12)
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	// Finish
	g = fltk.NewGroup(0, 0, 740, 440, "")
	a.finish = fltk.NewBox(fltk.FLAT_BOX, 60, 55, 620, 110, "")
	a.finish.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_TOP | fltk.ALIGN_INSIDE | fltk.ALIGN_WRAP)
	a.finish.SetLabelSize(16)
	a.shortcut = fltk.NewCheckButton(80, 175, 600, 28, "Create a desktop shortcut")
	a.shortcut.SetValue(true)
	a.launch = fltk.NewCheckButton(80, 210, 600, 28, "Launch WaypointMU")
	a.launch.SetValue(true)
	a.shortcut.Hide()
	a.launch.Hide()
	g.End()
	a.wiz.Add(g)
	a.pages = append(a.pages, g)

	a.wiz.End()

	a.back = fltk.NewButton(380, 480, 100, 32, "< Back")
	a.next = fltk.NewButton(490, 480, 100, 32, "Next >")
	a.cancel = fltk.NewButton(600, 480, 100, 32, "Cancel")
	a.back.SetCallback(func() { a.prev() })
	a.next.SetCallback(func() { a.forward() })
	a.cancel.SetCallback(func() { a.win.Hide() })
	a.win.End()
	a.show(pageWelcome)
	a.win.Show()
}

func label(g *fltk.Group, x, y int, text string) *fltk.Box {
	b := fltk.NewBox(fltk.FLAT_BOX, x, y, 640, 30, text)
	b.SetLabelSize(18)
	b.SetAlign(fltk.ALIGN_LEFT | fltk.ALIGN_INSIDE)
	return b
}

func (a *app) installedClient() (string, error) {
	home, _ := os.UserHomeDir()
	prefix := a.dir.Value()
	prefix = strings.ReplaceAll(prefix, "${HOME}", home)
	prefix = strings.ReplaceAll(prefix, "$HOME", home)
	if prefix == "~" {
		prefix = home
	} else if strings.HasPrefix(prefix, "~/") {
		prefix = filepath.Join(home, prefix[2:])
	}
	candidates := []string{
		filepath.Join(prefix, "bin", "waypointmu-client"),
		"/usr/bin/waypointmu-client",
		"/usr/local/bin/waypointmu-client",
	}
	if path, err := exec.LookPath("waypointmu-client"); err == nil {
		candidates = append([]string{path}, candidates...)
	}
	for _, path := range candidates {
		if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("waypointmu-client was not found in %s or on PATH", prefix)
}

func (a *app) desktopDir() string {
	if out, err := exec.Command("xdg-user-dir", "DESKTOP").Output(); err == nil {
		if dir := strings.TrimSpace(string(out)); dir != "" {
			return dir
		}
	}
	home, _ := os.UserHomeDir()
	if body, err := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "XDG_DESKTOP_DIR=") {
				value := strings.Trim(strings.TrimPrefix(line, "XDG_DESKTOP_DIR="), "\"")
				value = strings.ReplaceAll(value, "$HOME", home)
				if value != "" {
					return value
				}
			}
		}
	}
	return filepath.Join(home, "Desktop")
}

func (a *app) createDesktopShortcut() error {
	client, err := a.installedClient()
	if err != nil {
		return err
	}
	dir := a.desktopDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	execValue := client
	if strings.ContainsAny(client, " \t\"'\\") {
		execValue = "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(client) + "\""
	}
	body := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=WaypointMU
Comment=WaypointMU graphical client
Exec=%s
Icon=WaypointMU
Terminal=false
StartupNotify=true
StartupWMClass=WaypointMU
Categories=Network;Game;
`, execValue)
	path := filepath.Join(dir, "WaypointMU.desktop")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o755); err != nil {
		return err
	}
	// Best effort: GNOME/XFCE-family file managers use this trust marker.
	_ = exec.Command("gio", "set", path, "metadata::trusted", "true").Run()
	return nil
}

func (a *app) launchClient() {
	client, err := a.installedClient()
	if err != nil {
		return
	}
	cmd := exec.Command(client)
	cmd.Env = os.Environ()
	_ = cmd.Start()
}

func (a *app) hasGUIComponent() bool {
	for _, c := range a.selected() {
		if c.RequiresGUI || c.ID == "gui" {
			return true
		}
	}
	return false
}

func (a *app) selected() []componentInfo {
	var out []componentInfo
	for i, cb := range a.checks {
		if i < len(a.components) && cb.Value() {
			out = append(out, a.components[i])
		}
	}
	return out
}

func (a *app) show(i int) {
	if i < 0 || i >= len(a.pages) {
		return
	}
	a.page = i
	if i == pageReview {
		scope := "Just me"
		if a.global.Value() {
			scope = "Everyone"
		}
		path := "do not add"
		if a.addPath != nil && a.addPath.Value() {
			path = "add"
		}
		names := make([]string, 0)
		for _, c := range a.selected() {
			names = append(names, c.Title)
		}
		if len(names) == 0 {
			names = append(names, "nothing selected")
		}
		method := "userland files"
		if a.global.Value() {
			method = "native package"
			if a.methodFiles != nil && a.methodFiles.Value() {
				method = "files under /usr/local"
			}
		}
		a.review.SetLabel(fmt.Sprintf(
			"Scope:       %s\nMethod:      %s\nPrefix:      %s\nPATH:        %s\nComponents:  %s\n\nPress Install to continue.",
			scope, method, a.dir.Value(), path, strings.Join(names, ", ")))
	}
	if i == pageOptions {
		if a.global.Value() {
			a.methodLabel.Show()
			a.methodNative.Show()
			a.methodFiles.Show()
			a.methodNote.SetLabel("PATH integration is reversible. User installs never require root. The method above is used only for global installs.")
		} else {
			a.methodLabel.Hide()
			a.methodNative.Hide()
			a.methodFiles.Hide()
			a.methodNote.SetLabel("User installs use the bundled skeleton under ~/.wpmu. No system package manager is used.")
		}
	}
	a.wiz.SetValue(a.pages[i])
	a.back.Activate()
	a.next.Activate()
	a.cancel.Activate()
	a.back.SetLabel("< Back")
	a.next.SetLabel("Next >")
	switch i {
	case pageWelcome:
		a.back.Deactivate()
	case pageReview:
		a.next.SetLabel("Install")
	case pageProgress:
		a.back.Deactivate()
		a.next.Deactivate()
		a.next.SetLabel("Installing...")
	case pageFinish:
		a.back.Deactivate()
		a.next.Activate()
		if a.installOK {
			a.next.SetLabel("Finish")
		} else {
			a.next.SetLabel("Close")
		}
	}
}

func (a *app) forward() {
	switch a.page {
	case pageReview:
		a.startInstall()
	case pageFinish:
		if a.installOK {
			if a.shortcut != nil && a.shortcut.Value() {
				if err := a.createDesktopShortcut(); err != nil {
					a.finish.SetLabel("The shortcut could not be created:\n\n" + err.Error())
					return
				}
			}
			if a.launch != nil && a.launch.Value() {
				a.launchClient()
			}
		}
		a.win.Hide()
	default:
		a.show(a.page + 1)
	}
}

func (a *app) prev() {
	if a.page > pageWelcome && a.page < pageProgress {
		a.show(a.page - 1)
	}
}

func (a *app) startInstall() {
	if a.running {
		return
	}
	selected := a.selected()
	if len(selected) == 0 {
		a.finish.SetLabel("No components are selected.\n\nGo back and choose at least one component.")
		a.show(pageFinish)
		return
	}
	a.running = true
	a.installOK = false
	a.show(pageProgress)
	a.progress.SetValue(10)
	a.logBuf.SetText("Starting install...\n")
	a.win.Redraw()
	fltk.Check()

	scope := "user"
	if a.global.Value() {
		scope = "global"
	}
	path := "--add-path"
	if a.addPath != nil && !a.addPath.Value() {
		path = "--no-add-path"
	}
	args := []string{"run", "--scope", scope, "--prefix", a.dir.Value(),
		"--yes", "--front", "silent", path}
	if scope == "global" {
		method := "native"
		if a.methodFiles != nil && a.methodFiles.Value() {
			method = "files"
		}
		args = append(args, "--method", method)
	}
	for _, c := range selected {
		args = append(args, "--component", c.ID)
	}
	args = append(args, a.script)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.lsinst, args...)
	if scope == "global" && a.methodFiles != nil && a.methodFiles.Value() {
		cmd = exec.CommandContext(ctx, "sudo", append([]string{"-n", a.lsinst}, args...)...)
	}
	cmd.Env = append(os.Environ(), "LSINST_BUNDLE_ROOT="+filepath.Dir(a.script))
	logFile, err := os.CreateTemp("", "lsinst-gui-*.log")
	if err != nil {
		a.running = false
		a.finish.SetLabel("Installation failed.\n\n" + err.Error())
		a.show(pageFinish)
		fltk.Check()
		return
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	err = cmd.Run()
	logFile.Close()
	out, _ := os.ReadFile(logFile.Name())
	os.Remove(logFile.Name())

	a.running = false
	a.progress.SetValue(100)
	if len(out) > 0 {
		a.logBuf.Append(string(out))
	}
	if err != nil {
		a.installOK = false
		a.finish.SetLabel("Installation failed.\n\n" + err.Error() +
			"\n\nSee the log on the previous page.")
	} else {
		a.installOK = true
		a.finish.SetLabel("Installation complete.\n\nThe selected components are installed.")
	}
	if a.installOK && a.hasGUIComponent() {
		a.shortcut.Show()
		a.launch.Show()
	} else {
		a.shortcut.Hide()
		a.launch.Hide()
	}
	a.show(pageFinish)
	a.win.Redraw()
	fltk.Check()
}
