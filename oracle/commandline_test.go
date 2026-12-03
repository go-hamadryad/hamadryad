package oracle

import (
	"bytes"
	goflag "flag"
	"fmt"
	"strings"
	"testing"
	"time"
)

// clDefine defines one flag of each family on CommandLine through the
// package-level functions and returns a function that prints their values.
func clDefine(a clAPI) func() string {
	b := a.BoolP("verbose", "v", false, "be verbose")
	var bv, bvp bool
	a.BoolVar(&bv, "plain", false, "plain bool")
	a.BoolVarP(&bvp, "quiet", "q", true, "quiet bool")
	s := a.String("name", "def", "a name")
	sp := a.StringP("out", "o", "", "output")
	var sv, svp string
	a.StringVar(&sv, "sv", "x", "")
	a.StringVarP(&svp, "svp", "s", "y", "")
	i := a.Int("num", 7, "a number")
	ip := a.IntP("jobs", "j", 1, "jobs")
	var iv int
	a.IntVar(&iv, "iv", -3, "")
	u8 := a.Uint8P("u8", "u", 200, "")
	f := a.Float64("ratio", 0.5, "")
	d := a.Duration("wait", 1500*time.Millisecond, "")
	var dv time.Duration
	a.DurationVarP(&dv, "dv", "d", time.Hour, "")
	c := a.CountP("level", "l", "level")
	c2 := a.Count("noise", "")
	ss := a.StringSliceP("list", "L", []string{"a", "b"}, "")
	sa := a.StringArray("arr", nil, "")
	var fnCalls, bfCalls []string
	a.Func("fn", "calls fn", func(v string) error { fnCalls = append(fnCalls, v); return nil })
	a.BoolFuncP("bf", "B", "calls bf", func(v string) error { bfCalls = append(bfCalls, v); return nil })
	cv := &clTestValue{s: "init"}
	a.VarP(cv, "shout", "S", "custom value")
	cv2 := &clTestValue{}
	a.Var(cv2, "shout2", "custom value 2")
	m := a.StringToString("kv", map[string]string{"k": "v"}, "")
	return func() string {
		return fmt.Sprintf("b=%v bv=%v bvp=%v s=%q sp=%q sv=%q svp=%q i=%d ip=%d iv=%d u8=%d f=%v d=%v dv=%v c=%d c2=%d ss=%q sa=%q fn=%q bf=%q cv=%q cv2=%q m=%v",
			*b, bv, bvp, *s, *sp, sv, svp, *i, *ip, iv, *u8, *f, *d, dv, *c, *c2, *ss, *sa, fnCalls, bfCalls, cv.s, cv2.s, *m)
	}
}

// clState prints what CommandLine knows after a parse.
func clState(a clAPI) string {
	return fmt.Sprintf("parsed=%v args=%q narg=%d arg0=%q arg5=%q nflag=%d visit=%v visitall=%v dash=%d",
		a.Parsed(), a.Args(), a.NArg(), a.Arg(0), a.Arg(5), a.NFlag(), a.Visit(), a.VisitAll(), a.ArgsLenAtDash())
}

var clArgvs = [][]string{
	nil,
	{},
	{"x"},
	{"-v", "--name=n", "-o", "file", "--num", "12", "pos1", "pos2"},
	{"-vql", "-l", "--noise", "--noise"},
	{"--list=a,b", "-L", "c", "--arr", "x,y", "--arr=z"},
	{"--fn", "1", "--fn=2", "--bf", "-B", "--bf=false", "--bf=true"},
	{"--shout", "abc", "-S", "def", "--shout2=q"},
	{"--kv", "a=b", "--kv=c=d"},
	{"-j3", "-uvq", "-d", "2h", "--wait=1m", "--ratio", "1e3"},
	{"--", "-v", "--name"},
	{"-v", "--", "a", "-b"},
	{"a", "-v", "b", "--num", "1"},
	{"--plain", "--plain=false"},
	{"--help"},
	{"-h"},
	{"--zz"},
	{"-z"},
	{"--num"},
	{"--num=abc"},
	{"--u8=300"},
	{"--wait=zz"},
	{"---name"},
	{"-test.v"},
	{"--name=a", "--NAME=b"},
}

// TestCommandLineParseDifferential parses each argv through Parse() with every
// error-handling mode that returns or panics, and compares the transcripts
// (values, parser state, error text, usage output).
func TestCommandLineParseDifferential(t *testing.T) {
	sawUsage, sawValues := false, false
	for _, eh := range []int{0, 2} { // ContinueOnError, PanicOnError
		for _, argv := range clArgvs {
			got := clRun(t, eh, argv, func(a clAPI, out *bytes.Buffer) string {
				vals := clDefine(a)
				var perr string
				func() {
					defer func() {
						if r := recover(); r != nil {
							perr = fmt.Sprint("panic: ", r)
						}
					}()
					a.Parse()
				}()
				return fmt.Sprintf("%s\n%s\nperr=%s\nout=%q", vals(), clState(a), perr, out.String())
			})
			sawUsage = sawUsage || strings.Contains(got, "Usage of prog")
			sawValues = sawValues || strings.Contains(got, "cv2=\"Q\"")
		}
	}
	if !sawUsage || !sawValues {
		t.Fatalf("the scenarios did not reach the usage path (%v) or the custom values (%v)", sawUsage, sawValues)
	}
}

func TestCommandLineParseAllDifferential(t *testing.T) {
	for _, argv := range clArgvs {
		clRun(t, 0, argv, func(a clAPI, out *bytes.Buffer) string {
			vals := clDefine(a)
			var seen []string
			a.ParseAll(func(n, v string) error { seen = append(seen, n+"="+v); return nil })
			return fmt.Sprintf("%s\n%s\nseen=%q\nout=%q", vals(), clState(a), seen, out.String())
		})
	}
}

func TestCommandLineLookupSetVisitDifferential(t *testing.T) {
	got := clRun(t, 0, nil, func(a clAPI, out *bytes.Buffer) string {
		vals := clDefine(a)
		var sb strings.Builder
		for _, n := range []string{"verbose", "v", "name", "level", "shout", "fn", "bf", "missing", ""} {
			fmt.Fprintf(&sb, "lookup %q: %s\n", n, a.Lookup(n))
		}
		for _, n := range []string{"v", "q", "S", "B", "z"} {
			fmt.Fprintf(&sb, "short %q: %s\n", n, a.ShorthandLookup(n))
		}
		fmt.Fprintf(&sb, "short \"vv\": %s\n", a.ShorthandLookup("vv"))
		for _, kv := range [][2]string{{"name", "set"}, {"num", "9"}, {"num", "x"}, {"nope", "1"}, {"v", "true"}, {"verbose", "true"}, {"fn", "z"}} {
			fmt.Fprintf(&sb, "set %v: %v\n", kv, a.Set(kv[0], kv[1]))
		}
		fmt.Fprintf(&sb, "%s\n%s\n", vals(), clState(a))
		a.PrintDefaults()
		a.Usage()
		fmt.Fprintf(&sb, "usages: %q\nout: %q", a.FlagUsages(), out.String())
		return sb.String()
	})
	for _, want := range []string{"lookup \"verbose\": name=\"verbose\"", "Usage of prog:", "--shout shout", "short \"vv\": panic"} {
		if !strings.Contains(got, want) {
			t.Errorf("sanity: transcript lacks %q:\n%s", want, got)
		}
	}
}

func TestCommandLineInterspersedDifferential(t *testing.T) {
	for _, argv := range clArgvs {
		clRun(t, 0, argv, func(a clAPI, out *bytes.Buffer) string {
			vals := clDefine(a)
			a.SetInterspersed(false)
			a.Parse()
			return fmt.Sprintf("%s\n%s\nout=%q", vals(), clState(a), out.String())
		})
	}
}

// TestCommandLineCustomUsage checks that a failing Parse calls the
// package-level Usage variable (not the FlagSet's field) on CommandLine.
func TestCommandLineCustomUsage(t *testing.T) {
	got := clRun(t, 2, []string{"--bad"}, func(a clAPI, out *bytes.Buffer) string {
		calls := 0
		a.SetUsage(func() { calls++; fmt.Fprint(out, "CUSTOM USAGE\n") })
		clDefine(a)
		var perr string
		func() {
			defer func() { perr = fmt.Sprint(recover()) }()
			a.Parse()
		}()
		return fmt.Sprintf("calls=%d perr=%s out=%q", calls, perr, out.String())
	})
	if !strings.Contains(got, "calls=1") || !strings.Contains(got, "CUSTOM USAGE") {
		t.Fatalf("custom Usage not called once: %s", got)
	}
}

// TestCommandLineGoFlagParseHook checks that Parse on CommandLine parses the go
// flag sets added to it (with no arguments), as upstream does.
func TestCommandLineGoFlagParseHook(t *testing.T) {
	got := clRun(t, 0, []string{"--gs=1"}, func(a clAPI, out *bytes.Buffer) string {
		gs := goflag.NewFlagSet("g", goflag.ContinueOnError)
		gs.SetOutput(out)
		gs.String("gs", "gdef", "go string")
		a.AddGoFlagSet(gs)
		a.Parse()
		return fmt.Sprintf("gparsed=%v args=%q gs=%v", gs.Parsed(), gs.Args(), a.Lookup("gs"))
	})
	if !strings.Contains(got, "gparsed=true") {
		t.Fatalf("go flag set not parsed: %s", got)
	}
}
