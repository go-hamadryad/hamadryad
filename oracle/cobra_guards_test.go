package oracle

// Values on BOTH sides of guards that, deleted, would otherwise be met only by
// a nil dereference somewhere else: each case here compares what upstream and
// the port answer, so a changed guard is a wrong answer, not a lucky crash.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

func guardTrees(longUse string) (*upstream.Command, *upstream.Command, *upstream.Command, *ours.Command, *ours.Command, *ours.Command) {
	ur := &upstream.Command{Use: "root", Run: func(*upstream.Command, []string) {}}
	uc := &upstream.Command{Use: "child", Run: func(*upstream.Command, []string) {}}
	ug := &upstream.Command{Use: "grand", Run: func(*upstream.Command, []string) {}}
	or := &ours.Command{Use: "root", Run: func(*ours.Command, []string) {}}
	oc := &ours.Command{Use: "child", Run: func(*ours.Command, []string) {}}
	og := &ours.Command{Use: "grand", Run: func(*ours.Command, []string) {}}
	ur.AddCommand(uc)
	uc.AddCommand(ug)
	or.AddCommand(oc)
	oc.AddCommand(og)
	if longUse != "" {
		ur.AddCommand(&upstream.Command{Use: longUse})
		or.AddCommand(&ours.Command{Use: longUse})
	}
	return ur, uc, ug, or, oc, og
}

// HasParent, Flag() on an inherited flag before any merge, and the three
// paddings, on a root and on its children, with short and long sibling names.
func TestCobraGuardedAccessors(t *testing.T) {
	for _, long := range []string{"", "a-sibling-with-a-use-line-longer-than-any-minimum"} {
		ur, uc, ug, or, oc, og := guardTrees(long)
		ur.PersistentFlags().String("pflag", "", "p")
		or.PersistentFlags().String("pflag", "", "p")
		uc.PersistentFlags().String("cflag", "", "c")
		oc.PersistentFlags().String("cflag", "", "c")
		desc := func(hp func() bool, f func(string) bool, pads [3]int) string {
			return fmt.Sprint(hp(), f("pflag"), f("cflag"), f("nope"), pads)
		}
		for _, c := range []struct {
			name string
			u    string
			o    string
		}{
			{"root", desc(ur.HasParent, func(n string) bool { return ur.Flag(n) != nil }, [3]int{ur.UsagePadding(), ur.CommandPathPadding(), ur.NamePadding()}),
				desc(or.HasParent, func(n string) bool { return or.Flag(n) != nil }, [3]int{or.UsagePadding(), or.CommandPathPadding(), or.NamePadding()})},
			{"child", desc(uc.HasParent, func(n string) bool { return uc.Flag(n) != nil }, [3]int{uc.UsagePadding(), uc.CommandPathPadding(), uc.NamePadding()}),
				desc(oc.HasParent, func(n string) bool { return oc.Flag(n) != nil }, [3]int{oc.UsagePadding(), oc.CommandPathPadding(), oc.NamePadding()})},
			{"grand", desc(ug.HasParent, func(n string) bool { return ug.Flag(n) != nil }, [3]int{ug.UsagePadding(), ug.CommandPathPadding(), ug.NamePadding()}),
				desc(og.HasParent, func(n string) bool { return og.Flag(n) != nil }, [3]int{og.UsagePadding(), og.CommandPathPadding(), og.NamePadding()})},
		} {
			if c.u != c.o {
				t.Errorf("long=%q %s: upstream %s, ours %s", long, c.name, c.u, c.o)
			}
		}
		// Controls: the answers differ across the guards.
		if or.HasParent() || !oc.HasParent() || oc.Flag("pflag") == nil || og.Flag("pflag") == nil || og.Flag("cflag") == nil || oc.Flag("nope") != nil {
			t.Errorf("long=%q: control: HasParent or Flag answered wrongly", long)
		}
		if long != "" && oc.NamePadding() <= 11 {
			t.Errorf("control: the long sibling did not raise the padding: %d", oc.NamePadding())
		}
	}
}

// Registering a completion function: an unknown flag and a second registration
// are errors, and the first function stays.
func TestCobraRegisterFlagCompletionFuncRefusals(t *testing.T) {
	u := &upstream.Command{Use: "root"}
	o := &ours.Command{Use: "root"}
	u.Flags().String("known", "", "")
	o.Flags().String("known", "", "")
	uf := func(label string) upstream.CompletionFunc {
		return func(*upstream.Command, []string, string) ([]string, upstream.ShellCompDirective) {
			return []string{label}, upstream.ShellCompDirectiveNoFileComp
		}
	}
	of := func(label string) ours.CompletionFunc {
		return func(*ours.Command, []string, string) ([]ours.Completion, ours.ShellCompDirective) {
			return []ours.Completion{label}, ours.ShellCompDirectiveNoFileComp
		}
	}
	got := func(e error) string { return fmt.Sprint(e) }
	steps := [][2]string{
		{got(u.RegisterFlagCompletionFunc("nope", uf("x"))), got(o.RegisterFlagCompletionFunc("nope", of("x")))},
		{got(u.RegisterFlagCompletionFunc("known", uf("first"))), got(o.RegisterFlagCompletionFunc("known", of("first")))},
		{got(u.RegisterFlagCompletionFunc("known", uf("second"))), got(o.RegisterFlagCompletionFunc("known", of("second")))},
	}
	for i, s := range steps {
		if s[0] != s[1] {
			t.Errorf("step %d: upstream %q, ours %q", i, s[0], s[1])
		}
	}
	if !strings.Contains(steps[0][1], "does not exist") || steps[1][1] != "<nil>" || !strings.Contains(steps[2][1], "already registered") {
		t.Errorf("control: %q", steps)
	}
	if _, ok := u.GetFlagCompletionFunc("nope"); ok {
		t.Error("upstream kept a function for an unknown flag")
	}
	if _, ok := o.GetFlagCompletionFunc("nope"); ok {
		t.Error("ours kept a function for an unknown flag")
	}
	ufn, _ := u.GetFlagCompletionFunc("known")
	ofn, _ := o.GetFlagCompletionFunc("known")
	ua, _ := ufn(u, nil, "")
	oa, _ := ofn(o, nil, "")
	if fmt.Sprint(ua) != fmt.Sprint(oa) || fmt.Sprint(oa) != "[first]" {
		t.Errorf("the first function did not stay: upstream %v, ours %v", ua, oa)
	}
}

// A flag that already carries annotations keeps them when it is marked into a
// flag group or given a bash completion function.
func TestCobraExistingAnnotationsSurvive(t *testing.T) {
	u := &upstream.Command{Use: "root", Run: func(*upstream.Command, []string) {}}
	o := &ours.Command{Use: "root", Run: func(*ours.Command, []string) {}}
	for _, n := range []string{"a", "b", "c"} {
		u.Flags().String(n, "", "")
		o.Flags().String(n, "", "")
	}
	_ = u.Flags().SetAnnotation("a", "mine", []string{"kept"})
	_ = o.Flags().SetAnnotation("a", "mine", []string{"kept"})
	u.MarkFlagsRequiredTogether("a", "b")
	o.MarkFlagsRequiredTogether("a", "b")
	u.MarkFlagsMutuallyExclusive("a", "c")
	o.MarkFlagsMutuallyExclusive("a", "c")
	_ = u.RegisterFlagCompletionFunc("a", func(*upstream.Command, []string, string) ([]string, upstream.ShellCompDirective) {
		return nil, upstream.ShellCompDirectiveDefault
	})
	_ = o.RegisterFlagCompletionFunc("a", func(*ours.Command, []string, string) ([]ours.Completion, ours.ShellCompDirective) {
		return nil, ours.ShellCompDirectiveDefault
	})
	var ub, ob bytes.Buffer
	if err := u.GenBashCompletion(&ub); err != nil {
		t.Fatal(err)
	}
	if err := o.GenBashCompletion(&ob); err != nil {
		t.Fatal(err)
	}
	if ub.String() != ob.String() {
		t.Error("the generated bash scripts differ")
	}
	ua, oa := fmt.Sprint(u.Flags().Lookup("a").Annotations), fmt.Sprint(o.Flags().Lookup("a").Annotations)
	ub2, ob2 := fmt.Sprint(u.Flags().Lookup("b").Annotations), fmt.Sprint(o.Flags().Lookup("b").Annotations)
	if ua != oa || ub2 != ob2 {
		t.Errorf("annotations: upstream %s %s, ours %s %s", ua, ub2, oa, ob2)
	}
	if !strings.Contains(oa, "mine:[kept]") || !strings.Contains(ob2, "[a b]") {
		t.Errorf("control: %s %s", oa, ob2)
	}
}

// A short flag with a default-when-bare value does not take the next word;
// an unknown short flag is an error.
func TestCobraShortFlagNoOptDefVal(t *testing.T) {
	for _, argv := range [][]string{{"-o", "sub", "x"}, {"-s", "sub", "x"}, {"-z", "sub", "x"}, {"-o=1", "sub"}} {
		var ub, ob bytes.Buffer
		u := &upstream.Command{Use: "root", Run: func(_ *upstream.Command, a []string) { fmt.Fprintf(&ub, "root%v", a) }}
		us := &upstream.Command{Use: "sub", Run: func(_ *upstream.Command, a []string) { fmt.Fprintf(&ub, "sub%v", a) }}
		u.AddCommand(us)
		o := &ours.Command{Use: "root", Run: func(_ *ours.Command, a []string) { fmt.Fprintf(&ob, "root%v", a) }}
		os2 := &ours.Command{Use: "sub", Run: func(_ *ours.Command, a []string) { fmt.Fprintf(&ob, "sub%v", a) }}
		o.AddCommand(os2)
		u.Flags().StringP("opt", "o", "", "")
		u.Flags().Lookup("opt").NoOptDefVal = "dflt"
		u.Flags().StringP("str", "s", "", "")
		o.Flags().StringP("opt", "o", "", "")
		o.Flags().Lookup("opt").NoOptDefVal = "dflt"
		o.Flags().StringP("str", "s", "", "")
		u.SetOut(&ub)
		u.SetErr(&ub)
		o.SetOut(&ob)
		o.SetErr(&ob)
		u.SetArgs(append([]string{}, argv...))
		o.SetArgs(append([]string{}, argv...))
		ue, oe := u.Execute(), o.Execute()
		if ub.String() != ob.String() || fmt.Sprint(ue) != fmt.Sprint(oe) {
			t.Errorf("%v: upstream %q (%v), ours %q (%v)", argv, ub.String(), ue, ob.String(), oe)
		}
	}
}
