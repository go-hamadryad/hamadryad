package cobra

// The answers on both sides of guards that, changed, a later nil dereference
// would otherwise be the only witness of. The values are upstream's, which the
// oracle module checks against the real thing (cobra_guards_test.go there).
// This file sorts first so its assertions are reported before any crash.

import (
	"strings"
	"testing"
)

func TestGuardedAccessorAnswers(t *testing.T) {
	root := &Command{Use: "root"}
	child := &Command{Use: "child"}
	grand := &Command{Use: "grand"}
	root.AddCommand(child)
	child.AddCommand(grand)
	long := strings.Repeat("l", 40)
	root.AddCommand(&Command{Use: long})
	root.PersistentFlags().String("pflag", "", "p")
	child.PersistentFlags().String("cflag", "", "c")

	if root.HasParent() || !child.HasParent() || !grand.HasParent() {
		t.Errorf("HasParent: root %v, child %v, grand %v", root.HasParent(), child.HasParent(), grand.HasParent())
	}
	// A flag of an ancestor is found before anything merged it.
	if child.Flag("pflag") == nil || grand.Flag("pflag") == nil || grand.Flag("cflag") == nil || child.Flag("nope") != nil {
		t.Error("Flag did not climb to the parents' persistent flags, or found an unknown one")
	}
	if got := [3]int{root.UsagePadding(), root.CommandPathPadding(), root.NamePadding()}; got != [3]int{25, 11, 11} {
		t.Errorf("a root pads %v, want the minimums", got)
	}
	if got := [3]int{child.UsagePadding(), child.CommandPathPadding(), child.NamePadding()}; got != [3]int{40, 45, 40} {
		t.Errorf("a child of a parent with a 40-wide command pads %v, want [40 45 40] (usage, \"root \"+use, name)", got)
	}
	short := &Command{Use: "p"}
	short.AddCommand(&Command{Use: "c"})
	if got := short.Commands()[0].NamePadding(); got != 11 {
		t.Errorf("a short sibling set pads %d, want the minimum 11", got)
	}
	if got := short.Commands()[0].UsagePadding(); got != 25 {
		t.Errorf("a short sibling set pads usage %d, want 25", got)
	}
	if got := short.Commands()[0].CommandPathPadding(); got != 11 {
		t.Errorf("a short sibling set pads path %d, want 11", got)
	}
}

func TestRegisterFlagCompletionFuncRefusalsAndKeep(t *testing.T) {
	c := &Command{Use: "root"}
	c.Flags().String("known", "", "")
	fn := func(label string) CompletionFunc {
		return func(*Command, []string, string) ([]Completion, ShellCompDirective) {
			return []Completion{label}, ShellCompDirectiveNoFileComp
		}
	}
	if err := c.RegisterFlagCompletionFunc("nope", fn("x")); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("unknown flag: %v", err)
	}
	if _, ok := c.GetFlagCompletionFunc("nope"); ok {
		t.Error("a function is kept for an unknown flag")
	}
	if err := c.RegisterFlagCompletionFunc("known", fn("first")); err != nil {
		t.Fatal(err)
	}
	if err := c.RegisterFlagCompletionFunc("known", fn("second")); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Errorf("second registration: %v", err)
	}
	got, ok := c.GetFlagCompletionFunc("known")
	if !ok {
		t.Fatal("no function for a registered flag")
	}
	if l, _ := got(c, nil, ""); len(l) != 1 || l[0] != "first" {
		t.Errorf("the first function did not stay: %v", l)
	}
}

func TestExistingAnnotationsSurviveGroupsAndBash(t *testing.T) {
	c := &Command{Use: "root", Run: func(*Command, []string) {}}
	for _, n := range []string{"a", "b", "c"} {
		c.Flags().String(n, "", "")
	}
	if err := c.Flags().SetAnnotation("a", "mine", []string{"kept"}); err != nil {
		t.Fatal(err)
	}
	c.MarkFlagsRequiredTogether("a", "b")
	c.MarkFlagsMutuallyExclusive("a", "c")
	if err := c.RegisterFlagCompletionFunc("a", func(*Command, []string, string) ([]Completion, ShellCompDirective) {
		return nil, ShellCompDirectiveDefault
	}); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	if err := c.GenBashCompletion(&sb); err != nil {
		t.Fatal(err)
	}
	a := c.Flags().Lookup("a").Annotations
	if a["mine"][0] != "kept" || a[requiredAsGroupAnnotation][0] != "a b" || a[mutuallyExclusiveAnnotation][0] != "a c" || len(a[BashCompCustom]) != 1 {
		t.Errorf("flag a lost or missed an annotation: %v", a)
	}
	b := c.Flags().Lookup("b").Annotations
	if len(b) != 1 || b[requiredAsGroupAnnotation][0] != "a b" {
		t.Errorf("flag b (no annotations before): %v", b)
	}
}
