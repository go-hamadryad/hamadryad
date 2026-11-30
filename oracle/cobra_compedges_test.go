package oracle

// Two completion paths the scenario trees cannot reach: a name completion
// whose USAGE ends in "=" (completions.go: the lone completion asks the shell
// for no trailing space), and an inherited shorthand that the child's own flag
// set lost to its normalization function.

import (
	"bytes"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	opflag "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/cobra"
	upflag "github.com/spf13/pflag"
)

func TestCobraCompletionEdges(t *testing.T) {
	lower := func(_ *upflag.FlagSet, n string) upflag.NormalizedName {
		return upflag.NormalizedName(strings.ToLower(n))
	}
	olower := func(_ *opflag.FlagSet, n string) opflag.NormalizedName {
		return opflag.NormalizedName(strings.ToLower(n))
	}
	build := func() (*upstream.Command, *ours.Command) {
		u := &upstream.Command{Use: "app", Run: func(*upstream.Command, []string) {}}
		o := &ours.Command{Use: "app", Run: func(*ours.Command, []string) {}}
		u.Flags().String("only", "", "key=")
		o.Flags().String("only", "", "key=")
		u.PersistentFlags().StringP("Alpha", "a", "", "")
		o.PersistentFlags().StringP("Alpha", "a", "", "")
		uc := &upstream.Command{Use: "child", Run: func(*upstream.Command, []string) {}}
		oc := &ours.Command{Use: "child", Run: func(*ours.Command, []string) {}}
		u.AddCommand(uc)
		o.AddCommand(oc)
		uc.Flags().SetNormalizeFunc(lower)
		oc.Flags().SetNormalizeFunc(olower)
		uc.Flags().String("alpha", "", "")
		oc.Flags().String("alpha", "", "")
		if err := uc.RegisterFlagCompletionFunc("alpha", func(*upstream.Command, []string, string) ([]string, upstream.ShellCompDirective) {
			return []string{"VAL"}, upstream.ShellCompDirectiveNoFileComp
		}); err != nil {
			t.Fatal(err)
		}
		if err := oc.RegisterFlagCompletionFunc("alpha", func(*ours.Command, []string, string) ([]ours.Completion, ours.ShellCompDirective) {
			return []ours.Completion{"VAL"}, ours.ShellCompDirectiveNoFileComp
		}); err != nil {
			t.Fatal(err)
		}
		return u, o
	}
	for _, argv := range [][]string{
		{"__complete", "--on"}, {"__completeNoDesc", "--on"},
		{"__complete", "child", "-a", ""}, {"__complete", "child", "-a="}, {"__complete", "child", "--alpha", ""},
	} {
		u, o := build()
		var ub, ob bytes.Buffer
		u.SetOut(&ub)
		u.SetErr(&ub)
		o.SetOut(&ob)
		o.SetErr(&ob)
		u.SetArgs(append([]string{}, argv...))
		o.SetArgs(append([]string{}, argv...))
		var ue, oe error
		us := captureStderr(t, func() { ue = u.Execute() })
		os2 := captureStderr(t, func() { oe = o.Execute() })
		if ub.String() != ob.String() || us != os2 || (ue == nil) != (oe == nil) {
			t.Errorf("%q: upstream %q %q (%v), ours %q %q (%v)", argv, ub.String(), us, ue, ob.String(), os2, oe)
		}
		if strings.Contains(strings.Join(argv, " "), "child") && !strings.Contains(ob.String(), "VAL") {
			t.Errorf("%q: control: no VAL completion in %q", argv, ob.String())
		}
		if argv[len(argv)-1] == "--on" && !strings.Contains(ob.String(), ":2") {
			t.Errorf("%q: control: no NoSpace directive in %q", argv, ob.String())
		}
	}
}
