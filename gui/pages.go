package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pwiecz/go-fltk"

	"github.com/waypointmu/lsinst/internal/uistate"
)

func (a *app) buildPage(name string, g *fltk.Group) {
	switch name {
	case "maintenance":
		a.buildMaintenance()
	case "welcome":
		a.buildWelcome()
	case "license":
		a.buildLicense()
	case "components":
		a.buildComponents()
	case "location":
		a.buildLocation()
	case "options":
		a.buildOptions()
	case "review":
		a.buildReview()
	case "progress":
		a.buildProgress()
	case "finish":
		a.buildFinish()
	}
}

// buildMaintenance is the first page when the app is already installed: update or repair, change, uninstall.
func (a *app) buildMaintenance() {
	inst := a.d.Installed
	if inst == nil {
		return
	}
	list := inst.Choices(a.d.Version)
	if len(list) == 0 {
		canvas(contentX, contentY, contentW, contentH, func(x, y, w, h int) {
			fill_(x, y, w, h, a.p.bg)
			text("It cannot be changed here: "+inst.Locked+".", x, y+8, w, 80, fltk.HELVETICA, 15, a.p.warn, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
		})
		return
	}
	label(contentX, contentY, contentW, "What would you like to do?", a.p)
	a.action = list[0].Action
	for i, c := range list {
		i, c := i, c
		card := newCard(a.p, contentX, contentY+30+i*96, contentW, 84, c.Label, c.Note, i == 0, func() {
			a.action = c.Action
			for j, other := range a.actCards {
				other.set(j == i)
			}
			a.refreshButtons()
		})
		a.actCards = append(a.actCards, card)
	}
}

func (a *app) buildWelcome() {
	canvas(contentX, contentY, contentW, contentH, func(x, y, w, h int) {
		fill_(x, y, w, h, a.p.bg)
		body := a.d.UI.Welcome
		if body == "" {
			body = a.d.Summary
		}
		if body == "" {
			body = "This wizard installs " + a.d.Name + " on your computer."
		}
		text(body, x, y+8, w, 120, fltk.HELVETICA, 16, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
		steps := "You will choose what to install, who it is for, and where it goes. Nothing changes on your computer until you confirm on the last page."
		text(steps, x, y+96, w, 70, fltk.HELVETICA, 14, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
		fltk.DrawBox(fltk.RFLAT_BOX, x, y+190, w, 112, a.p.border)
		fltk.DrawBox(fltk.RFLAT_BOX, x+1, y+191, w-2, 110, a.p.panel)
		rows := [][2]string{{"Version", a.d.Version}}
		if a.d.License != "" {
			rows = append(rows, [2]string{"License", a.d.License})
		}
		if a.d.Homepage != "" {
			rows = append(rows, [2]string{"Website", a.d.Homepage})
		}
		for i, r := range rows {
			text(r[0], x+20, y+204+i*30, 100, 24, fltk.HELVETICA, 14, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
			text(r[1], x+120, y+204+i*30, w-140, 24, fltk.HELVETICA, 14, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		}
	})
}

func (a *app) buildLicense() {
	body := ""
	if b, err := os.ReadFile(a.d.UI.License); err == nil {
		body = string(b)
	}
	buf := fltk.NewTextBuffer()
	buf.SetText(body)
	v := fltk.NewTextDisplay(contentX, contentY, contentW, contentH-54)
	v.SetBuffer(buf)
	v.SetColor(a.p.panel)
	v.SetTextColor(a.p.text)
	v.SetTextSize(13)
	v.SetBox(fltk.FLAT_BOX)
	a.license = newToggle(a.p, contentX, contentY+contentH-40, contentW, 32, "I accept the terms of the license", "", false, false, func(on bool) {
		a.accepted = on
		a.refreshButtons()
	})
}

func (a *app) buildComponents() {
	a.tree = uistate.NewTree(a.d, a.a.Components, func(want []string) (uistate.Preview, error) {
		return a.c.preview(a.answers2(), want)
	})
	treeW := contentW - 220
	treeH := contentH - 104
	a.treeV = newTreeView(a.p, contentX, contentY, treeW, treeH, a.tree, a.treeChanged)

	a.detail = canvas(contentX+treeW+16, contentY, contentW-treeW-16, treeH, a.drawDetail)
	a.treeMsg = fltk.NewBox(fltk.NO_BOX, contentX, contentY+treeH+8, contentW, 24)
	a.treeMsg.SetDrawHandler(func(func()) {
		fill_(a.treeMsg.X(), a.treeMsg.Y(), a.treeMsg.W(), a.treeMsg.H(), a.p.bg)
		if a.tree.Status != "" {
			text(a.tree.Status, a.treeMsg.X(), a.treeMsg.Y(), a.treeMsg.W(), a.treeMsg.H(), fltk.HELVETICA, 13, a.p.warn, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		} else if l := a.treeMsg.Label(); l != "" {
			text(l, a.treeMsg.X(), a.treeMsg.Y(), a.treeMsg.W(), a.treeMsg.H(), fltk.HELVETICA, 13, a.p.bad, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		} else {
			text(a.sizeLine(), a.treeMsg.X(), a.treeMsg.Y(), a.treeMsg.W(), a.treeMsg.H(), fltk.HELVETICA, 13, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		}
	})
	by := contentY + treeH + 42
	newButton(a.p, contentX, by, 120, 32, "Select all", false, func() { a.tree.SetAll(true); a.treeChanged() })
	newButton(a.p, contentX+130, by, 130, 32, "Deselect all", false, func() { a.tree.SetAll(false); a.treeChanged() })
	newButton(a.p, contentX+270, by, 110, 32, "Defaults", false, func() { a.tree.SetDefaults(); a.treeChanged() })
}

// answers2 is the answers for a preview: the choice itself is passed separately.
func (a *app) answers2() uistate.Answers {
	ans := a.a
	ans.Components = nil
	return ans
}

func (a *app) treeChanged() {
	a.treeMsg.SetLabel("")
	a.treeV.clamp()
	a.treeV.Redraw()
	a.detail.Redraw()
	a.treeMsg.Redraw()
}

func (a *app) sizeLine() string {
	var total int64
	byID := map[string]int64{}
	for _, c := range a.d.Components {
		byID[c.ID] = c.Size
	}
	for _, id := range a.tree.Current.Order {
		total += byID[id]
	}
	n := len(a.tree.Current.Order)
	s := fmt.Sprintf("%d component%s selected", n, map[bool]string{true: "", false: "s"}[n == 1])
	if total > 0 {
		s += fmt.Sprintf(" · about %s", human(total))
	}
	return s
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n/1024+1)
}

func (a *app) drawDetail(x, y, w, h int) {
	fill_(x, y, w, h, a.p.bg)
	fltk.DrawBox(fltk.RFLAT_BOX, x, y, w, h, a.p.border)
	fltk.DrawBox(fltk.RFLAT_BOX, x+1, y+1, w-2, h-2, a.p.panel)
	i := a.treeV.cursor
	if i < 0 || i >= len(a.tree.Rows) {
		return
	}
	c := a.tree.Rows[i].Info
	text(c.Title, x+14, y+14, w-28, 44, fltk.HELVETICA_BOLD, 15, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
	desc := c.Description
	if desc == "" {
		desc = "No description."
	}
	text(desc, x+14, y+62, w-28, h-150, fltk.HELVETICA, 13, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
	var facts []string
	if len(c.Depends) > 0 {
		facts = append(facts, "Needs: "+a.titles(c.Depends))
	}
	if by := a.tree.Current.Needed[c.ID]; len(by) > 0 {
		facts = append(facts, "Needed by: "+a.titles(by))
	}
	if c.Size > 0 {
		facts = append(facts, "Size: "+human(c.Size))
	}
	if c.Bundled {
		facts = append(facts, "Included in this installer")
	}
	if c.Unavailable != "" {
		facts = append(facts, "Unavailable: "+c.Unavailable)
	}
	text(strings.Join(facts, "\n"), x+14, y+h-88, w-28, 80, fltk.HELVETICA, 12, a.p.faint, fltk.ALIGN_LEFT|fltk.ALIGN_BOTTOM|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
}

func label(x, y, w int, s string, p palette) *fltk.Box {
	return canvas(x, y, w, 22, func(x, y, w, h int) {
		fill_(x, y, w, h, p.bg)
		text(s, x, y, w, h, fltk.HELVETICA_BOLD, 14, p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
	})
}

func (a *app) styleInput(in *fltk.Input) {
	in.SetColor(a.p.panel)
	in.SetSelectionColor(a.p.accent)
	in.SetBox(fltk.FLAT_BOX)
}

func (a *app) buildLocation() {
	label(contentX, contentY, contentW, "Install for", a.p)
	a.cardMe = newCard(a.p, contentX, contentY+28, contentW, 78, "Just me",
		"Installs in your own folders. No administrator password needed.", a.a.Scope != "global", func() { a.setScope("user") })
	a.cardAll = newCard(a.p, contentX, contentY+116, contentW, 78, "Everyone on this computer",
		"Installs system-wide. You will be asked for an administrator password.", a.a.Scope == "global", func() { a.setScope("global") })

	label(contentX, contentY+214, contentW, "Install location", a.p)
	a.prefix = fltk.NewInput(contentX, contentY+242, contentW-124, 34)
	a.styleInput(a.prefix)
	a.prefix.SetValue(firstOf(a.a.Prefix, a.d.Prefix))
	newButton(a.p, contentX+contentW-110, contentY+242, 110, 34, "Browse…", false, a.browse)

	on := a.a.AddPath == nil || *a.a.AddPath
	a.pathTog = newToggle(a.p, contentX, contentY+306, contentW, 52, "Add the program folder to PATH",
		"So you can start it by name from a terminal. This is reversible.", false, on, func(v bool) { a.a.AddPath = &v })
}

func (a *app) buildOptions() {
	a.optInput = map[string]*fltk.Input{}
	a.optTogs = map[string][]*toggle{}
	if a.a.Options == nil {
		a.a.Options = map[string]string{}
	}
	y := contentY
	for _, o := range a.d.Options {
		if o.Hidden {
			continue
		}
		o := o
		cur := firstOf(a.a.Options[o.ID], o.Default)
		switch o.Type {
		case "bool":
			t := newToggle(a.p, contentX, y, contentW, 52, o.Label, o.Description, false, cur == "true", func(v bool) {
				a.a.Options[o.ID] = fmt.Sprint(v)
			})
			a.optTogs[o.ID] = []*toggle{t}
			y += 62
		case "choice":
			label(contentX, y, contentW, o.Label, a.p)
			y += 28
			var group []*toggle
			for _, ch := range o.Choices {
				ch := ch
				t := newToggle(a.p, contentX, y, contentW, 30, ch.Label, "", true, ch.Value == cur, func(bool) {
					a.a.Options[o.ID] = ch.Value
					for _, other := range a.optTogs[o.ID] {
						other.set(other.label == ch.Label)
					}
				})
				group = append(group, t)
				y += 34
			}
			a.optTogs[o.ID] = group
			y += 14
		default:
			label(contentX, y, contentW, o.Label, a.p)
			in := fltk.NewInput(contentX, y+28, contentW, 34)
			a.styleInput(in)
			in.SetValue(cur)
			in.SetCallback(func() { a.a.Options[o.ID] = in.Value() })
			a.optInput[o.ID] = in
			y += 78
		}
	}
}

func (a *app) buildReview() {
	a.review = canvas(contentX, contentY, contentW, contentH, func(x, y, w, h int) {
		fill_(x, y, w, h, a.p.bg)
		ans := a.answers()
		lines := uistate.Summary(a.d, ans, a.tree.Current.Order)
		fltk.DrawBox(fltk.RFLAT_BOX, x, y, w, 40+len(lines)*0, a.p.bg)
		cy := y
		for _, l := range lines {
			lh := 30
			if l.Label == "Components" {
				lh = 30 + 20*(len(a.tree.Current.Order)/3)
			}
			fltk.DrawBox(fltk.RFLAT_BOX, x, cy, w, lh-4, a.p.panel)
			text(l.Label, x+16, cy, 230, lh-4, fltk.HELVETICA, 14, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE)
			text(l.Value, x+250, cy, w-266, lh-4, fltk.HELVETICA_BOLD, 14, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
			cy += lh
		}
		cmd := filepath.Base(a.exe) + " " + strings.Join(ans.Args(), " ")
		text("The same install from a terminal:", x, h-96+y, w, 20, fltk.HELVETICA, 12, a.p.faint, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
		fltk.DrawBox(fltk.RFLAT_BOX, x, y+h-72, w, 66, a.p.panel)
		text(cmd, x+12, y+h-68, w-24, 58, fltk.COURIER, 12, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
	})
}

func (a *app) buildProgress() {
	a.step = fltk.NewBox(fltk.NO_BOX, contentX, contentY, contentW, 26, "Starting…")
	a.step.SetDrawHandler(func(func()) {
		fill_(a.step.X(), a.step.Y(), a.step.W(), a.step.H(), a.p.bg)
		text(a.step.Label(), a.step.X(), a.step.Y(), a.step.W(), a.step.H(), fltk.HELVETICA, 15, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
	})
	a.bar = newBar(a.p, contentX, contentY+34, contentW, 26)
	a.logBuf = fltk.NewTextBuffer()
	a.logView = fltk.NewTextDisplay(contentX, contentY+80, contentW, contentH-80)
	a.logView.SetBuffer(a.logBuf)
	a.logView.SetColor(a.p.panel)
	a.logView.SetTextColor(a.p.dim)
	a.logView.SetTextFont(fltk.COURIER)
	a.logView.SetTextSize(12)
	a.logView.SetBox(fltk.FLAT_BOX)
}

func (a *app) buildFinish() {
	a.finBox = canvas(contentX, contentY, contentW, contentH-60, func(x, y, w, h int) {
		fill_(x, y, w, h, a.p.bg)
		if a.failed != "" {
			fltk.SetDrawColor(a.p.bad)
			fltk.DrawPie(x, y+4, 40, 40, 0, 360)
			text("×", x, y+4, 40, 40, fltk.HELVETICA_BOLD, 28, a.p.bg, fltk.ALIGN_CENTER)
			text(a.failed, x+60, y, w-60, 140, fltk.HELVETICA, 14, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
			if n := len(a.logs); n > 0 {
				tail := a.logs
				if n > 8 {
					tail = a.logs[n-8:]
				}
				fltk.DrawBox(fltk.RFLAT_BOX, x, y+160, w, h-160, a.p.panel)
				text(strings.Join(tail, "\n"), x+12, y+168, w-24, h-176, fltk.COURIER, 12, a.p.dim, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE)
			}
			return
		}
		fltk.SetDrawColor(a.p.ok)
		fltk.DrawPie(x, y+4, 40, 40, 0, 360)
		fltk.SetDrawColor(a.p.bg)
		fltk.SetLineStyle(fltk.SOLID, 4)
		fltk.DrawLine2(x+11, y+25, x+18, y+32, x+30, y+16)
		fltk.SetLineStyle(fltk.SOLID, 0)
		msg := firstOf(a.d.UI.Finished, a.d.Name+" is installed.")
		if a.a.Action == uistate.ActionUninstall {
			msg = a.d.Name + " was uninstalled. Your own settings and files were kept."
		}
		text(msg, x+60, y+6, w-60, 60, fltk.HELVETICA, 17, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
		ny := y + 150
		notes := a.notes
		if a.launchErr != "" {
			notes = append(append([]string{}, notes...), a.launchErr)
		}
		if len(notes) > 0 {
			nh := h - 150
			fltk.DrawBox(fltk.RFLAT_BOX, x, ny, w, nh, a.p.warn)
			fltk.DrawBox(fltk.RFLAT_BOX, x+2, ny+2, w-4, nh-4, a.p.panel)
			text("Please note", x+14, ny+10, w-28, 22, fltk.HELVETICA_BOLD, 14, a.p.warn, fltk.ALIGN_LEFT|fltk.ALIGN_INSIDE)
			text(strings.Join(notes, "\n\n"), x+14, ny+38, w-28, nh-46, fltk.HELVETICA, 13, a.p.text, fltk.ALIGN_LEFT|fltk.ALIGN_TOP|fltk.ALIGN_INSIDE|fltk.ALIGN_WRAP)
		}
	})
	if a.d.Launch != nil {
		a.launch = a.d.Launch.Default
		a.launchT = newToggle(a.p, contentX+60, contentY+82, contentW-60, 34, a.d.Launch.Label, "", false, a.launch, func(v bool) { a.launch = v })
		a.launchT.Hide()
	}
}

// fillFinish prepares the last page after the install ended.
func (a *app) fillFinish() {
	if a.launchT != nil {
		if a.failed == "" && a.a.Action != uistate.ActionUninstall && a.tree.LaunchOffered() {
			a.launchT.Show()
		} else {
			a.launchT.Hide()
		}
	}
	a.finBox.Redraw()
	a.head.Redraw()
}
