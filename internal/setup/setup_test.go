package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func allowOf(t *testing.T, doc map[string]any) []any {
	t.Helper()
	perms, ok := doc["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("permissions missing or wrong type: %#v", doc["permissions"])
	}
	allow, ok := perms["allow"].([]any)
	if !ok {
		t.Fatalf("permissions.allow missing or wrong type: %#v", perms["allow"])
	}
	return allow
}

func TestPrependArray(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		elems []any
		check func(t *testing.T, out []byte, doc map[string]any)
	}{
		{
			name:  "empty object creates the nested array",
			in:    "{}\n",
			elems: []any{"a", "b"},
			check: func(t *testing.T, _ []byte, doc map[string]any) {
				if got := allowOf(t, doc); !reflect.DeepEqual(got, []any{"a", "b"}) {
					t.Errorf("allow = %#v, want [a b]", got)
				}
			},
		},
		{
			name:  "prepend keeps existing entries, new ones first",
			in:    `{"permissions":{"allow":["z"]}}`,
			elems: []any{"a"},
			check: func(t *testing.T, _ []byte, doc map[string]any) {
				if got := allowOf(t, doc); !reflect.DeepEqual(got, []any{"a", "z"}) {
					t.Errorf("allow = %#v, want [a z]", got)
				}
			},
		},
		{
			name:  "sibling keys are preserved",
			in:    `{"other":1,"permissions":{"allow":["z"]}}`,
			elems: []any{"a"},
			check: func(t *testing.T, _ []byte, doc map[string]any) {
				if doc["other"] != float64(1) {
					t.Errorf("sibling key lost: %#v", doc["other"])
				}
			},
		},
		{
			name:  "tab indentation is matched",
			in:    "{\n\t\"permissions\": {\n\t\t\"allow\": [\n\t\t\t\"z\"\n\t\t]\n\t}\n}\n",
			elems: []any{"a"},
			check: func(t *testing.T, out []byte, _ map[string]any) {
				if !strings.Contains(string(out), "\n\t\t\t\"a\",") {
					t.Errorf("inserted entry not tab-indented:\n%s", out)
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := prependArray([]byte(c.in), []string{"permissions", "allow"}, c.elems)
			if err != nil {
				t.Fatalf("prependArray: %v", err)
			}
			var doc map[string]any
			if err := json.Unmarshal(out, &doc); err != nil {
				t.Fatalf("result is not valid JSON: %v\n%s", err, out)
			}
			c.check(t, out, doc)
		})
	}
}

func TestPrependKey(t *testing.T) {
	servers := func(t *testing.T, out []byte) map[string]any {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatalf("result is not valid JSON: %v\n%s", err, out)
		}
		m, ok := doc["mcpServers"].(map[string]any)
		if !ok {
			t.Fatalf("mcpServers missing: %#v", doc)
		}
		return m
	}

	out, err := prependKey([]byte("{}\n"), []string{"mcpServers"}, "nvim", map[string]any{"type": "stdio"})
	if err != nil {
		t.Fatalf("prependKey (empty): %v", err)
	}
	if _, ok := servers(t, out)["nvim"]; !ok {
		t.Errorf("nvim entry not created: %s", out)
	}

	out, err = prependKey([]byte(`{"mcpServers":{"other":{}}}`), []string{"mcpServers"}, "nvim", map[string]any{"type": "stdio"})
	if err != nil {
		t.Fatalf("prependKey (existing): %v", err)
	}
	m := servers(t, out)
	if _, ok := m["nvim"]; !ok {
		t.Errorf("nvim entry not added: %s", out)
	}
	if _, ok := m["other"]; !ok {
		t.Errorf("existing server dropped: %s", out)
	}
}

func TestMergeAllow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	added, err := MergeAllow(path, []string{"a", "b"}, false)
	if err != nil {
		t.Fatalf("MergeAllow: %v", err)
	}
	if !reflect.DeepEqual(added, []string{"a", "b"}) {
		t.Errorf("added = %#v, want [a b]", added)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("settings.json corrupted: %v\n%s", err, b)
	}
	if got := allowOf(t, doc); !reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Errorf("allow = %#v, want [a b]", got)
	}

	// Re-running must be a no-op (idempotent), not add duplicates.
	added2, err := MergeAllow(path, []string{"a", "b"}, false)
	if err != nil {
		t.Fatalf("MergeAllow (second): %v", err)
	}
	if len(added2) != 0 {
		t.Errorf("second run added %#v, want nothing", added2)
	}
}

func TestAtomicWritePreservesMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(path, []byte(`{"x":1}`+"\n")); err != nil {
		t.Fatalf("atomicWrite: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode = %o, want 644 (os.CreateTemp defaults to 600)", fi.Mode().Perm())
	}
}

func TestAtomicWriteNewFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := atomicWrite(path, []byte("{}\n")); err != nil {
		t.Fatalf("atomicWrite: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", fi.Mode().Perm())
	}
}

func TestAtomicWriteFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(target, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	want := `{"x":1}` + "\n"
	if err := atomicWrite(link, []byte(want)); err != nil {
		t.Fatalf("atomicWrite: %v", err)
	}

	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("symlink was replaced with a regular file")
	}
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("target content = %q, want %q", b, want)
	}
}
