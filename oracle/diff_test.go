package oracle

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

// fset is the part of a FlagSet both implementations share, spelled with
// builtin types only so that upstream and ours satisfy it unchanged.
type fset interface {
	BoolP(name, shorthand string, value bool, usage string) *bool
	IntP(name, shorthand string, value int, usage string) *int
	StringP(name, shorthand string, value string, usage string) *string
	CountP(name, shorthand string, usage string) *int
	DurationP(name, shorthand string, value time.Duration, usage string) *time.Duration
	StringSliceP(name, shorthand string, value []string, usage string) *[]string
	StringArrayP(name, shorthand string, value []string, usage string) *[]string
	BoolFuncP(name, shorthand string, usage string, fn func(string) error)
	FuncP(name, shorthand string, usage string, fn func(string) error)
	Parse(arguments []string) error
	SetOutput(output io.Writer)
	Args() []string
	NArg() int
	NFlag() int
	Changed(name string) bool
	ArgsLenAtDash() int
	FlagUsages() string
	FlagUsagesWrapped(cols int) string
	HasFlags() bool
	Set(name, value string) error
	MarkHidden(name string) error
	MarkDeprecated(name, usageMessage string) error
	MarkShorthandDeprecated(name, usageMessage string) error
	SetInterspersed(interspersed bool)
	GetBool(name string) (bool, error)
	GetInt(name string) (int, error)
	GetString(name string) (string, error)
	GetCount(name string) (int, error)
	GetDuration(name string) (time.Duration, error)
	GetStringSlice(name string) ([]string, error)
	GetStringArray(name string) ([]string, error)
}

type impl struct {
	name string
	new  func() (fset, func(mode string))
}

var impls = []impl{
	{"upstream", func() (fset, func(string)) {
		fs := upstream.NewFlagSet("t", upstream.ContinueOnError)
		return fs, func(mode string) {
			switch mode {
			case "ignore":
				fs.ParseErrorsAllowlist.UnknownFlags = true
			case "pass":
				fs.ParseErrorsAllowlist.UnknownFlagsHandling = upstream.PassUnknownFlagToArgs
			}
		}
	}},
	{"ours", func() (fset, func(string)) {
		fs := ours.NewFlagSet("t", ours.ContinueOnError)
		return fs, func(mode string) {
			switch mode {
			case "ignore":
				fs.ParseErrorsAllowlist.UnknownFlags = true
			case "pass":
				fs.ParseErrorsAllowlist.UnknownFlagsHandling = ours.PassUnknownFlagToArgs
			}
		}
	}},
}

// run defines the same flags on one implementation, parses argv and dumps
// everything an application can observe.
func run(im impl, mode string, interspersed bool, argv []string) string {
	fs, setMode := im.new()
	var out bytes.Buffer
	fs.SetOutput(&out)
	setMode(mode)
	fs.SetInterspersed(interspersed)
	b := fs.BoolP("bool", "b", false, "a bool")
	c := fs.BoolP("cool", "c", true, "another bool")
	n := fs.IntP("num", "n", 3, "an `int` flag")
	s := fs.StringP("str", "s", "dflt", "a string")
	v := fs.CountP("verbose", "v", "count")
	d := fs.DurationP("dur", "d", time.Second, "duration")
	ss := fs.StringSliceP("sl", "l", []string{"x", "y"}, "slice")
	sa := fs.StringArrayP("arr", "a", nil, "array")
	var calls []string
	fs.BoolFuncP("bf", "f", "boolfunc", func(x string) error { calls = append(calls, "bf="+x); return nil })
	fs.FuncP("fn", "g", "func", func(x string) error {
		calls = append(calls, "fn="+x)
		if x == "bad" {
			return fmt.Errorf("refused %s", x)
		}
		return nil
	})
	fs.BoolP("hidden", "", false, "hide me")
	fs.BoolP("old", "o", false, "old one")
	fs.IntP("shdep", "z", 0, "shorthand deprecated")
	_ = fs.MarkHidden("hidden")
	_ = fs.MarkDeprecated("old", "use bool")
	_ = fs.MarkShorthandDeprecated("shdep", "use --shdep")

	var w strings.Builder
	err := fs.Parse(argv)
	fmt.Fprintf(&w, "err=%s\n", errString(err))
	fmt.Fprintf(&w, "b=%v c=%v n=%d s=%q v=%d d=%v ss=%q sa=%q calls=%q\n", *b, *c, *n, *s, *v, *d, *ss, *sa, calls)
	fmt.Fprintf(&w, "args=%q narg=%d nflag=%d dash=%d\n", fs.Args(), fs.NArg(), fs.NFlag(), fs.ArgsLenAtDash())
	for _, name := range []string{"bool", "cool", "num", "str", "verbose", "dur", "sl", "arr", "bf", "fn", "hidden", "old", "shdep", "nope"} {
		fmt.Fprintf(&w, "changed[%s]=%v ", name, fs.Changed(name))
	}
	w.WriteString("\n")
	gb, e1 := fs.GetBool("bool")
	gi, e2 := fs.GetInt("num")
	gs, e3 := fs.GetString("str")
	gc, e4 := fs.GetCount("verbose")
	gd, e5 := fs.GetDuration("dur")
	gl, e6 := fs.GetStringSlice("sl")
	ga, e7 := fs.GetStringArray("arr")
	_, e8 := fs.GetInt("bool")
	_, e9 := fs.GetBool("nope")
	_, e10 := fs.GetStringSlice("num")
	fmt.Fprintf(&w, "get %v %v %q %v %v %q %q | %s %s %s %s %s %s %s %s %s %s\n", gb, gi, gs, gc, gd, gl, ga,
		errString(e1), errString(e2), errString(e3), errString(e4), errString(e5), errString(e6), errString(e7),
		errString(e8), errString(e9), errString(e10))
	fmt.Fprintf(&w, "set %s %s %s\n", errString(fs.Set("num", "x")), errString(fs.Set("nope", "1")), errString(fs.Set("bool", "true")))
	fmt.Fprintf(&w, "mark %s %s %s\n", errString(fs.MarkHidden("nope")), errString(fs.MarkDeprecated("bool", "")), errString(fs.MarkShorthandDeprecated("nope", "m")))
	fmt.Fprintf(&w, "usages=\n%s---\n%s---\n%s---\n", fs.FlagUsages(), fs.FlagUsagesWrapped(40), fs.FlagUsagesWrapped(100))
	fmt.Fprintf(&w, "output=%q\n", out.String())
	return w.String()
}

func errString(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

var argvs = [][]string{
	nil,
	{},
	{"a", "b"},
	{"-b"}, {"--bool"}, {"--bool=false"}, {"--bool=maybe"}, {"--bool", "false"}, {"-b=false"}, {"-bc"}, {"-cb"}, {"--no-bool"},
	{"-n", "5"}, {"-n5"}, {"-n=5"}, {"--num", "5"}, {"--num=5"}, {"--num=0x10"}, {"--num=1_0"}, {"--num"}, {"-n"}, {"--num=abc"}, {"-nabc"}, {"-n="}, {"--num="},
	{"-s", "x y"}, {"-sx"}, {"-s="}, {"--str="}, {"--str"}, {"-s", ""}, {"--str=a=b"}, {"-s=a=b"},
	{"-vvv"}, {"-v", "-v"}, {"--verbose", "--verbose"}, {"--verbose=4"}, {"-vn", "2"}, {"-v=3"}, {"--verbose=x"},
	{"-d", "1m30s"}, {"--dur=2h"}, {"--dur=5"}, {"--dur"}, {"-d=1s"},
	{"--sl=a,b", "--sl", "c"}, {"-l", `"a,b",c`}, {"--sl="}, {"--sl", `"unterminated`}, {"-la,b"},
	{"--arr=a,b", "--arr", "c"}, {"-a", ""}, {"-aq", "-a", "r"},
	{"-f"}, {"--bf"}, {"--bf=false"}, {"-f", "x"}, {"-bf"},
	{"--fn=1"}, {"-g", "2"}, {"--fn"}, {"--fn=bad"}, {"-gbad"},
	{"--hidden"}, {"--old"}, {"-o"}, {"-z", "1"}, {"-z1"}, {"--shdep=2"}, {"-oz", "1"},
	{"--unknown"}, {"--unknown=1"}, {"--unknown", "val", "--bool"}, {"-x"}, {"-xb"}, {"-bx"}, {"-x=1"}, {"-bx=b"}, {"-xx"},
	{"--"}, {"--", "-b"}, {"a", "--", "-b", "c"}, {"-b", "--", "x"}, {"-"}, {"-", "-b"}, {"a", "-b", "c", "-n", "1", "d"},
	{"---bool"}, {"--=x"}, {"-=x"}, {"--="}, {"-n", "--bool"}, {"--num", "--bool"}, {"--str", "--bool"},
	{"-h"}, {"--help"}, {"-bh"}, {"-hb"}, {"--help=1"},
	{"-test.v"}, {"-test.timeout=5s"}, {"--test.v"}, {"-test.run", "X"},
	{"--bool", "--bool", "-n1", "-n2", "--str=a", "--str=b"},
	{"-bcbc"}, {"-c=false"}, {"-c", "false"}, {"--cool=0"}, {"--cool=T"}, {"--cool=False"}, {"--cool=yes"},
	{"é"}, {"--é"}, {"-é"}, {"--bool=é"}, {"-sé"},
}

func TestDifferentialParse(t *testing.T) {
	for _, mode := range []string{"error", "ignore", "pass"} {
		for _, interspersed := range []bool{true, false} {
			for _, argv := range argvs {
				want := run(impls[0], mode, interspersed, argv)
				got := run(impls[1], mode, interspersed, argv)
				if got != want {
					t.Errorf("mode=%s interspersed=%v argv=%q\n--- upstream\n%s--- ours\n%s", mode, interspersed, argv, want, got)
				}
			}
		}
	}
}

// TestDifferentialControl proves the dump can tell two runs apart: if it
// could not, the differential tests above would pass on anything.
func TestDifferentialControl(t *testing.T) {
	for _, im := range impls {
		a := run(im, "error", true, []string{"--unknown"})
		b := run(im, "error", true, []string{"--bool"})
		if a == b || !strings.Contains(a, "err=unknown flag: --unknown") || !strings.Contains(b, "b=true") {
			t.Errorf("%s: the dump does not show the parse result:\n%s\n%s", im.name, a, b)
		}
	}
}

func TestDifferentialParsePairs(t *testing.T) {
	// every ordered pair of short argvs, to cross flag state between arguments
	var short [][]string
	for _, a := range argvs {
		if len(a) <= 2 {
			short = append(short, a)
		}
	}
	for _, mode := range []string{"error", "ignore", "pass"} {
		for _, a := range short {
			for _, b := range short {
				argv := append(append([]string{}, a...), b...)
				want := run(impls[0], mode, true, argv)
				got := run(impls[1], mode, true, argv)
				if got != want {
					t.Errorf("mode=%s argv=%q\n--- upstream\n%s--- ours\n%s", mode, argv, want, got)
				}
			}
		}
	}
}
