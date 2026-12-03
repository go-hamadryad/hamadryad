package oracle

// End to end: a program defines flags on std flag.CommandLine and on
// pflag.CommandLine, builds a cobra tree and executes it. Upstream cobra
// v1.10.2 merges pflag.CommandLine into the root's persistent flags
// (command.go:1918) and nothing else: std flag.CommandLine reaches cobra only
// through pflag.CommandLine.AddGoFlagSet. Both are compared here.

import (
	"bytes"
	goflag "flag"
	"fmt"
	"strings"
	"testing"

	ocobra "github.com/go-hamadryad/hamadryad/cobra"
	opf "github.com/go-hamadryad/hamadryad/pflag"
	opfgo "github.com/go-hamadryad/hamadryad/pflag/goflag"
	ucobra "github.com/spf13/cobra"
	upf "github.com/spf13/pflag"
)

type cobraRun struct{ stdout, stderr, err, values string }

func (r cobraRun) String() string {
	return fmt.Sprintf("stdout=%q\nstderr=%q\nerr=%q\nvalues=%s", r.stdout, r.stderr, r.err, r.values)
}

// withStd swaps std flag.CommandLine for a fresh set holding one flag of each
// kind, and restores it.
func withStd(t *testing.T) (set *goflag.FlagSet, dump func() string) {
	t.Helper()
	old := goflag.CommandLine
	t.Cleanup(func() { goflag.CommandLine = old })
	set = goflag.NewFlagSet("std", goflag.ContinueOnError)
	goflag.CommandLine = set
	s := set.String("stdstr", "sd", "a std string")
	b := set.Bool("stdbool", false, "a std bool")
	n := set.Int("n", 1, "single letter std int")
	return set, func() string { return fmt.Sprintf("stdstr=%q stdbool=%v n=%d", *s, *b, *n) }
}

// kind: 0 = std flags not added to pflag.CommandLine, 1 = added.
func runUpstreamCobra(t *testing.T, kind int, args []string) cobraRun {
	defer func(cl *upf.FlagSet, u func()) { upf.CommandLine, upf.Usage = cl, u }(upf.CommandLine, upf.Usage)
	upf.CommandLine = upf.NewFlagSet("cl", upf.ContinueOnError)
	_, dumpStd := withStd(t)
	clName := upf.String("cl-name", "cn", "a CommandLine string")
	clFlag := upf.BoolP("cl-flag", "C", false, "a CommandLine bool")
	if kind == 1 {
		upf.CommandLine.AddGoFlagSet(goflag.CommandLine)
	}
	var local, sub string
	root := &ucobra.Command{Use: "app", Short: "root", RunE: func(c *ucobra.Command, a []string) error {
		fmt.Fprintf(c.OutOrStdout(), "root args=%q\n", a)
		return nil
	}}
	root.PersistentFlags().StringVar(&local, "persist", "p", "persistent")
	child := &ucobra.Command{Use: "sub", Short: "child", RunE: func(c *ucobra.Command, a []string) error {
		fmt.Fprintf(c.OutOrStdout(), "sub args=%q\n", a)
		return nil
	}}
	child.Flags().StringVar(&sub, "mine", "m", "local to sub")
	root.AddCommand(child)
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetArgs(args)
	err := root.Execute()
	r := cobraRun{stdout: out.String(), stderr: errb.String()}
	if err != nil {
		r.err = err.Error()
	}
	r.values = fmt.Sprintf("%s cl-name=%q cl-flag=%v persist=%q mine=%q", dumpStd(), *clName, *clFlag, local, sub)
	return r
}

func runOurCobra(t *testing.T, kind int, args []string) cobraRun {
	defer func(cl *opf.FlagSet, u func()) { opf.CommandLine, opf.Usage = cl, u }(opf.CommandLine, opf.Usage)
	opf.CommandLine = opf.NewFlagSet("cl", opf.ContinueOnError)
	_, dumpStd := withStd(t)
	clName := opf.String("cl-name", "cn", "a CommandLine string")
	clFlag := opf.BoolP("cl-flag", "C", false, "a CommandLine bool")
	if kind == 1 {
		opfgo.AddGoFlagSet(opf.CommandLine, goflag.CommandLine)
	}
	var local, sub string
	root := &ocobra.Command{Use: "app", Short: "root", RunE: func(c *ocobra.Command, a []string) error {
		fmt.Fprintf(c.OutOrStdout(), "root args=%q\n", a)
		return nil
	}}
	root.PersistentFlags().StringVar(&local, "persist", "p", "persistent")
	child := &ocobra.Command{Use: "sub", Short: "child", RunE: func(c *ocobra.Command, a []string) error {
		fmt.Fprintf(c.OutOrStdout(), "sub args=%q\n", a)
		return nil
	}}
	child.Flags().StringVar(&sub, "mine", "m", "local to sub")
	root.AddCommand(child)
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetArgs(args)
	err := root.Execute()
	r := cobraRun{stdout: out.String(), stderr: errb.String()}
	if err != nil {
		r.err = err.Error()
	}
	r.values = fmt.Sprintf("%s cl-name=%q cl-flag=%v persist=%q mine=%q", dumpStd(), *clName, *clFlag, local, sub)
	return r
}

var cobraCLArgs = [][]string{
	nil,
	{"--cl-name=x"},
	{"--cl-name", "x", "-C", "pos"},
	{"sub", "--cl-name=y", "-C", "--mine=z", "--persist=q", "p1"},
	{"sub", "--stdstr=a"},
	{"--stdstr=a", "--stdbool", "-n", "5", "sub"},
	{"sub", "--stdbool=false", "--n=9"},
	{"--help"},
	{"sub", "--help"},
	{"help", "sub"},
	{"--nope"},
	{"sub", "-z"},
	{"--cl-name"},
	{"--cl-flag=notbool"},
	{"completion", "bash"},
	{"__complete", "--cl", ""},
	{"__complete", "sub", "--"},
}

func TestCobraCommandLineEndToEnd(t *testing.T) {
	var sawCL, sawStd, sawHelp bool
	for kind := 0; kind < 2; kind++ {
		for _, args := range cobraCLArgs {
			u := runUpstreamCobra(t, kind, args)
			o := runOurCobra(t, kind, args)
			if u != o {
				t.Errorf("kind %d args %q:\n--- upstream\n%s\n--- ours\n%s", kind, args, u, o)
			}
			sawCL = sawCL || strings.Contains(u.values, `cl-name="y"`) && strings.Contains(u.values, "cl-flag=true")
			sawStd = sawStd || strings.Contains(u.values, `stdstr="a"`)
			sawHelp = sawHelp || strings.Contains(u.stdout, "--cl-name string")
		}
	}
	if !sawCL || !sawStd || !sawHelp {
		t.Fatalf("scenarios did not reach CommandLine flags (%v), std flags through the bridge (%v), help text (%v)", sawCL, sawStd, sawHelp)
	}
	// The bridge matters: without it a std flag is unknown to cobra.
	if r := runUpstreamCobra(t, 0, []string{"--stdstr=a"}); !strings.Contains(r.err, "unknown flag: --stdstr") {
		t.Errorf("upstream accepted a std flag that was not added: %v", r)
	}
}
