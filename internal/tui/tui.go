// Package tui is the full-screen terminal installer. It mirrors the graphical
// wizard step for step and is driven by the same wizard session.
package tui

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/waypointmu/lsinst/internal/front"
	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/wizard"
)

var ErrCancelled = errors.New("cancelled")

type Config struct {
	Session *wizard.Session
	Runner  wizard.Runner
	Answers wizard.Answers
	Stdin   io.Reader
	Stdout  io.Writer
}

type row struct {
	c      lifecycle.ComponentInfo
	indent int
}

type model struct {
	cfg    Config
	d      lifecycle.Description
	a      wizard.Answers
	th     theme
	st     styles
	pages  []string
	page   int
	w, h   int
	err    error
	status string

	// components
	rows      []row
	cursor    int
	collapsed map[string]bool
	chosen    map[string]bool
	prev      wizard.Preview

	// location and options
	field  int
	prefix textinput.Model
	opt    int
	optIn  textinput.Model

	// install
	proc     *wizard.Process
	step     string
	cur, tot int
	logs     []string
	failed   string
	finished bool
	launch   bool
	cancel   context.CancelFunc
}

type eventMsg front.Event
type streamEnd struct{ err error }
type sudoDone struct{ err error }

func Run(cfg Config) error {
	d, err := cfg.Session.Describe(cfg.Answers)
	if err != nil {
		return err
	}
	m := newModel(cfg, d)
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if cfg.Stdin != nil {
		opts = append(opts, tea.WithInput(cfg.Stdin))
	}
	if cfg.Stdout != nil {
		opts = append(opts, tea.WithOutput(cfg.Stdout))
	}
	final, err := tea.NewProgram(m, opts...).Run()
	if err != nil {
		return err
	}
	fm := final.(*model)
	if fm.err != nil {
		return fm.err
	}
	if fm.failed != "" {
		return errors.New(fm.failed)
	}
	if !fm.finished {
		return ErrCancelled
	}
	return nil
}

func newModel(cfg Config, d lifecycle.Description) *model {
	th := newTheme(d.UI.Accent)
	m := &model{cfg: cfg, d: d, a: cfg.Answers, th: th, st: th.styles(), pages: d.Pages,
		collapsed: map[string]bool{}, chosen: map[string]bool{}}
	if m.a.Scope == "" {
		m.a.Scope = "user"
	}
	if m.a.Options == nil {
		m.a.Options = map[string]string{}
	}
	for _, id := range firstNonEmpty(m.a.Components, d.Defaults) {
		m.chosen[id] = true
	}
	m.prefix = textinput.New()
	m.prefix.Prompt = ""
	m.prefix.CharLimit = 400
	m.prefix.SetValue(firstNonEmptyStr(m.a.Prefix, d.Prefix))
	m.optIn = textinput.New()
	m.optIn.Prompt = ""
	if d.Launch != nil {
		m.launch = d.Launch.Default
	}
	m.rebuild()
	return m
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) pageName() string { return m.pages[m.page] }

func (m *model) rebuild() {
	m.rows = m.rows[:0]
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, c := range m.d.Components {
			if c.Parent != parent {
				continue
			}
			m.rows = append(m.rows, row{c, depth})
			if c.Group && !m.collapsed[c.ID] {
				walk(c.ID, depth+1)
			}
		}
	}
	walk("", 0)
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	p, _ := m.cfg.Session.Preview(m.a, m.wanted())
	m.prev = p
}

func (m *model) wanted() []string {
	var out []string
	for id, v := range m.chosen {
		if v {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func (m *model) installed() map[string]bool {
	in := map[string]bool{}
	for _, id := range m.prev.Order {
		in[id] = true
	}
	return in
}

func (m *model) leaves(c lifecycle.ComponentInfo) []string {
	if !c.Group {
		return []string{c.ID}
	}
	var out []string
	for _, o := range m.d.Components {
		if o.Parent == c.ID {
			out = append(out, m.leaves(o)...)
		}
	}
	return out
}

func (m *model) available(id string) bool {
	for _, c := range m.d.Components {
		if c.ID == id {
			return c.Unavailable == ""
		}
	}
	return false
}

func (m *model) toggle() {
	if m.cursor >= len(m.rows) {
		return
	}
	c := m.rows[m.cursor].c
	if c.Unavailable != "" {
		m.status = c.Title + " is not available: " + c.Unavailable
		return
	}
	in := m.installed()
	var leaves []string
	for _, id := range m.leaves(c) {
		if m.available(id) {
			leaves = append(leaves, id)
		}
	}
	allOn := len(leaves) > 0
	for _, id := range leaves {
		if !in[id] {
			allOn = false
		}
	}
	old := map[string]bool{}
	for k, v := range m.chosen {
		old[k] = v
	}
	m.status = ""
	for _, id := range leaves {
		if allOn {
			if by := m.prev.Needed[id]; len(by) > 0 {
				m.status = id + " is needed by " + strings.Join(by, ", ")
				continue
			}
			delete(m.chosen, id)
		} else {
			m.chosen[id] = true
		}
	}
	m.rebuild()
	if m.prev.Error != "" {
		m.status = m.prev.Error
		m.chosen = old
		m.rebuild()
	}
}

func (m *model) setAll(on bool) {
	m.chosen = map[string]bool{}
	if on {
		for _, c := range m.d.Components {
			if !c.Group && c.Unavailable == "" {
				m.chosen[c.ID] = true
			}
		}
	}
	m.rebuild()
}

func (m *model) setDefaults() {
	m.chosen = map[string]bool{}
	for _, id := range m.d.Defaults {
		m.chosen[id] = true
	}
	m.rebuild()
}

// redescribe reloads the description after the scope changed, which can change
// which components are available and where the program goes.
func (m *model) redescribe() {
	m.a.Prefix = ""
	m.a.Components = nil
	d, err := m.cfg.Session.Describe(m.a)
	if err != nil {
		m.status = err.Error()
		return
	}
	m.d = d
	m.prefix.SetValue(d.Prefix)
	for id := range m.chosen {
		if !m.available(id) {
			delete(m.chosen, id)
		}
	}
	m.rebuild()
}

func (m *model) answers() wizard.Answers {
	a := m.a
	a.Components = m.wanted()
	a.Prefix = strings.TrimSpace(m.prefix.Value())
	if a.Prefix == m.d.Prefix {
		a.Prefix = ""
	}
	return a
}

func (m *model) visibleOptions() []lifecycle.OptionInfo {
	var out []lifecycle.OptionInfo
	for _, o := range m.d.Options {
		if !o.Hidden {
			out = append(out, o)
		}
	}
	return out
}

func (m *model) optionValue(o lifecycle.OptionInfo) string {
	if v, ok := m.a.Options[o.ID]; ok {
		return v
	}
	return o.Default
}

func (m *model) next() tea.Cmd {
	switch m.pageName() {
	case "components":
		if m.prev.Error != "" {
			m.status = m.prev.Error
			return nil
		}
		if len(m.prev.Order) == 0 {
			m.status = "Choose at least one component."
			return nil
		}
	case "location":
		if strings.TrimSpace(m.prefix.Value()) == "" {
			m.status = "Choose an install location."
			return nil
		}
	case "review":
		return m.startInstall()
	}
	m.status = ""
	if m.page < len(m.pages)-1 {
		m.page++
		m.focusPage()
	}
	return nil
}

func (m *model) back() {
	if m.pageName() == "progress" || m.pageName() == "finish" || m.page == 0 {
		return
	}
	m.status = ""
	m.page--
	m.focusPage()
}

func (m *model) focusPage() {
	m.prefix.Blur()
	m.optIn.Blur()
	m.field, m.opt = 0, 0
}

func (m *model) startInstall() tea.Cmd {
	m.page = indexOf(m.pages, "progress")
	if m.page < 0 {
		m.page = len(m.pages) - 1
	}
	a := m.answers()
	if wizard.NeedsRoot(a) {
		m.step = "Waiting for administrator authorisation"
		return tea.ExecProcess(exec.Command("sudo", "-v"), func(err error) tea.Msg { return sudoDone{err} })
	}
	return m.launchProcess()
}

func (m *model) launchProcess() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	r := m.cfg.Runner
	r.Graphical = false
	proc, err := r.Start(ctx, m.answers())
	if err != nil {
		m.failed = err.Error()
		m.toFinish()
		return nil
	}
	m.proc = proc
	m.step = "Starting"
	return waitEvent(proc)
}

func waitEvent(p *wizard.Process) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-p.Events
		if !ok {
			return streamEnd{p.Wait()}
		}
		return eventMsg(ev)
	}
}

func (m *model) toFinish() {
	if i := indexOf(m.pages, "finish"); i >= 0 {
		m.page = i
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case sudoDone:
		if msg.err != nil {
			m.failed = "administrator authorisation failed"
			m.toFinish()
			return m, nil
		}
		return m, m.launchProcess()
	case eventMsg:
		ev := front.Event(msg)
		switch ev.Event {
		case "step":
			m.step = ev.Text
			if ev.Total > 0 {
				m.cur, m.tot = ev.Current, ev.Total
			}
			m.logs = append(m.logs, "› "+ev.Text)
		case "log", "info":
			m.logs = append(m.logs, ev.Text)
		case "done":
			if ev.OK != nil && !*ev.OK {
				m.failed = ev.Text
			}
		}
		return m, waitEvent(m.proc)
	case streamEnd:
		if m.failed == "" && msg.err != nil {
			m.failed = msg.err.Error()
		}
		if m.failed == "" {
			m.finished = true
		}
		m.toFinish()
		return m, nil
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m *model) typing() bool { return m.prefix.Focused() || m.optIn.Focused() }

func (m *model) key(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := k.String()
	if s == "ctrl+c" {
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	}
	page := m.pageName()
	if page == "progress" {
		return m, nil
	}
	if m.typing() {
		return m, m.typingKey(k)
	}
	switch s {
	case "q":
		if page != "finish" {
			return m, tea.Quit
		}
	case "esc", "backspace", "b":
		m.back()
		return m, nil
	}
	switch page {
	case "welcome", "license":
		if s == "enter" || s == "right" || s == "n" {
			return m, m.next()
		}
	case "components":
		return m, m.componentsKey(s)
	case "location":
		return m, m.locationKey(s)
	case "options":
		return m, m.optionsKey(s)
	case "review":
		if s == "enter" || s == "i" {
			return m, m.next()
		}
	case "finish":
		switch s {
		case " ":
			if m.d.Launch != nil && m.failed == "" {
				m.launch = !m.launch
			}
		case "enter", "q":
			if m.launch && m.failed == "" && m.d.Launch != nil {
				_ = wizard.Launch(m.d, m.d.Launch.Argv)
			}
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *model) typingKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "enter", "esc", "tab":
		m.prefix.Blur()
		m.optIn.Blur()
		if m.pageName() == "options" {
			if vis := m.visibleOptions(); m.opt < len(vis) && vis[m.opt].Type == "string" {
				m.a.Options[vis[m.opt].ID] = m.optIn.Value()
			}
		}
		return nil
	}
	var cmd tea.Cmd
	if m.prefix.Focused() {
		m.prefix, cmd = m.prefix.Update(k)
	} else {
		m.optIn, cmd = m.optIn.Update(k)
	}
	return cmd
}

func (m *model) componentsKey(s string) tea.Cmd {
	switch s {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
	case " ", "x":
		m.toggle()
	case "a":
		m.setAll(true)
	case "d":
		m.setDefaults()
	case "n":
		m.setAll(false)
	case "left", "right", "e":
		if m.cursor < len(m.rows) && m.rows[m.cursor].c.Group {
			id := m.rows[m.cursor].c.ID
			m.collapsed[id] = s == "left" || (s == "e" && !m.collapsed[id])
			m.rebuild()
		}
	case "enter", "tab":
		return m.next()
	}
	return nil
}

func (m *model) locationKey(s string) tea.Cmd {
	switch s {
	case "up", "k":
		if m.field > 0 {
			m.field--
		}
	case "down", "j", "tab":
		if m.field < 2 {
			m.field++
		}
	case " ", "left", "right":
		switch m.field {
		case 0:
			if m.a.Scope == "global" {
				m.a.Scope = "user"
			} else {
				m.a.Scope = "global"
			}
			m.redescribe()
		case 2:
			t := m.a.AddPath == nil || !*m.a.AddPath
			m.a.AddPath = &t
		}
	case "enter":
		if m.field == 1 {
			m.prefix.Focus()
			return textinput.Blink
		}
		return m.next()
	case "e":
		if m.field == 1 {
			m.prefix.Focus()
			return textinput.Blink
		}
	case "n":
		return m.next()
	}
	if m.field == 1 && (s == "i" || s == "/") {
		m.prefix.Focus()
	}
	return nil
}

func (m *model) optionsKey(s string) tea.Cmd {
	vis := m.visibleOptions()
	switch s {
	case "up", "k":
		if m.opt > 0 {
			m.opt--
		}
	case "down", "j", "tab":
		if m.opt < len(vis)-1 {
			m.opt++
		}
	case " ", "left", "right", "enter":
		if m.opt >= len(vis) {
			return m.next()
		}
		o := vis[m.opt]
		switch o.Type {
		case "bool":
			if m.optionValue(o) == "true" {
				m.a.Options[o.ID] = "false"
			} else {
				m.a.Options[o.ID] = "true"
			}
		case "choice":
			cur := 0
			for i, c := range o.Choices {
				if c.Value == m.optionValue(o) {
					cur = i
				}
			}
			m.a.Options[o.ID] = o.Choices[(cur+1)%len(o.Choices)].Value
		case "string":
			m.optIn.SetValue(m.optionValue(o))
			m.optIn.Focus()
			return textinput.Blink
		}
	case "n":
		return m.next()
	}
	return nil
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func firstNonEmpty(lists ...[]string) []string {
	for _, l := range lists {
		if len(l) > 0 {
			return l
		}
	}
	return nil
}

func firstNonEmptyStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
