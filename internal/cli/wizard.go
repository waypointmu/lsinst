package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/waypointmu/lsinst/internal/lifecycle"
	"github.com/waypointmu/lsinst/internal/wizard"
)

var errCancelled = errors.New("cancelled")

// plainWizard asks the questions one line at a time: no screen control, safe for
// logs, serial consoles and screen readers.
func plainWizard(sess *wizard.Session, a wizard.Answers, cfg Config) (wizard.Answers, error) {
	in := bufio.NewReader(cfg.Stdin)
	out := cfg.Stdout
	d, err := sess.Describe(a)
	if err != nil {
		return a, err
	}
	title := d.UI.Title
	if title == "" {
		title = "Install " + d.Name
	}
	fmt.Fprintf(out, "%s %s\n%s\n", title, d.Version, strings.Repeat("=", len(title)+1+len(d.Version)))
	if d.UI.Welcome != "" {
		fmt.Fprintf(out, "\n%s\n", d.UI.Welcome)
	} else if d.Summary != "" {
		fmt.Fprintf(out, "\n%s\n", d.Summary)
	}

	has := func(page string) bool {
		for _, p := range d.Pages {
			if p == page {
				return true
			}
		}
		return false
	}

	if has("location") {
		if a.Scope == "" {
			ans := ask(in, out, "\nInstall for (1) just me, or (2) everyone on this computer", "1")
			a.Scope = "user"
			if strings.HasPrefix(ans, "2") || strings.HasPrefix(strings.ToLower(ans), "e") {
				a.Scope = "global"
			}
		}
		if d, err = sess.Describe(a); err != nil {
			return a, err
		}
		if a.Prefix == "" {
			a.Prefix = ask(in, out, "Install location", d.Prefix)
		}
		if a.AddPath == nil {
			yes := yesNo(in, out, "Add the program directory to PATH?", "y")
			a.AddPath = &yes
		}
	}

	if has("components") {
		chosen := map[string]bool{}
		for _, id := range firstNonEmpty(a.Components, d.Defaults) {
			chosen[id] = true
		}
		if err := chooseComponents(in, out, sess, d, a, chosen); err != nil {
			return a, err
		}
		a.Components = nil
		for _, c := range d.Components {
			if chosen[c.ID] && !c.Group {
				a.Components = append(a.Components, c.ID)
			}
		}
	}

	if has("options") {
		for _, o := range d.Options {
			if o.Hidden {
				continue
			}
			if _, set := a.Options[o.ID]; set {
				continue
			}
			var v string
			switch o.Type {
			case "bool":
				v = strconv.FormatBool(yesNo(in, out, o.Label+"?", map[bool]string{true: "y", false: "n"}[o.Default == "true"]))
			case "choice":
				v = askChoice(in, out, o)
			default:
				v = ask(in, out, o.Label, o.Default)
			}
			if a.Options == nil {
				a.Options = map[string]string{}
			}
			a.Options[o.ID] = v
		}
	}

	p, err := sess.Preview(a, a.Components)
	if err != nil {
		return a, err
	}
	fmt.Fprintln(out, "\nReady to install:")
	for _, l := range wizard.Summary(d, a, p.Order) {
		fmt.Fprintf(out, "  %s\n", l)
	}
	if !yesNo(in, out, "\nInstall now?", "y") {
		return a, errCancelled
	}
	return a, nil
}

func chooseComponents(in *bufio.Reader, out io.Writer, sess *wizard.Session, d lifecycle.Description, a wizard.Answers, chosen map[string]bool) error {
	type row struct {
		c      lifecycle.ComponentInfo
		indent int
	}
	var rows []row
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, c := range d.Components {
			if c.Parent == parent {
				rows = append(rows, row{c, depth})
				walk(c.ID, depth+1)
			}
		}
	}
	walk("", 0)
	for {
		want := keys(chosen)
		p, _ := sess.Preview(a, want)
		in2 := map[string]bool{}
		for _, id := range p.Order {
			in2[id] = true
		}
		fmt.Fprintln(out, "\nComponents:")
		for i, r := range rows {
			mark := " "
			note := ""
			switch {
			case r.c.Unavailable != "":
				note = "  (" + r.c.Unavailable + ")"
			case r.c.Group:
				on, total := 0, 0
				for _, other := range rows {
					if other.c.Parent == r.c.ID && !other.c.Group && other.c.Unavailable == "" {
						total++
						if in2[other.c.ID] {
							on++
						}
					}
				}
				if total > 0 && on == total {
					mark = "x"
				} else if on > 0 {
					mark = "-"
				}
			case in2[r.c.ID]:
				mark = "x"
				if by := p.Locked[r.c.ID]; len(by) > 0 {
					note = "  (needed by " + strings.Join(by, ", ") + ")"
				} else if r.c.Required {
					note = "  (required)"
				}
			}
			fmt.Fprintf(out, "  %2d. [%s] %s%s%s\n", i+1, mark, strings.Repeat("    ", r.indent), r.c.Title, note)
		}
		if p.Error != "" {
			fmt.Fprintf(out, "  ! %s\n", p.Error)
		}
		ans := strings.ToLower(ask(in, out, "Toggle by number, (a)ll, (n)one, (d)efaults; Enter to continue", ""))
		switch ans {
		case "":
			if p.Error != "" {
				continue
			}
			for id := range chosen {
				delete(chosen, id)
			}
			for _, id := range p.Chosen {
				chosen[id] = true
			}
			return nil
		case "a":
			for _, r := range rows {
				if !r.c.Group && r.c.Unavailable == "" {
					chosen[r.c.ID] = true
				}
			}
		case "n":
			for id := range chosen {
				delete(chosen, id)
			}
		case "d":
			for id := range chosen {
				delete(chosen, id)
			}
			for _, id := range d.Defaults {
				chosen[id] = true
			}
		default:
			for _, f := range strings.FieldsFunc(ans, func(r rune) bool { return r == ',' || r == ' ' }) {
				n, err := strconv.Atoi(f)
				if err != nil || n < 1 || n > len(rows) {
					fmt.Fprintf(out, "  ! %q is not a component number\n", f)
					continue
				}
				toggle(sess, a, d, rows[n-1].c, chosen, in2, p, out)
			}
		}
	}
}

func toggle(sess *wizard.Session, a wizard.Answers, d lifecycle.Description, c lifecycle.ComponentInfo, chosen, installed map[string]bool, p wizard.Preview, out io.Writer) {
	if c.Unavailable != "" {
		fmt.Fprintf(out, "  ! %s is not available: %s\n", c.Title, c.Unavailable)
		return
	}
	var leaves []string
	if c.Group {
		for _, o := range d.Components {
			if o.Parent == c.ID && !o.Group && o.Unavailable == "" {
				leaves = append(leaves, o.ID)
			}
		}
	} else {
		leaves = []string{c.ID}
	}
	allOn := len(leaves) > 0
	for _, id := range leaves {
		if !installed[id] {
			allOn = false
		}
	}
	for _, id := range leaves {
		if allOn {
			if len(p.Needed[id]) > 0 {
				fmt.Fprintf(out, "  ! %s is needed by %s\n", id, strings.Join(p.Needed[id], ", "))
				continue
			}
			delete(chosen, id)
		} else {
			chosen[id] = true
		}
	}
}

func keys(m map[string]bool) []string {
	var out []string
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}

func firstNonEmpty(lists ...[]string) []string {
	for _, l := range lists {
		if len(l) > 0 {
			return l
		}
	}
	return nil
}

func askChoice(in *bufio.Reader, out io.Writer, o lifecycle.OptionInfo) string {
	fmt.Fprintf(out, "\n%s:\n", o.Label)
	def := "1"
	for i, c := range o.Choices {
		fmt.Fprintf(out, "  %d. %s\n", i+1, c.Label)
		if c.Value == o.Default {
			def = strconv.Itoa(i + 1)
		}
	}
	n, err := strconv.Atoi(ask(in, out, "Choose", def))
	if err != nil || n < 1 || n > len(o.Choices) {
		return o.Default
	}
	return o.Choices[n-1].Value
}

func ask(in *bufio.Reader, out io.Writer, prompt, def string) string {
	if def != "" {
		fmt.Fprintf(out, "%s [%s]: ", prompt, def)
	} else {
		fmt.Fprintf(out, "%s: ", prompt)
	}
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

// installViaRunner runs the install as a separate (possibly elevated) process
// and prints its progress as plain lines.
func installViaRunner(cfg Config, r wizard.Runner, a wizard.Answers) int {
	proc, err := r.Start(context.Background(), a)
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	ok := false
	for ev := range proc.Events {
		switch ev.Event {
		case "step":
			fmt.Fprintf(cfg.Stdout, "==> %s\n", ev.Text)
		case "log", "info":
			fmt.Fprintln(cfg.Stdout, ev.Text)
		case "done":
			ok = ev.OK != nil && *ev.OK
			if !ok {
				fmt.Fprintf(cfg.Stderr, "lsinst: %s\n", ev.Text)
			}
		}
	}
	if err := proc.Wait(); err != nil && ok {
		fmt.Fprintf(cfg.Stderr, "lsinst: %v\n", err)
		return 1
	}
	if !ok {
		return 1
	}
	return 0
}
