package wizard

import (
	"strings"
	"testing"
)

func TestAnswersArgsRoundTripFlags(t *testing.T) {
	no := false
	a := Answers{
		Scope: "global", Prefix: "/opt/x", Components: []string{"a", "b"}, Exclude: []string{"c"},
		Options: map[string]string{"z": "1", "a": "yes"}, AddPath: &no, Source: "bundled",
	}
	got := strings.Join(a.Args(), " ")
	want := "--yes --scope global --prefix /opt/x --component a,b --exclude c --opt a=yes --opt z=1 --no-add-path --source bundled"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := strings.Join(Answers{}.Args(), " "); got != "--yes" {
		t.Fatalf("empty answers = %q", got)
	}
}
