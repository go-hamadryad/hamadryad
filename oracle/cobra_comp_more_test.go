package oracle

// Completion paths the first scenarios leave unreached: ArgAliases, nested
// default directives, interspersed(false), the help and version switches, a
// unique flag prefix, inherited shorthands, the error stream of CompDebug and
// GetFlagCompletionFunc.

import (
	"io"
	"os"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

func init() {
	cscenarios = append(cscenarios,
		scn{"comp-argaliases", func() *cspec {
			t := compTree()()
			t.subs[1].comp = []string{"argaliases"}
			return t
		}, [][]string{argv("__complete", "vl", ""), argv("__complete", "vl", "z"), argv("__complete", "vl", "ze"), argv("__complete", "vl", "al"),
			argv("__complete", "vl", "a"), argv("__complete", "vl", "q"), argv("__complete", "vl", "zeta"), argv("__complete", "vl", "alpha2")}},
		scn{"comp-defdirective-nested", func() *cspec {
			t := compTree("defdirective")()
			t.subs[5].comp = []string{"defdirective2"}
			return t
		}, [][]string{argv("__complete", "nest", "deeper", ""), argv("__complete", "nest", ""), argv("__complete", "mx", ""),
			argv("__complete", "nest", "deeper", "-"), argv("__complete", "nest", "deeper", "x"), argv("__complete", "mx", "x", "")}},
		scn{"comp-nointerspersed", func() *cspec {
			t := compTree()()
			t.subs[0].comp = []string{"vafunc", "nointerspersed"}
			return t
		}, [][]string{argv("__complete", "va", "x", "--sflag", ""), argv("__complete", "va", "x", "--"), argv("__complete", "va", "x", "-s", ""),
			argv("__complete", "va", "--", "--sflag", ""), argv("__complete", "va", "--sflag", "q", "x", "--sflag", ""), argv("__complete", "va", "x", ""),
			argv("__complete", "va", "x", "-"), argv("__complete", "va", "--sflag", "q", ""), argv("__complete", "va", "--sflag="), argv("__complete", "va", "x", "--sflag=")}},
		scn{"comp-terminator", compTree(), [][]string{argv("__complete", "va", "--", "--sflag", ""), argv("__complete", "va", "--", "-s", ""),
			argv("__complete", "va", "--", "--sflag="), argv("__complete", "va", "--", "-"), argv("__complete", "va", "--", "x", "--sflag", "")}},
		scn{"comp-version", func() *cspec { t := compTree()(); t.version = "1.2.3"; return t }, [][]string{
			argv("__complete", "--version", ""), argv("__complete", "--help", ""), argv("__complete", "va", "--help", ""), argv("__complete", "va", "--version", ""),
			argv("__complete", "-h", ""), argv("__complete", "--version", "--help", ""), argv("__complete", "--ver"), argv("__complete", "--he"),
			argv("__complete", "--version=false", ""), argv("__complete", "--help=false", ""), argv("__complete", "--help=true", "")}},
		scn{"comp-userhelp", func() *cspec {
			t := compTree()()
			t.flags = append(t.flags, boo("help", ""), boo("version", ""))
			return t
		}, [][]string{argv("__complete", "--help", ""), argv("__complete", "--version", ""), argv("__complete", "--help", "va", ""),
			argv("__complete", "--version", "va", ""), argv("__complete", "--he"), argv("__complete", "--ver")}},
		scn{"comp-uniqueprefix", compTree(), [][]string{argv("__complete", "--cf"), argv("__complete", "--di"), argv("__complete", "--cu"), argv("__complete", "--po"),
			argv("__complete", "--mu"), argv("__complete", "--sdir2"), argv("__complete", "--ve"), argv("__complete", "--op"), argv("__complete", "--le"),
			argv("__complete", "va", "--sf"), argv("__complete", "va", "--bf"), argv("__complete", "-c"), argv("__complete", "-o"), argv("__complete", "-p")}},
		scn{"comp-subdirs", compTree(), [][]string{argv("__complete", "--sdir", ""), argv("__complete", "--sdir2", ""), argv("__complete", "--sdir", "s"),
			argv("__complete", "--sdir2", "s"), argv("__complete", "--dir", ""), argv("__complete", "--cfg", "")}},
		scn{"comp-usercompletion", func() *cspec {
			return &cspec{use: "app", short: "own completion command", hooks: "R", subs: cmds(&cspec{use: "completion", short: "mine", hooks: "R"}, &cspec{use: "x", short: "x", hooks: "R"})}
		}, [][]string{argv("completion"), argv("completion", "bash"), argv("--help"), argv("__complete", ""), argv("__complete", "completion", ""), argv("help", "completion")}},
		scn{"comp-aliascompletion", func() *cspec {
			return &cspec{use: "app", short: "alias completion", hooks: "R", subs: cmds(&cspec{use: "comp", short: "mine", hooks: "R", aliases: []string{"completion"}}, &cspec{use: "x", short: "x", hooks: "R"})}
		}, [][]string{argv("completion"), argv("completion", "bash"), argv("--help"), argv("__complete", ""), argv("comp")}},
		scn{"comp-eqsuffix", compTree(), [][]string{argv("__complete", "--color", "eqone"), argv("__complete", "--color", "eqtwo"), argv("__complete", "--color", "eqmix"),
			argv("__complete", "--level", "eqone"), argv("__complete", "va", "--sflag", "eqone")}},
		// A flag whose name ends in "=" is accepted by both pflags; its lone
		// name completion ends in "=", which asks the shell for no space.
		scn{"comp-eqname", func() *cspec {
			return &cspec{use: "app", short: "eq name", hooks: "R", flags: []cflag{{kind: "string", name: "eq="}}}
		}, [][]string{argv("__complete", "--eq"), argv("__complete", "--"), argv("__complete", "--eq=")}},
		scn{"comp-hiddenrequired", func() *cspec {
			t := compTree()()
			t.flags = append(t.flags, cflag{kind: "string", name: "hreq", hidden: true, required: true}, cflag{kind: "string", name: "dreq", deprecated: "old", required: true},
				cflag{kind: "bool", name: "breq", required: true})
			return t
		}, [][]string{argv("completion", "bash"), argv("__complete", "--"), argv("__complete", "va", "")}},
		scn{"comp-inherited", compTree(), [][]string{argv("__complete", "mx", "-a", ""), argv("__complete", "mx", "-c", ""), argv("__complete", "mx", "-b", ""),
			argv("__complete", "-a", ""), argv("__complete", "-b", ""), argv("__complete", "raw", "-l", ""), argv("__complete", "raw", "-v", ""),
			argv("__complete", "raw", "-c", ""), argv("__complete", "raw", "-x", ""), argv("__complete", "raw", "-l="), argv("__complete", "va", "-a", ""), argv("__complete", "va", "-l", ""), argv("__complete", "va", "-l="), argv("__complete", "nest", "deep", "-l", "x"),
			argv("__complete", "va", "-v", ""), argv("__complete", "va", "-x", ""), argv("__complete", "va", "-p", ""), argv("__complete", "nest", "deep", "-d", ""),
			argv("__complete", "nest", "deep", "-c", ""), argv("__complete", "-l", ""), argv("__complete", "va", "-s", "")}},
	)
}

// captureStderr returns what f writes to os.Stderr.
func captureStderr(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	func() {
		defer func() { os.Stderr = saved }()
		f()
	}()
	_ = w.Close()
	return <-done
}

func TestCobraGetFlagCompletionFunc(t *testing.T) {
	uf := func(*upstream.Command, []string, string) ([]string, upstream.ShellCompDirective) {
		return []string{"x"}, upstream.ShellCompDirectiveNoFileComp
	}
	of := func(*ours.Command, []string, string) ([]string, ours.ShellCompDirective) {
		return []string{"x"}, ours.ShellCompDirectiveNoFileComp
	}
	u, o := upstream.Command{Use: "u"}, ours.Command{Use: "o"}
	u.Flags().String("known", "", "")
	o.Flags().String("known", "", "")
	u.PersistentFlags().String("pers", "", "")
	o.PersistentFlags().String("pers", "", "")
	u.Flags().String("bare", "", "")
	o.Flags().String("bare", "", "")
	_ = u.RegisterFlagCompletionFunc("known", uf)
	_ = o.RegisterFlagCompletionFunc("known", of)
	_ = u.RegisterFlagCompletionFunc("pers", uf)
	_ = o.RegisterFlagCompletionFunc("pers", of)
	for _, name := range []string{"known", "pers", "bare", "nosuch", ""} {
		ufn, uok := u.GetFlagCompletionFunc(name)
		ofn, ook := o.GetFlagCompletionFunc(name)
		if uok != ook || (ufn == nil) != (ofn == nil) {
			t.Errorf("%q: upstream (%v, %v), ours (%v, %v)", name, ufn != nil, uok, ofn != nil, ook)
		}
		if name == "known" && !(uok && ufn != nil) {
			t.Errorf("the registered flag %q was not found upstream", name)
		}
		if ufn != nil {
			uc, ud := ufn(&u, nil, "")
			oc, od := ofn(&o, nil, "")
			if len(uc) != len(oc) || int(ud) != int(od) {
				t.Errorf("%q: the functions answer differently", name)
			}
		}
	}
}
