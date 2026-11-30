package cobra

import (
	"strings"
	"testing"

	flag "github.com/go-hamadryad/hamadryad/pflag"
)

// Each flag set is made on first use, once.
func TestFlagSetsAreMadeOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		get  func(*Command) interface{}
	}{
		{"Flags", func(c *Command) interface{} { return c.Flags() }},
		{"PersistentFlags", func(c *Command) interface{} { return c.PersistentFlags() }},
		{"LocalFlags", func(c *Command) interface{} { return c.LocalFlags() }},
		{"InheritedFlags", func(c *Command) interface{} { return c.InheritedFlags() }},
	} {
		cmd := &Command{Use: "x"}
		first := c.get(cmd)
		if first == nil || c.get(cmd) != first {
			t.Errorf("%s: not made once (%v)", c.name, first)
		}
	}
}

// Every flag set writes to the command's flag error buffer, which ParseFlags
// prints back after a successful parse.
func TestFlagSetsShareTheErrorBuffer(t *testing.T) {
	for _, name := range []string{"Flags", "PersistentFlags", "LocalFlags", "InheritedFlags"} {
		cmd := &Command{Use: "x"}
		var out strings.Builder
		cmd.SetOut(&out)
		var fs *flag.FlagSet
		switch name {
		case "Flags":
			fs = cmd.Flags()
		case "PersistentFlags":
			fs = cmd.PersistentFlags()
		case "LocalFlags":
			fs = cmd.LocalFlags()
		case "InheritedFlags":
			fs = cmd.InheritedFlags()
		}
		fs.String("early", "", "")
		_ = fs.MarkDeprecated("early", "gone")
		_ = fs.Parse([]string{"--early", "v"})
		cmd.Flags().String("old", "", "")
		_ = cmd.Flags().MarkDeprecated("old", "gone")
		if err := cmd.ParseFlags([]string{"--old", "v"}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "--early has been deprecated") || !strings.Contains(out.String(), "--old has been deprecated") {
			t.Errorf("%s: error buffer not shared, printed %q", name, out.String())
		}
	}
}

// With no arguments the helpers return at once, before they make the flag sets.
func TestArgHelpersTouchNothingWithoutArgs(t *testing.T) {
	c := &Command{Use: "x"}
	if got := stripFlags(nil, c); len(got) != 0 || c.flags != nil || c.parentsPflags != nil {
		t.Errorf("stripFlags(nil) built flag sets: %v %v", c.flags, c.parentsPflags)
	}
	if got := c.argsMinusFirstX(nil, "a"); len(got) != 0 || c.flags != nil || c.parentsPflags != nil {
		t.Errorf("argsMinusFirstX(nil) built flag sets: %v %v", c.flags, c.parentsPflags)
	}
	stripFlags([]string{"a"}, c)
	if c.flags == nil || c.parentsPflags == nil {
		t.Error("stripFlags(a) built nothing")
	}
}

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
