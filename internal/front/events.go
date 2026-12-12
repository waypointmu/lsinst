package front

import (
	"encoding/json"
	"io"
	"sync"
)

// Event is one line of the machine-readable stream (--events json). Graphical
// and scripted callers read it to follow an install run in another process.
type Event struct {
	Event     string `json:"event"`
	Text      string `json:"text,omitempty"`
	Level     string `json:"level,omitempty"`
	Component string `json:"component,omitempty"`
	Current   int    `json:"current,omitempty"`
	Total     int    `json:"total,omitempty"`
	OK        *bool  `json:"ok,omitempty"`
}

// Events is a Front that writes every notification as a JSON line.
type Events struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func NewEvents(w io.Writer) *Events {
	return &Events{enc: json.NewEncoder(w)}
}

func (e *Events) Emit(ev Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	_ = e.enc.Encode(ev)
}

func (e *Events) Done(ok bool, text string) {
	e.Emit(Event{Event: "done", OK: &ok, Text: text})
}

func (e *Events) Info(title, text string) {
	e.Emit(Event{Event: "info", Text: title, Level: "info"})
	if text != "" {
		e.Emit(Event{Event: "log", Text: text, Level: "info"})
	}
}

func (e *Events) Confirm(prompt string, def bool) (bool, error) { return def, nil }

func (e *Events) Progress(p ProgressEvent) {
	e.Emit(Event{Event: "step", Text: p.Step, Component: p.Component, Current: p.Current, Total: p.Total})
}

func (e *Events) Message(level Level, text string) {
	e.Emit(Event{Event: "log", Level: string(level), Text: text})
}
