package cobra

import "testing"

// The template helpers are unexported; the oracle cannot reach them, so their
// values are asserted here, from cobra v1.10.2's documented behaviour.
func TestTemplateHelpers(t *testing.T) {
	for _, c := range []struct{ s, add, want string }{
		{"abc", "d", "abc d"},
		{"abc d", "d", "abc d"},
		{"", "x", " x"},
		{"x", "", "x"},
		{"abc", "bc", "abc"},
	} {
		if got := appendIfNotPresent(c.s, c.add); got != c.want {
			t.Errorf("appendIfNotPresent(%q, %q) = %q, want %q", c.s, c.add, got, c.want)
		}
	}
	if got := trimRightSpace("  a b \t\n"); got != "  a b" {
		t.Errorf("trimRightSpace = %q", got)
	}
	if got := rpad("ab", 5); got != "ab   " {
		t.Errorf("rpad = %q", got)
	}
	if got := rpad("abcdef", 3); got != "abcdef" {
		t.Errorf("rpad (wider than padding) = %q", got)
	}
}

func TestLevenshtein(t *testing.T) {
	for _, c := range []struct {
		s, t       string
		ignoreCase bool
		want       int
	}{
		{"", "", false, 0},
		{"a", "", false, 1},
		{"", "abc", false, 3},
		{"kitten", "sitting", false, 3},
		{"serve", "serve", false, 0},
		{"SERVE", "serve", false, 5},
		{"SERVE", "serve", true, 0},
		{"Serve", "sERVE", true, 0},
		{"flaw", "lawn", false, 2},
	} {
		if got := ld(c.s, c.t, c.ignoreCase); got != c.want {
			t.Errorf("ld(%q, %q, %v) = %d, want %d", c.s, c.t, c.ignoreCase, got, c.want)
		}
	}
}
