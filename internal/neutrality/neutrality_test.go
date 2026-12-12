package neutrality

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The framework must stay generic: no product knows its way into the code.
// Product knowledge belongs in the installer script that ships with a package.
var forbidden = regexp.MustCompile(`(?i)waypoint|wpmu|mudcpk|gmcpkg|cairn`)

var modulePath = regexp.MustCompile(`github\.com/waypointmu/[a-z-]+`)

func TestFrameworkIsProductNeutral(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, dir := range []string{"internal", "cmd", "gui"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			if filepath.Base(path) == "neutrality_test.go" {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(body), "\n") {
				line = modulePath.ReplaceAllString(line, "")
				if forbidden.MatchString(line) {
					t.Errorf("%s:%d names a product: %s", path, i+1, strings.TrimSpace(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
