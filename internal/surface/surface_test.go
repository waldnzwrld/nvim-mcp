package surface

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExcluded(t *testing.T) {
	// A non-existent, non-/tmp config dir: excluded() string-matches the roots it
	// builds from it without touching disk, so this stays hermetic.
	t.Setenv("CLAUDE_CONFIG_DIR", "/nvimmcp-test/claude")

	cases := []struct {
		name string
		path string
		want bool
	}{
		{"os temp dir", filepath.Join(os.TempDir(), "nvimmcp-scratch", "f.go"), true},
		{"claude session subtree", "/nvimmcp-test/claude/sessions/s.json", true},
		{"claude user config kept", "/nvimmcp-test/claude/CLAUDE.md", false},
		{"ordinary project file", "/srv/app/main.go", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := excluded(c.path); got != c.want {
				t.Errorf("excluded(%q) = %v, want %v", c.path, got, c.want)
			}
		})
	}
}
