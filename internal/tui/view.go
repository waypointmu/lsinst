package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/waypointmu/lsinst/internal/uistate"
)

const (
	minWidth  = 76
	minHeight = 22
	sideWidth = 22
)

var stepNames = map[string]string{
	"welcome": "Welcome", "maintenance": "Installed", "license": "License", "components": "Components",
	"location": "Location", "options": "Options", "review": "Ready to install",
	"progress": "Installing", "finish": "Finished",
}

func (m *model) View() string {
	if m.w == 0 {
		return ""
	}
	if m.w < minWidth || m.h < minHeight {
		return fmt.Sprintf("\n  This installer needs a terminal of at least %dx%d (now %dx%d).\n  Enlarge the window, or run it with --front plain.\n", minWidth, minHeight, m.w, m.h)
	}
	title := m.d.UI.Title
	if title == "" {
		title = m.d.Name + " Setup"
	}
	right := "v" + m.d.Version
	pad := m.w - lipgloss.Width(title) - lipgloss.Width(right) - 4
	if pad < 1 {
		pad = 1
	}
	header := m.st.header.Width(m.w).Render(title + strings.Repeat(" ", pad) + right)

	bodyH := m.h - 3
	side := m.sidebar(bodyH)
	contentW := m.w - sideWidth - 5
	content := m.st.body.Width(m.w - sideWidth - 1).Height(bodyH).Render(m.content(contentW, bodyH-2))
	main := lipgloss.JoinHorizontal(lipgloss.Top, side, content)
	return lipgloss.JoinVertical(lipgloss.Left, header, main, m.footer())
}

func (m *model) sidebar(h int) string {
	var lines []string
	lines = append(lines, m.st.dim.Render("STEPS"), "")
	for i, p := range m.pages {
		name := stepNames[p]
		switch {
		case i < m.page:
			lines = append(lines, m.st.stepDone.Render(g.done+" "+name))
		case i == m.page:
			lines = append(lines, m.st.stepOn.Render(g.cur+" "+name))
		default:
			lines = append(lines, m.st.step.Render(g.todo+" "+name))
		}
	}
	return m.st.sidebar.Width(sideWidth).Height(h).Render(strings.Join(lines, "\n"))
}

func (m *model) heading(title, sub string) string {
	out := m.st.h1.Render(title)
	if sub != "" {
		out += "\n" + m.st.sub.Render(sub)
	}
	return out + "\n\n"
}

func (m *model) content(w, h int) string {
	switch m.pageName() {
	case "maintenance":
		return m.maintenance(w)
	case "welcome":
		return m.welcome(w)
	case "license":
		return m.heading("License", "") + m.d.UI.License
	case "components":
		return m.components(w, h)
	case "location":
		return m.location(w)
	case "options":
		return m.options(w)
	case "review":
		return m.review(w)
	case "progress":
		return m.progress(w, h)
	case "finish":
		return m.finish(w, h)
	}
	return ""
}

func wrap(s string, w int) string { return lipgloss.NewStyle().Width(w).Render(s) }

func (m *model) welcome(w int) string {
	text := m.d.UI.Welcome
	if text == "" {
		text = fmt.Sprintf("This wizard installs %s on your computer.", m.d.Name)
		if m.d.Summary != "" {
			text = m.d.Summary + "\n\n" + text
		}
	}
	out := m.heading("Welcome to the "+m.d.Name+" Setup", m.d.UI.Subtitle) + wrap(text, w)
	out += "\n\n" + wrap("You will choose what to install, who it is for, and where it goes. Nothing changes on your computer until you confirm on the last page.", w)
	return out
}

func (m *model) maintenance(w int) string {
	inst := m.d.Installed
	var b strings.Builder
	b.WriteString(m.heading(m.d.Name+" is already installed", inst.Headline(m.d.Name)))
	list := m.choices()
	if len(list) == 0 {
		b.WriteString(m.st.bad.Render(wrap("It cannot be changed here: "+inst.Locked+".", w)))
		return b.String()
	}
	if m.confirming {
		b.WriteString(m.st.bad.Render(wrap("Uninstall "+m.d.Name+"? Its files, PATH entries and libraries are removed. Your own settings and files are kept.", w)))
		b.WriteString("\n\n" + m.st.dim.Render("Enter to uninstall, any other key to go back."))
		return b.String()
	}
	b.WriteString("What would you like to do?\n\n")
	for i, c := range list {
		marker, label := "  ", m.st.row.Render(c.Label)
		if i == m.choice {
			marker, label = m.st.key.Render(g.cur+" "), m.st.rowOn.Render(c.Label)
		}
		b.WriteString(marker + label + "\n")
		b.WriteString("    " + m.st.dim.Render(wrap(c.Note, w-4)) + "\n\n")
	}
	if m.status != "" {
		b.WriteString(m.st.bad.Render(wrap(m.status, w)))
	}
	return b.String()
}

func (m *model) components(w, h int) string {
	var b strings.Builder
	b.WriteString(m.heading("Select components", "Choose what to install."))
	t := m.tree
	listH := h - 9
	if listH < 4 {
		listH = 4
	}
	start := 0
	if m.cursor >= listH {
		start = m.cursor - listH + 1
	}
	for i := start; i < len(t.Rows) && i < start+listH; i++ {
		r := t.Rows[i]
		mark := [3]string{"[ ]", "[-]", "[x]"}[t.State(r.Info)]
		note := t.Note(r.Info)
		style := m.st.row
		if note != "" && !r.Info.Group {
			style = m.st.locked
			note = "  " + g.dash + " " + note
		}
		arrow := "  "
		if r.Info.Group {
			arrow = g.open + " "
			if t.Collapsed[r.Info.ID] {
				arrow = g.shut + " "
			}
		}
		line := truncate(strings.Repeat("    ", r.Indent)+mark+" "+arrow+r.Info.Title+note, w)
		if i == m.cursor {
			line = m.st.rowOn.Render(padTo(line, w))
		} else {
			line = style.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	desc := ""
	if m.cursor < len(t.Rows) {
		desc = t.Rows[m.cursor].Info.Description
	}
	if m.status != "" {
		b.WriteString(m.st.bad.Render(wrap(m.status, w)))
	} else if desc != "" {
		b.WriteString(m.st.dim.Render(wrap(desc, w)))
	}
	return b.String()
}

func (m *model) location(w int) string {
	var b strings.Builder
	b.WriteString(m.heading("Where should it go?", ""))
	scope := "(•) Just me        ( ) Everyone on this computer (needs administrator rights)"
	if m.a.Scope == "global" {
		scope = "( ) Just me        (•) Everyone on this computer (needs administrator rights)"
	}
	b.WriteString(m.pick(0, "Install for", scope, w))
	pfx := m.prefix.View()
	if !m.prefix.Focused() && m.prefix.Value() == "" {
		pfx = m.st.dim.Render("(empty)")
	}
	b.WriteString(m.pick(1, "Location", pfx, w))
	path := "[x] Add the program directory to PATH"
	if m.a.AddPath != nil && !*m.a.AddPath {
		path = "[ ] Add the program directory to PATH"
	}
	b.WriteString(m.pick(2, "Shell", path, w))
	if m.status != "" {
		b.WriteString("\n" + m.st.bad.Render(m.status))
	}
	return b.String()
}

func (m *model) pick(i int, label, value string, w int) string {
	marker := "  "
	l := m.st.dim.Render(label)
	if m.field == i {
		marker = m.st.key.Render(g.cur + " ")
		l = m.st.key.Render(label)
	}
	return marker + l + "\n    " + truncate(value, w-4) + "\n\n"
}

func (m *model) options(w int) string {
	var b strings.Builder
	b.WriteString(m.heading("Options", ""))
	for i, o := range m.visibleOptions() {
		v := m.optionValue(o)
		var shown string
		switch o.Type {
		case "bool":
			shown = "[ ] " + o.Label
			if v == "true" {
				shown = "[x] " + o.Label
			}
		case "choice":
			label := v
			for _, c := range o.Choices {
				if c.Value == v {
					label = c.Label
				}
			}
			shown = o.Label + ": " + label
		default:
			if m.optIn.Focused() && m.opt == i {
				shown = o.Label + ": " + m.optIn.View()
			} else {
				shown = o.Label + ": " + v
			}
		}
		marker := "  "
		if m.opt == i {
			marker = m.st.key.Render(g.cur + " ")
		}
		b.WriteString(marker + shown + "\n")
		if o.Description != "" && m.opt == i {
			b.WriteString("    " + m.st.dim.Render(wrap(o.Description, w-4)) + "\n")
		}
	}
	return b.String()
}

func (m *model) review(w int) string {
	var b strings.Builder
	verb := strings.ToLower(m.verb())
	b.WriteString(m.heading("Ready to "+verb, "Check these details, then press Enter to "+verb+"."))
	for _, l := range uistate.Summary(m.d, m.answers(), m.tree.Current.Order) {
		b.WriteString(m.st.dim.Render(fmt.Sprintf("%-13s", l.Label)) + " " + wrap(l.Value, w-14) + "\n")
	}
	b.WriteString("\n" + m.st.dim.Render("Same thing, unattended:") + "\n")
	b.WriteString(m.st.dim.Render(wrap("  installer "+strings.Join(m.answers().Args(), " "), w)))
	return b.String()
}

func (m *model) progress(w, h int) string {
	var b strings.Builder
	b.WriteString(m.heading(map[string]string{"Install": "Installing", "Update": "Updating", "Repair": "Repairing", "Uninstall": "Uninstalling", "Apply": "Installing"}[m.verb()], m.step))
	frac := 0.0
	if m.tot > 0 {
		frac = float64(m.cur-1) / float64(m.tot)
		if frac < 0 {
			frac = 0
		}
	}
	barW := w - 8
	if barW < 10 {
		barW = 10
	}
	full := int(frac * float64(barW))
	bar := lipgloss.NewStyle().Foreground(m.th.accent).Render(strings.Repeat(g.full, full)) + m.st.dim.Render(strings.Repeat(g.empty, barW-full))
	b.WriteString(bar + fmt.Sprintf(" %3d%%\n\n", int(frac*100)))
	n := h - 8
	if n < 3 {
		n = 3
	}
	logs := m.logs
	if len(logs) > n {
		logs = logs[len(logs)-n:]
	}
	for _, l := range logs {
		b.WriteString(m.st.dim.Render(truncate(l, w)) + "\n")
	}
	return b.String()
}

func (m *model) finish(w, h int) string {
	var b strings.Builder
	if m.failed != "" {
		b.WriteString(m.heading(m.verb()+" failed", ""))
		b.WriteString(m.st.bad.Render(wrap(m.failed, w)) + "\n\n")
		n := h - 10
		if n < 3 {
			n = 3
		}
		logs := m.logs
		if len(logs) > n {
			logs = logs[len(logs)-n:]
		}
		for _, l := range logs {
			b.WriteString(m.st.dim.Render(truncate(l, w)) + "\n")
		}
		b.WriteString("\n" + m.st.dim.Render("Press Enter to close."))
		return b.String()
	}
	b.WriteString(m.heading("All done", ""))
	text := m.d.UI.Finished
	if text == "" {
		text = m.d.Name + " is installed."
	}
	if m.a.Action == uistate.ActionUninstall {
		text = m.d.Name + " was uninstalled. Your own settings and files were kept."
	}
	b.WriteString(m.st.ok.Render(g.done+" ") + wrap(text, w-2) + "\n\n")
	if m.tree.LaunchOffered() {
		box := "[ ] "
		if m.launch {
			box = "[x] "
		}
		b.WriteString(m.st.key.Render(box) + m.d.Launch.Label + "\n\n")
	}
	notes := m.notes
	if m.launchErr != "" {
		notes = append(append([]string{}, notes...), m.launchErr)
	}
	for _, n := range notes {
		b.WriteString(m.st.bad.Render("! ") + wrap(n, w-2) + "\n\n")
	}
	b.WriteString(m.st.dim.Render("Press Enter to finish."))
	return b.String()
}

func (m *model) footer() string {
	k := func(key, what string) string { return m.st.key.Render(key) + " " + what }
	var hints []string
	switch m.pageName() {
	case "maintenance":
		if m.confirming {
			hints = []string{k("Enter", "uninstall"), k("any other key", "back")}
		} else {
			hints = []string{k("↑↓", "move"), k("Enter", "choose"), k("q", "quit")}
		}
	case "welcome", "license":
		hints = []string{k("Enter", "continue"), k("q", "quit")}
	case "components":
		hints = []string{k("↑↓", "move"), k("Space", "toggle"), k("←→", "fold"), k("a", "all"), k("n", "none"), k("d", "defaults"), k("Enter", "next"), k("Esc", "back")}
	case "location":
		hints = []string{k("↑↓", "move"), k("Space", "change"), k("Enter", "edit/next"), k("Esc", "back")}
	case "options":
		hints = []string{k("↑↓", "move"), k("Space", "change"), k("n", "next"), k("Esc", "back")}
	case "review":
		hints = []string{k("Enter", strings.ToLower(m.verb())), k("Esc", "back")}
	case "progress":
		hints = []string{k("Ctrl+C", "cancel")}
	case "finish":
		if m.tree.LaunchOffered() && m.failed == "" {
			hints = append(hints, k("Space", "toggle launch"))
		}
		hints = append(hints, k("Enter", "finish"))
	}
	return m.st.footer.Width(m.w).Render(strings.Join(hints, "   "))
}

func truncate(s string, w int) string {
	if w <= 1 || lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r)) > w-1 {
		r = r[:len(r)-1]
	}
	return string(r) + g.ellipsis
}

func padTo(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
