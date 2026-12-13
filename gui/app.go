package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pwiecz/go-fltk"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/uistate"
)

var stepNames = map[string]string{
	"welcome": "Welcome", "maintenance": "Installed", "license": "License Agreement", "components": "Select Components",
	"location": "Installation Folder", "options": "Options", "review": "Ready to Install",
	"progress": "Installing", "finish": "Finished",
}

var pageTitles = map[string][2]string{
	"license":    {"License Agreement", "Please read and accept the terms to continue."},
	"components": {"Select Components", "Choose what to install. Required items are added for you."},
	"location":   {"Installation Folder", "Who is this for, and where should it go?"},
	"options":    {"Options", "A few more choices."},
	"review":     {"Ready to Install", "Check these details. Nothing changes until you press Install."},
	"progress":   {"Installing", "Please wait while the files are put in place."},
}

type app struct {
	exe string
	c   *client
	d   uistate.Description
	a   uistate.Answers
	p   palette
	win *fltk.Window

	pages  []string
	page   int
	groups map[string]*fltk.Group

	side, head         *fltk.Box
	back, next, cancel *button
	logo               *fltk.PngImage

	tree     *uistate.Tree
	treeV    *treeView
	detail   *fltk.Box
	treeMsg  *fltk.Box
	cardMe   *card
	cardAll  *card
	actCards []*card
	action   string // the choice on the maintenance page
	prefix   *fltk.Input
	pathTog  *toggle
	optInput map[string]*fltk.Input
	optTogs  map[string][]*toggle
	review   *fltk.Box
	license  *toggle
	accepted bool

	bar       *bar
	step      *fltk.Box
	logs      []string
	notes     []string
	launchErr string
	logBuf    *fltk.TextBuffer
	logView   *fltk.TextDisplay
	running   *install
	stepText  string
	failed    string
	finished  bool
	launch    bool
	launchT   *toggle
	finBox    *fltk.Box
	cmd       command // how the running install was started
	triedSudo bool    // the desktop's own prompt failed, so the password was asked for here
	attempts  int
	stepCur   int
	stepTot   int
}

func (a *app) answers() uistate.Answers {
	ans := a.a
	if a.tree != nil {
		ans.Components = a.tree.Wanted()
	}
	if a.prefix != nil {
		if v := strings.TrimSpace(a.prefix.Value()); v != a.d.Prefix {
			ans.Prefix = v
		}
	}
	return ans
}

func (a *app) titleOf(id string) string {
	for _, c := range a.d.Components {
		if c.ID == id {
			return c.Title
		}
	}
	return id
}

func (a *app) titles(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = a.titleOf(id)
	}
	return strings.Join(out, ", ")
}

func (a *app) pageName() string { return a.pages[a.page] }

func (a *app) build() {
	a.p.install()
	a.win = fltk.NewWindow(winW, winH, a.d.UI.Title)
	if a.d.UI.Title == "" {
		a.win.SetLabel(a.d.Name + " Setup")
	}
	a.win.SetXClass(strings.ReplaceAll(a.d.Name, " ", "") + "Setup")
	a.win.SetSizeRange(winW, winH, winW, winH, 0, 0, false)

	fill := fltk.NewBox(fltk.FLAT_BOX, 0, 0, winW, winH)
	fill.SetColor(a.p.bg)

	a.side = canvas(0, 0, sideW, winH, a.drawSide)
	a.head = canvas(sideW, 0, winW-sideW, headerH, a.drawHead)
	canvas(sideW, winH-footerH, winW-sideW, footerH, func(x, y, w, h int) {
		fltkFill(x, y, w, h, a.p.bg)
		fltkFill(x+30, y, w-60, 1, a.p.border)
	})

	a.groups = map[string]*fltk.Group{}
	for _, name := range a.pages {
		g := fltk.NewGroup(contentX, contentY, contentW, contentH)
		a.buildPage(name, g)
		g.End()
		g.Hide()
		a.groups[name] = g
	}

	bw, bh := 112, 38
	by := winH - footerH + 20
	a.cancel = newButton(a.p, winW-40-bw, by, bw, bh, "Cancel", false, a.onCancel)
	a.next = newButton(a.p, winW-40-bw*2-12, by, bw, bh, "Next", true, a.onNext)
	a.back = newButton(a.p, winW-40-bw*3-24, by, bw, bh, "Back", false, a.onBack)
	a.win.End()
	a.win.SetCallback(a.onCancel)
	a.go_(0)
}

func fltkFill(x, y, w, h int, c fltk.Color) { fill_(x, y, w, h, c) }

func fill_(x, y, w, h int, c fltk.Color) { fltk.DrawRectfWithColor(x, y, w, h, c) }

func (a *app) drawSide(x, y, w, h int) {
	fill_(x, y, w, h, a.p.sidebar)
	fill_(x+w-1, y, 1, h, a.p.border)
	ty := 34
	if a.logo != nil {
		a.logo.Draw(x+26, y+26, 56, 56)
		text(a.d.Name, x+96, y+30, w-110, 28, fltk.HELVETICA_BOLD, 17, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		text("Setup", x+96, y+54, w-110, 22, fltk.HELVETICA, 14, a.p.accent, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		ty = 110
	} else {
		text(a.d.Name, x+26, y+30, w-40, 30, fltk.HELVETICA_BOLD, 20, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		text("Setup", x+26, y+58, w-40, 22, fltk.HELVETICA, 14, a.p.accent, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		ty = 110
	}
	fill_(x+26, y+ty-8, w-52, 1, a.p.border)
	sy := y + ty + 14
	for i, name := range a.pages {
		label := stepNames[name]
		rowY := sy + i*40
		switch {
		case i == a.page:
			fill_(x, rowY-6, w-1, 36, a.p.tint(a.p.sidebar, 0.14))
			fill_(x, rowY-6, 4, 36, a.p.accent)
			fltk.SetDrawColor(a.p.accent)
			fltk.DrawPie(x+26, rowY+3, 14, 14, 0, 360)
			text(label, x+52, rowY-2, w-64, 28, fltk.HELVETICA_BOLD, 15, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		case i < a.page:
			fltk.SetDrawColor(a.p.ok)
			fltk.DrawPie(x+26, rowY+3, 14, 14, 0, 360)
			fltk.SetDrawColor(a.p.sidebar)
			fltk.SetLineStyle(fltk.SOLID, 2)
			fltk.DrawLine2(x+29, rowY+10, x+32, rowY+13, x+37, rowY+7)
			fltk.SetLineStyle(fltk.SOLID, 0)
			text(label, x+52, rowY-2, w-64, 28, fltk.HELVETICA, 15, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		default:
			fltk.SetDrawColor(a.p.faint)
			fltk.DrawArc(x+26, rowY+3, 14, 14, 0, 360)
			text(label, x+52, rowY-2, w-64, 28, fltk.HELVETICA, 15, a.p.faint, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		}
	}
	text("Version "+a.d.Version, x+26, y+h-44, w-40, 20, fltk.HELVETICA, 12, a.p.faint, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
}

func (a *app) drawHead(x, y, w, h int) {
	fill_(x, y, w, h, a.p.bg)
	title, sub := a.heading()
	text(title, x+40, y+28, w-80, 36, fltk.HELVETICA_BOLD, 26, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
	text(sub, x+40, y+66, w-80, 24, fltk.HELVETICA, 14, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
	fill_(x+30, y+h-2, w-60, 1, a.p.border)
}

// launchOffered: the finish page offers to start the program after an install, update or repair, never after an
// uninstall (there is nothing left to start).
func (a *app) launchOffered() bool {
	return a.a.Action != uistate.ActionUninstall && a.tree.LaunchOffered()
}

// verb is what this run does: Install, Update, Repair, Uninstall.
func (a *app) verb() string { return uistate.ActionVerb(a.a.Action) }

func (a *app) heading() (string, string) {
	switch a.pageName() {
	case "maintenance":
		if i := a.d.Installed; i != nil {
			return a.d.Name + " is already installed", i.Headline(a.d.Name)
		}
	case "review":
		if v := strings.ToLower(a.verb()); a.a.Action != "" {
			return "Ready to " + v, "Check these details. Nothing changes until you press " + a.verb() + "."
		}
	case "progress":
		if a.a.Action == uistate.ActionUninstall {
			return "Uninstalling", "Please wait while the files are removed."
		}
		if a.a.Action != "" {
			return firstOf(map[string]string{"Update": "Updating", "Repair": "Repairing"}[a.verb()], "Installing"), "Please wait while the files are put in place."
		}
	case "welcome":
		return "Welcome to " + a.d.Name, firstOf(a.d.UI.Subtitle, "This wizard installs "+a.d.Name+" on your computer.")
	case "finish":
		if a.failed != "" {
			if a.a.Action == "" || a.a.Action == uistate.ActionChange {
				return "Installation failed", "The installer stopped before it finished."
			}
			return a.verb() + " failed", "The installer stopped before it finished."
		}
		if a.a.Action == uistate.ActionUninstall {
			return "All done", a.d.Name + " was uninstalled."
		}
		return "All done", a.d.Name + " is installed."
	}
	t := pageTitles[a.pageName()]
	return t[0], t[1]
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (a *app) go_(i int) {
	if i < 0 || i >= len(a.pages) {
		return
	}
	for name, g := range a.groups {
		if name == a.pages[i] {
			g.Show()
		} else {
			g.Hide()
		}
	}
	a.page = i
	a.refreshButtons()
	a.side.Redraw()
	a.head.Redraw()
	a.win.Redraw()
	if a.pageName() == "components" {
		a.treeV.TakeFocus()
	}
	if a.pageName() == "review" {
		a.review.Redraw()
	}
}

func (a *app) refreshButtons() {
	name := a.pageName()
	a.back.set("Back", name != "welcome" && name != "maintenance" && name != "progress" && name != "finish")
	switch name {
	case "maintenance":
		next := "Next"
		if a.action == uistate.ActionUninstall {
			next = "Uninstall"
		}
		a.next.set(next, a.d.Installed != nil && len(a.d.Installed.Choices(a.d.Version)) > 0)
	case "review":
		a.next.set(a.verb(), true)
	case "progress":
		a.next.set("Installing…", false)
	case "finish":
		a.next.set("Finish", true)
	case "license":
		a.next.set("Next", a.accepted)
	default:
		a.next.set("Next", true)
	}
	if name == "finish" {
		a.cancel.set("Close", false)
		a.cancel.Hide()
	} else {
		a.cancel.Show()
		a.cancel.set("Cancel", true)
	}
}

func (a *app) onBack() {
	if a.pageName() == "review" && (a.a.Action == uistate.ActionUpdate || a.a.Action == uistate.ActionReinstall) {
		// those skipped the questions: back is to the choice
		a.a.Action = ""
		a.go_(0)
		return
	}
	a.go_(a.page - 1)
}

// chooseAction applies what was picked on the maintenance page: the answers start from what was chosen at install.
func (a *app) chooseAction() {
	ans, err := a.c.choose(a.a, a.action)
	if err != nil {
		a.fail(err.Error())
		return
	}
	a.a = ans
	if a.action == uistate.ActionUninstall {
		a.startInstall() // the same process machinery; the answers say uninstall
		return
	}
	a.applyAnswers()
	if a.action == uistate.ActionChange {
		a.go_(a.page + 1)
		return
	}
	a.go_(indexOf(a.pages, "review")) // an update or a repair keeps what was chosen
}

// applyAnswers makes the wizard's controls show a.a (filled from what was installed).
func (a *app) applyAnswers() {
	if d, err := a.c.describe(a.a); err == nil {
		a.d = d
		if a.tree != nil {
			a.tree.Reset(d)
		}
	}
	if a.tree == nil {
		return
	}
	a.tree.SetWanted(a.a.Components)
	a.treeV.clamp()
	a.treeV.Redraw()
	a.treeChanged()
	a.prefix.SetValue(firstOf(a.a.Prefix, a.d.Prefix))
	a.cardMe.set(a.a.Scope != "global")
	a.cardAll.set(a.a.Scope == "global")
	if a.a.AddPath != nil {
		a.pathTog.set(*a.a.AddPath)
	}
	for id, v := range a.a.Options {
		for _, o := range a.d.Options {
			if o.ID != id {
				continue
			}
			switch o.Type {
			case "bool":
				if ts := a.optTogs[id]; len(ts) == 1 {
					ts[0].set(v == "true")
				}
			case "choice":
				for i, ch := range o.Choices {
					if i < len(a.optTogs[id]) {
						a.optTogs[id][i].set(ch.Value == v)
					}
				}
			default:
				if in := a.optInput[id]; in != nil {
					in.SetValue(v)
				}
			}
		}
	}
}

func (a *app) onNext() {
	switch a.pageName() {
	case "maintenance":
		if a.action != "" {
			a.chooseAction()
		}
		return
	case "components":
		if ok, why := a.tree.Ready(); !ok {
			a.treeMsg.SetLabel(why)
			a.treeMsg.Redraw()
			return
		}
	case "location":
		if strings.TrimSpace(a.prefix.Value()) == "" {
			return
		}
	case "review":
		a.startInstall()
		return
	case "finish":
		a.finishUp()
		return
	}
	a.go_(a.page + 1)
}

func (a *app) onCancel() {
	if a.running != nil {
		_ = a.running.cmd.Process.Signal(syscall.SIGINT)
	}
	a.win.Hide()
}

func (a *app) finishUp() {
	if a.launch && a.finished && a.launchOffered() {
		if err := a.c.launch(a.answers(), a.d.Launch.Argv); err != nil {
			// stay open and say why, instead of closing as if it worked
			a.launchErr = err.Error()
			a.launch = false
			a.launchT.set(false)
			a.finBox.Redraw()
			return
		}
	}
	a.win.Hide()
}

func (a *app) startInstall() {
	ans := a.answers()
	cmd, err := a.c.command(ans)
	if err != nil {
		a.fail(err.Error())
		return
	}
	a.cmd, a.triedSudo, a.attempts = cmd, false, 0
	a.stepText, a.stepCur, a.stepTot = "Starting…", 0, 0
	a.logBuf.SetText("")
	a.bar.set(0, "")
	a.go_(indexOf(a.pages, "progress"))
	if cmd.Elevation == "sudo" {
		// no polkit here: the password is asked for in the wizard
		a.passwordThenRun("This needs administrator rights. Enter your password to continue.")
		return
	}
	a.run(cmd.Argv, "")
}

// run starts the process and follows what it reports.
func (a *app) run(argv []string, stdin string) {
	proc, err := startInstallWith(argv, stdin)
	if err != nil {
		a.fail(err.Error())
		return
	}
	a.running = proc
	go func() {
		for ev := range proc.events {
			ev := ev
			fltk.Awake(func() { a.onEvent(ev) })
		}
		err := <-proc.waitCh
		fltk.Awake(func() { a.onExit(err, proc) })
	}()
}

// passwordThenRun asks for the administrator password in the wizard and runs the install under sudo with it, which
// is what is left when the desktop has nothing that can ask (no polkit agent). The password goes to sudo's input,
// nowhere else, and is not kept.
func (a *app) passwordThenRun(message string) {
	fltk.AddTimeout(0.01, func() {
		pw, ok := a.askPassword(message)
		if !ok {
			a.fail("Cancelled: administrator rights were not given.")
			return
		}
		a.attempts++
		argv := append([]string{"sudo", "-S", "-p", "", "--"}, a.cmd.Plain...)
		a.cmd.Elevation = "password"
		a.appendLog("› Asking sudo for permission")
		a.run(argv, pw+"\n")
	})
}

func (a *app) onEvent(ev front.Event) {
	switch ev.Event {
	case "step":
		a.stepText = ev.Text
		if ev.Total > 0 {
			a.stepCur, a.stepTot = ev.Current, ev.Total
			a.bar.set(float64(ev.Current-1)/float64(ev.Total), fmt.Sprintf("%d of %d", ev.Current, ev.Total))
		}
		a.appendLog("› " + ev.Text)
		a.step.SetLabel(ev.Text)
		a.step.Redraw()
	case "log", "info":
		a.appendLog(ev.Text)
		if ev.Level == "warn" {
			a.notes = append(a.notes, ev.Text)
		}
	case "done":
		if ev.OK != nil && !*ev.OK {
			a.failed = ev.Text
		}
	}
}

func (a *app) appendLog(s string) {
	a.logs = append(a.logs, s)
	a.logBuf.Append(s + "\n")
	a.logView.SetInsertPosition(a.logBuf.Length())
	a.logView.ShowInsertPosition()
}

func (a *app) onExit(err error, proc *install) {
	a.running = nil
	errText := strings.TrimSpace(proc.stderr.String())
	if a.failed == "" && err != nil {
		code := proc.cmd.ProcessState.ExitCode()
		// the desktop could not ask (pkexec exits 127 when there is no polkit authority or agent): ask here instead
		if a.cmd.Elevation == "pkexec" && !a.triedSudo && (code == 127 || strings.Contains(errText, "Error getting authority") || strings.Contains(errText, "No authentication agent")) {
			a.triedSudo = true
			a.appendLog("› This desktop has no administrator prompt; asking here")
			a.passwordThenRun("This needs administrator rights, and this desktop has no prompt for them. Enter your password to continue.")
			return
		}
		// a wrong password: ask again, three times
		if a.cmd.Elevation == "password" && (strings.Contains(errText, "incorrect password") || strings.Contains(errText, "Sorry, try again") || strings.Contains(errText, "no password was provided")) && a.attempts < 3 {
			a.passwordThenRun("That password was not accepted. Enter your password to continue.")
			return
		}
		a.failed = errText
		if a.failed == "" {
			a.failed = err.Error()
		}
		switch {
		case strings.Contains(errText, "not in the sudoers"):
			a.failed = "Your account is not allowed to use sudo, so it cannot make changes for everyone. Ask an administrator, or install just for you."
		case a.cmd.Elevation == "pkexec" && (code == 126 || code == 127):
			a.failed += "\n\nAdministrator authorisation was refused or is not available in this session. From a terminal, run:\n  sudo " + a.rerunArgs()
		case a.cmd.Elevation == "password" && a.attempts >= 3:
			a.failed = "The administrator password was not accepted. From a terminal, run:\n  sudo " + a.rerunArgs()
		}
	}
	if a.failed == "" {
		a.finished = true
		a.bar.set(1, "Done")
	}
	a.fillFinish()
	a.go_(indexOf(a.pages, "finish"))
}

// rerunArgs is the command to run this same install from a terminal, as root (without the leading sudo).
func (a *app) rerunArgs() string {
	if a.a.Action == uistate.ActionUninstall {
		return a.exe + " uninstall --yes --scope " + firstOf(a.a.Scope, "global")
	}
	return a.exe + " " + strings.Join(a.answers().Args(), " ")
}

func (a *app) fail(msg string) {
	a.failed = msg
	a.fillFinish()
	a.go_(indexOf(a.pages, "finish"))
}

func indexOf(l []string, s string) int {
	for i, x := range l {
		if x == s {
			return i
		}
	}
	return 0
}

// browse lets the person pick a folder. FLTK's own chooser is used rather than the
// native one: the native chooser needs GTK at run time and stays blank without it.
// It runs from the main loop, not from inside the button's event handler.
func (a *app) browse() {
	start := strings.TrimSpace(a.prefix.Value())
	// open at the nearest folder that exists and can be read
	for start != "" && start != "/" {
		if _, err := os.ReadDir(start); err == nil {
			break
		}
		start = filepath.Dir(start)
	}
	if start == "" || start == "." {
		start, _ = os.UserHomeDir()
	}
	start = strings.TrimRight(start, "/") + "/"
	fltk.AddTimeout(0.01, func() {
		fc := fltk.NewFileChooser(start, "*", fltk.FileChooser_DIRECTORY|fltk.FileChooser_CREATE, "Choose the install location")
		defer fc.Destroy()
		fc.Show()
		for fc.Shown() {
			fltk.Wait(0.05)
		}
		if sel := fc.Selection(); len(sel) > 0 && sel[0] != "" {
			a.prefix.SetValue(strings.TrimRight(sel[0], "/"))
			a.prefix.Redraw()
		}
	})
}

func (a *app) setScope(scope string) {
	if a.a.Scope == scope {
		return
	}
	a.a.Scope = scope
	a.a.Prefix = ""
	d, err := a.c.describe(a.a)
	if err == nil {
		a.d = d
		a.prefix.SetValue(d.Prefix)
		a.tree.Reset(d)
		a.treeV.clamp()
		a.treeV.Redraw()
	}
	a.cardMe.set(scope == "user")
	a.cardAll.set(scope == "global")
}

func openURL(u string) { _ = exec.Command("xdg-open", u).Start() }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
