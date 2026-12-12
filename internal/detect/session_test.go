package detect

import (
	"os"
	"testing"
)

func TestSessionKind(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want Session
	}{
		{"console", map[string]string{}, SessionConsole},
		{"x11", map[string]string{"DISPLAY": ":0"}, SessionX11},
		{"wayland", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, SessionWayland},
		{"x11_type", map[string]string{"XDG_SESSION_TYPE": "x11"}, SessionX11},
		{"wayland_type", map[string]string{"XDG_SESSION_TYPE": "wayland"}, SessionWayland},
		{"both", map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, SessionWayland},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SessionKind(tt.env); got != tt.want {
				t.Fatalf("SessionKind = %q, want %q", got, tt.want)
			}
			if got := HasGUI(tt.env); got != (tt.want != SessionConsole) {
				t.Fatalf("HasGUI = %v", got)
			}
		})
	}
}

func TestDisplayReachable(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set", map[string]string{}, false},
		{"stale local display", map[string]string{"DISPLAY": ":987"}, false},
		{"forwarded display", map[string]string{"DISPLAY": "localhost:10.0"}, true},
		{"wayland socket missing", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "XDG_RUNTIME_DIR": "/nonexistent"}, false},
	}
	for _, tc := range cases {
		if got := DisplayReachable(tc.env); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestDevNullIsNotATerminal(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if IsTerminal(f) {
		t.Fatal("/dev/null is what a file manager gives a launched program; it is not a terminal")
	}
}
