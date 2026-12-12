package cli

import "testing"

func TestChooseMode(t *testing.T) {
	tty := Config{Interactive: true, Env: map[string]string{"TERM": "dumb"}}
	pipe := Config{Interactive: false, Env: map[string]string{"TERM": "xterm"}}
	cases := []struct {
		name     string
		c        common
		cfg      Config
		planning bool
		want     mode
	}{
		{"events win", common{events: "json", yes: false}, tty, false, modeEvents},
		{"planning prints", common{}, tty, true, modeConsole},
		{"silent", common{front: "silent"}, tty, false, modeSilent},
		{"yes is unattended on a terminal", common{yes: true}, tty, false, modeConsole},
		{"a pipe gets defaults", common{}, pipe, false, modeConsole},
		{"plain asked for", common{front: "plain"}, tty, false, modePlain},
		{"tui asked for", common{front: "tui"}, tty, false, modeTUI},
		{"dumb terminal falls back to plain", common{}, tty, false, modePlain},
	}
	for _, tc := range cases {
		if got := chooseMode(tc.c, tc.cfg, tc.planning); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}
