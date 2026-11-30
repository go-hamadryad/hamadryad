package cobra

// Guards whose other side is a nil dereference: each claim is "this input does
// not crash and answers X". A crash is turned into an assertion failure here,
// so the test names what the guard is for instead of leaving it to whichever
// later test happens to dereference nil.

import (
	"fmt"
	"strings"
	"testing"

	flag "github.com/go-hamadryad/hamadryad/pflag"
)

func noCrash(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s crashed: %v", what, r)
		}
	}()
	f()
}

func TestHasParentOfAFreshCommand(t *testing.T) {
	noCrash(t, "HasParent", func() {
		c := &Command{}
		if c.HasParent() {
			t.Error("a command nobody added has a parent")
		}
		p := &Command{}
		p.AddCommand(c)
		if !c.HasParent() {
			t.Error("an added command has no parent")
		}
	})
}

func TestPaddingOfARoot(t *testing.T) {
	noCrash(t, "the paddings of a root", func() {
		c := &Command{Use: "root"}
		if got := [3]int{c.UsagePadding(), c.CommandPathPadding(), c.NamePadding()}; got != [3]int{25, 11, 11} {
			t.Errorf("a root pads %v, want [25 11 11]", got)
		}
	})
}

func TestLazyFlagSetsOfAFreshCommand(t *testing.T) {
	for _, g := range []struct {
		name string
		get  func(*Command) *flag.FlagSet
	}{
		{"Flags", (*Command).Flags},
		{"PersistentFlags", (*Command).PersistentFlags},
		{"LocalFlags", (*Command).LocalFlags},
		{"InheritedFlags", (*Command).InheritedFlags},
	} {
		noCrash(t, g.name+" of a fresh command", func() {
			c := &Command{Use: "x"}
			first := g.get(c)
			if first == nil || g.get(c) != first {
				t.Errorf("%s: not one set made on first use", g.name)
			}
		})
	}
	noCrash(t, "errBuf and parentsPflags of a fresh command", func() {
		c := &Command{Use: "x"}
		b := c.errBuf()
		if b == nil || c.errBuf() != b {
			t.Error("errBuf: not one buffer made on first use")
		}
		c.updateParentsPflags()
		if c.parentsPflags == nil || c.parentsPflags.SortFlags {
			t.Error("updateParentsPflags: no unsorted set made")
		}
	})
}

func TestUnknownShortFlagAndUnknownWord(t *testing.T) {
	noCrash(t, "shortHasNoOptDefVal of an unknown shorthand", func() {
		fs := flag.NewFlagSet("x", flag.ContinueOnError)
		fs.StringP("opt", "o", "", "")
		fs.Lookup("opt").NoOptDefVal = "d"
		fs.StringP("str", "s", "", "")
		if !shortHasNoOptDefVal("o", fs) || shortHasNoOptDefVal("s", fs) || shortHasNoOptDefVal("z", fs) {
			t.Error("shortHasNoOptDefVal: wrong answer for a bare-default, a plain and an unknown shorthand")
		}
	})
	noCrash(t, "Traverse and Find of an unknown word", func() {
		root := &Command{Use: "root", Run: func(*Command, []string) {}}
		root.AddCommand(&Command{Use: "sub", Run: func(*Command, []string) {}})
		got, rest, err := root.Traverse([]string{"nosuch", "x"})
		if err != nil || got != root || len(rest) != 2 {
			t.Errorf("Traverse: %q %v %v", got.Name(), rest, err)
		}
		got, rest, _ = root.Find([]string{"nosuch"})
		if got != root || len(rest) != 1 {
			t.Errorf("Find: %q %v", got.Name(), rest)
		}
	})
}

func TestAnnotationsOfAFlagWithNone(t *testing.T) {
	noCrash(t, "marking a flag that has no annotations", func() {
		c := &Command{Use: "root", Run: func(*Command, []string) {}}
		c.Flags().String("a", "", "")
		c.Flags().String("b", "", "")
		c.MarkFlagsRequiredTogether("a", "b")
		if got := fmt.Sprint(c.Flags().Lookup("a").Annotations[requiredAsGroupAnnotation]); got != "[a b]" {
			t.Errorf("group annotation: %s", got)
		}
	})
	noCrash(t, "a bash script for a registered flag that has no annotations", func() {
		c := &Command{Use: "root", Run: func(*Command, []string) {}}
		c.Flags().String("a", "", "")
		if err := c.RegisterFlagCompletionFunc("a", func(*Command, []string, string) ([]Completion, ShellCompDirective) {
			return nil, ShellCompDirectiveDefault
		}); err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		if err := c.GenBashCompletion(&sb); err != nil {
			t.Fatal(err)
		}
		if got := c.Flags().Lookup("a").Annotations[BashCompCustom]; len(got) != 1 || got[0] != "__root_handle_go_custom_completion" {
			t.Errorf("custom completion annotation: %v", got)
		}
	})
}
