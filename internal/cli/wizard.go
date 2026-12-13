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
	"github.com/waypointmu/lsinst/internal/uistate"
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

	if d.Installed != nil && a.Action == "" {
		act, err := plainMaintenance(in, out, d)
		if err != nil {
			return a, err
		}
		if a, err = sess.Choose(a, act); err != nil {
			return a, err
		}
		if act == uistate.ActionUninstall {
			if !yesNo(in, out, "\nUninstall "+d.Name+"? Your own settings and files are kept.", "n") {
				return a, errCancelled
			}
			return a, nil
		}
		if d, err = sess.Describe(a); err != nil {
			return a, err
		}
	}
	changing := a.Action == uistate.ActionChange
	// an update or a repair keeps what was chosen: no questions, only the review
	keeping := a.Action == uistate.ActionUpdate || a.Action == uistate.ActionReinstall

	has := func(page string) bool {
		for _, p := range d.Pages {
			if p == page {
				return true
			}
		}
		return false
	}

	if has("location") && !keeping {
		if a.Scope == "" || changing {
			def := "1"
			if a.Scope == "global" {
				def = "2"
			}
			ans := ask(in, out, "\nInstall for (1) just me, or (2) everyone on this computer", def)
			a.Scope = "user"
			if strings.HasPrefix(ans, "2") || strings.HasPrefix(strings.ToLower(ans), "e") {
				a.Scope = "global"
			}
		}
		if d, err = sess.Describe(a); err != nil {
			return a, err
		}
		if a.Prefix == "" || changing {
			a.Prefix = ask(in, out, "Install location", firstNonEmptyStr(a.Prefix, d.Prefix))
		}
		if a.AddPath == nil || changing {
			def := "y"
			if a.AddPath != nil && !*a.AddPath {
				def = "n"
			}
			yes := yesNo(in, out, "Add the program directory to PATH?", def)
			a.AddPath = &yes
		}
	}

	if has("components") && !keeping {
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

	if has("options") && !keeping {
		for _, o := range d.Options {
			if o.Hidden {
				continue
			}
			cur, set := a.Options[o.ID]
			if set && !changing {
				continue
			}
			if set {
				o.Default = cur // changing: what was chosen is the default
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
	verb := uistate.ActionVerb(a.Action)
	fmt.Fprintf(out, "\nReady to %s:\n", strings.ToLower(verb))
	for _, l := range wizard.Summary(d, a, p.Order) {
		fmt.Fprintf(out, "  %s\n", l)
	}
	if !yesNo(in, out, "\n"+verb+" now?", "y") {
		return a, errCancelled
	}
	return a, nil
}

// plainMaintenance says what is installed and asks what to do about it: the actions of uistate, one number each.
func plainMaintenance(in *bufio.Reader, out io.Writer, d lifecycle.Description) (string, error) {
	inst := d.Installed
	fmt.Fprintf(out, "\n%s\n", inst.Headline(d.Name))
	choices := inst.Choices(d.Version)
	if len(choices) == 0 {
		return "", fmt.Errorf("%s cannot be changed here: %s", d.Name, inst.Locked)
	}
	fmt.Fprintln(out, "\nWhat would you like to do?")
	for i, c := range choices {
		fmt.Fprintf(out, "  %d. %s\n     %s\n", i+1, c.Label, c.Note)
	}
	fmt.Fprintf(out, "  %d. Quit\n", len(choices)+1)
	n, err := strconv.Atoi(ask(in, out, "Choose", "1"))
	if err != nil || n < 1 || n > len(choices) {
		return "", errCancelled
	}
	return choices[n-1].Action, nil
}

func chooseComponents(in *bufio.Reader, out io.Writer, sess *wizard.Session, d lifecycle.Description, a wizard.Answers, chosen map[string]bool) error {
	tree := uistate.NewTree(d, keys(chosen), func(want []string) (uistate.Preview, error) {
		return sess.Preview(a, want)
	})
	for {
		fmt.Fprintln(out, "\nComponents:")
		for i, r := range tree.Rows {
			mark := [3]string{" ", "-", "x"}[tree.State(r.Info)]
			note := ""
			if n := tree.Note(r.Info); n != "" {
				note = "  (" + n + ")"
			}
			fmt.Fprintf(out, "  %2d. [%s] %s%s%s\n", i+1, mark, strings.Repeat("    ", r.Indent), r.Info.Title, note)
		}
		if tree.Status != "" {
			fmt.Fprintf(out, "  ! %s\n", tree.Status)
		} else if tree.Current.Error != "" {
			fmt.Fprintf(out, "  ! %s\n", tree.Current.Error)
		}
		ans := strings.ToLower(ask(in, out, "Toggle by number, (a)ll, (n)one, (d)efaults; Enter to continue", ""))
		switch ans {
		case "":
			if ok, _ := tree.Ready(); !ok {
				continue
			}
			for id := range chosen {
				delete(chosen, id)
			}
			for _, id := range tree.Current.Chosen {
				chosen[id] = true
			}
			return nil
		case "a":
			tree.SetAll(true)
		case "n":
			tree.SetAll(false)
		case "d":
			tree.SetDefaults()
		default:
			for _, f := range strings.FieldsFunc(ans, func(r rune) bool { return r == ',' || r == ' ' }) {
				n, err := strconv.Atoi(f)
				if err != nil || n < 1 || n > len(tree.Rows) {
					fmt.Fprintf(out, "  ! %q is not a component number\n", f)
					continue
				}
				tree.Toggle(n - 1)
			}
		}
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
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

func keys(m map[string]bool) []string {
	var out []string
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}
