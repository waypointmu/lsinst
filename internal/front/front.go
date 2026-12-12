package front

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

type Level string

const (
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

type ProgressEvent struct {
	Step      string
	Component string
	Current   int
	Total     int
}

type Front interface {
	Info(title, text string)
	Confirm(prompt string, def bool) (bool, error)
	Progress(event ProgressEvent)
	Message(level Level, text string)
}

type Console struct {
	in          *bufio.Reader
	out         io.Writer
	err         io.Writer
	interactive bool
}

func NewConsole(in io.Reader, out, errOut io.Writer, interactive bool) *Console {
	return &Console{in: bufio.NewReader(in), out: out, err: errOut, interactive: interactive}
}

func (c *Console) Info(title, text string) {
	fmt.Fprintln(c.out, title)
	if text != "" {
		fmt.Fprintln(c.out, text)
	}
}

func (c *Console) Confirm(prompt string, def bool) (bool, error) {
	if !c.interactive {
		return def, nil
	}
	fmt.Fprintf(c.out, "%s [%s]: ", prompt, yesNo(def))
	line, err := c.in.ReadString('\n')
	if err != nil && len(line) == 0 {
		return def, err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	switch strings.ToLower(line) {
	case "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	}
	return def, nil
}

func (c *Console) Progress(event ProgressEvent) {
	if event.Step != "" {
		fmt.Fprintf(c.out, "==> %s\n", event.Step)
	}
}

func (c *Console) Message(level Level, text string) {
	w := c.out
	if level == LevelWarn || level == LevelError {
		w = c.err
	}
	fmt.Fprintln(w, text)
}

type Silent struct {
	err io.Writer
}

func NewSilent(errOut io.Writer) *Silent {
	return &Silent{err: errOut}
}

func (s *Silent) Info(title, text string) {}

func (s *Silent) Confirm(prompt string, def bool) (bool, error) {
	return def, nil
}

func (s *Silent) Progress(event ProgressEvent) {}

func (s *Silent) Message(level Level, text string) {
	if level == LevelError {
		fmt.Fprintln(s.err, text)
	}
}

type Test struct {
	Infos      []string
	Messages   []string
	Prompts    []string
	Progresses []string
	Answers    []bool
}

func NewTest() *Test {
	return &Test{}
}

func (t *Test) Info(title, text string) {
	t.Infos = append(t.Infos, title+" "+text)
}

func (t *Test) Confirm(prompt string, def bool) (bool, error) {
	t.Prompts = append(t.Prompts, prompt)
	if len(t.Answers) == 0 {
		return def, nil
	}
	answer := t.Answers[0]
	t.Answers = t.Answers[1:]
	return answer, nil
}

func (t *Test) Progress(event ProgressEvent) {
	if event.Step != "" {
		t.Progresses = append(t.Progresses, event.Step)
	}
}

func (t *Test) Message(level Level, text string) {
	t.Messages = append(t.Messages, string(level)+": "+text)
}

func yesNo(v bool) string {
	if v {
		return "Y/n"
	}
	return "y/N"
}
