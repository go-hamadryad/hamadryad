package oracle

import (
	"bytes"
	goflag "flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// goBoolValue is a go flag.Value that asks for the "true" shortcut.
type goBoolValue struct{ v bool }

func (b *goBoolValue) String() string { return fmt.Sprint(b != nil && b.v) }
func (b *goBoolValue) Set(s string) error {
	switch s {
	case "true":
		b.v = true
	case "false":
		b.v = false
	default:
		return fmt.Errorf("bad bool %q", s)
	}
	return nil
}
func (b *goBoolValue) IsBoolFlag() bool { return true }

// goNotBoolValue has IsBoolFlag but answers false.
type goNotBoolValue struct{ s string }

func (b *goNotBoolValue) String() string     { return b.s }
func (b *goNotBoolValue) Set(s string) error { b.s = s; return nil }
func (b *goNotBoolValue) IsBoolFlag() bool   { return false }

// goPlainValue is the plainest flag.Value.
type goPlainValue struct{ s string }

func (p *goPlainValue) String() string     { return p.s }
func (p *goPlainValue) Set(s string) error { p.s = s; return nil }

// goWordsValue ends its type name in Value, which the wrapper trims.
type goWordsValue []string

func (w *goWordsValue) String() string { return strings.Join(*w, "+") }
func (w *goWordsValue) Set(s string) error {
	*w = append(*w, s)
	return nil
}

// goSet builds a std flag set with one flag of each kind and returns what its
// values hold as text.
func goSet(out *bytes.Buffer) (*goflag.FlagSet, func() string) {
	gs := goflag.NewFlagSet("g", goflag.ContinueOnError)
	gs.SetOutput(out)
	b := gs.Bool("gbool", false, "std bool")
	s := gs.String("gstring", "gd", "std string")
	v := gs.String("v", "vd", "single letter")
	i := gs.Int("gint", 3, "std int")
	d := gs.Duration("gdur", time.Second, "std duration")
	var fn, bf []string
	gs.Func("gfunc", "std func", func(x string) error { fn = append(fn, x); return nil })
	gs.BoolFunc("gboolfunc", "std boolfunc", func(x string) error { bf = append(bf, x); return nil })
	bv := &goBoolValue{}
	gs.Var(bv, "gcustombool", "custom bool")
	nb := &goNotBoolValue{s: "n"}
	gs.Var(nb, "gnotbool", "custom, IsBoolFlag false")
	pv := &goPlainValue{s: "p"}
	gs.Var(pv, "gplain", "plain value")
	var w goWordsValue
	gs.Var(&w, "gwords", "words")
	pf := &clTestValue{s: "both"}
	gs.Var(pf, "gboth", "is also a pflag.Value")
	return gs, func() string {
		return fmt.Sprintf("gbool=%v gstring=%q v=%q gint=%d gdur=%v fn=%q bf=%q bv=%v nb=%q pv=%q w=%q pf=%q",
			*b, *s, *v, *i, *d, fn, bf, bv.v, nb.s, pv.s, w, pf.s)
	}
}

func TestPFlagFromGoFlagDifferential(t *testing.T) {
	var transcripts [2]strings.Builder
	for i, im := range clImpls {
		var out bytes.Buffer
		gs, _ := goSet(&out)
		gs.VisitAll(func(f *goflag.Flag) {
			fmt.Fprintf(&transcripts[i], "%s\n", im.api.FlagFromGo(f))
		})
	}
	if transcripts[0].String() != transcripts[1].String() {
		t.Fatalf("upstream:\n%s\nours:\n%s", &transcripts[0], &transcripts[1])
	}
	for _, want := range []string{`name="gbool" short="" usage="std bool" def="false" noopt="true"`, `name="v" short="v"`, `name="gnotbool"`, `type="shout"`, `type="goPlain"`, `type="goWords"`} {
		if !strings.Contains(transcripts[0].String(), want) {
			t.Errorf("sanity: no %q in\n%s", want, &transcripts[0])
		}
	}
}

var goArgvs = [][]string{
	nil,
	{"--gbool"},
	{"--gbool=false", "--gbool"},
	{"-v", "x"},
	{"--v=y", "-v=z"},
	{"-vq"},
	{"--gstring", "s", "--gint=9", "--gdur", "3m", "rest"},
	{"--gint", "x"},
	{"--gdur=zz"},
	{"--gfunc", "1", "--gfunc=2"},
	{"--gboolfunc", "--gboolfunc=false"},
	{"--gcustombool", "--gcustombool=false", "--gcustombool=true"},
	{"--gcustombool=maybe"},
	{"--gnotbool"},
	{"--gnotbool", "val"},
	{"--gplain", "a", "--gplain=b"},
	{"--gwords", "a", "--gwords=b"},
	{"--gboth", "lower"},
	{"-gbool"},
	{"--unknown"},
	{"--", "--gbool"},
}

// TestAddGoFlagSetDifferential adds a std flag set to CommandLine, parses with
// each argv and compares the go values, errors, parser state and usage text.
func TestAddGoFlagSetDifferential(t *testing.T) {
	sawBool := false
	for _, argv := range goArgvs {
		for _, preDefine := range []bool{false, true} {
			got := clRun(t, 0, argv, func(a clAPI, out *bytes.Buffer) string {
				if preDefine { // a pflag flag of the same name wins, as upstream
					a.String("gstring", "pflag-default", "pflag's")
					a.BoolP("gbool", "G", true, "pflag's bool")
				}
				gs, dump := goSet(out)
				a.AddGoFlagSet(gs)
				a.AddGoFlagSet(nil)
				// The same set a second time and a single flag.
				a.AddGoFlagSet(gs)
				a.AddGoFlag(gs.Lookup("gint"))
				a.SetUsage(func() { fmt.Fprint(out, "USAGE\n") })
				a.Parse()
				return fmt.Sprintf("%s\n%s\nlookup=%s | %s\nusages=%q\nout=%q",
					dump(), clState(a), a.Lookup("gstring"), a.Lookup("v"), a.FlagUsages(), out.String())
			})
			sawBool = sawBool || strings.Contains(got, "gbool=true")
		}
	}
	if !sawBool {
		t.Fatal("no scenario reached a bool go flag set by its bare name")
	}
}

func TestAddGoFlagSetParsesTheGoSet(t *testing.T) {
	// goflag's Parse(nil) marks the set parsed; upstream does it from Parse.
	clRun(t, 0, []string{"--gbool"}, func(a clAPI, out *bytes.Buffer) string {
		gs, _ := goSet(out)
		a.AddGoFlagSet(gs)
		before := gs.Parsed()
		a.Parse()
		return fmt.Sprintf("before=%v after=%v", before, gs.Parsed())
	})
}

func TestCopyToGoFlagSetDifferential(t *testing.T) {
	got := clRun(t, 0, nil, func(a clAPI, out *bytes.Buffer) string {
		a.String("s", "sd", "a string")
		a.Int("i", 1, "an int")
		a.Int64("i64", -7, "an int64")
		a.Uint("u", 8, "a uint")
		a.Uint64("u64", 9, "a uint64")
		a.IntP("j", "j", 2, "an int, shorthand")
		a.Bool("b", true, "a bool")
		a.Duration("d", 2*time.Second, "a duration")
		a.Float64("f", 1.5, "a float")
		a.Uint8P("u8", "u", 5, "a uint8")
		a.StringSliceP("ss", "S", []string{"x"}, "a slice")
		a.Count("c", "a count")
		a.Var(&clTestValue{s: "cv"}, "cv", "custom")
		a.Func("fn", "a func", func(string) error { return nil })
		a.String("old", "o", "deprecated one")
		if err := a.MarkDeprecated("old", "use s"); err != nil {
			return "mark: " + err.Error()
		}
		gs := goflag.NewFlagSet("copy", goflag.ContinueOnError)
		gs.SetOutput(out)
		a.CopyToGoFlagSet(gs)
		gs.PrintDefaults()
		perr := gs.Parse([]string{"-s", "new", "-i", "5", "-i64", "-70", "-u", "80", "-u64", "90", "-b=false", "-d", "1m", "-f", "2.5", "-cv", "xyz", "-ss", "q"})
		var sb strings.Builder
		gs.VisitAll(func(f *goflag.Flag) { fmt.Fprintf(&sb, "%s=%s|%s ", f.Name, f.Value, f.DefValue) })
		return fmt.Sprintf("perr=%v\nvalues=%s\nlookup=%s\nout=%q", perr, sb.String(), a.Lookup("s"), out.String())
	})
	for _, want := range []string{"(DEPRECATED: use s)", "perr=<nil>", "s=new|sd", "cv=XYZ", "i64=-70|-7", "u=80|8", "u64=90|9", "i=5|1", "d=1m0s|2s", "f=2.5|1.5"} {
		if !strings.Contains(got, want) {
			t.Errorf("sanity: no %q in\n%s", want, got)
		}
	}
}

func TestParseSkippedFlagsDifferential(t *testing.T) {
	for _, args := range [][]string{nil, {"-test.v"}, {"a", "-test.v=true", "--x", "-test.count", "2"}, {"-test.zz"}, {"-test.v=bad"}} {
		clRun(t, 0, nil, func(a clAPI, out *bytes.Buffer) string {
			gs := goflag.NewFlagSet("t", goflag.ContinueOnError)
			gs.SetOutput(out)
			v := gs.Bool("test.v", false, "")
			c := gs.Int("test.count", 1, "")
			err := a.ParseSkippedFlags(args, gs)
			return fmt.Sprintf("err=%v v=%v c=%d out=%q args=%q", err, *v, *c, out.String(), gs.Args())
		})
	}
}

// goFuzzSeeds feed both fuzz targets.
var goFuzzSeeds = [][3]string{
	{"--gbool", "", ""},
	{"-v", "x", ""},
	{"--gstring", "a b", "--gint=1"},
	{"--gcustombool=", "--gnotbool", "z"},
	{"--gwords=a=b", "-gbool", "--"},
	{"-vvv", "--v", "=="},
}

func FuzzDiffGoFlagParse(f *testing.F) {
	for _, s := range goFuzzSeeds {
		f.Add(s[0], s[1], s[2])
	}
	f.Fuzz(func(t *testing.T, a, b, c string) {
		oldArgs := os.Args
		defer func() { os.Args = oldArgs }()
		var res [2]string
		for i, im := range clImpls {
			var out bytes.Buffer
			restore := im.reset(0, &out)
			gs, dump := goSet(&out)
			im.api.AddGoFlagSet(gs)
			im.api.SetUsage(func() { out.WriteString("USAGE\n") })
			func() {
				defer func() {
					if r := recover(); r != nil {
						out.WriteString(fmt.Sprint("PANIC ", r))
					}
				}()
				osArgsSet(a, b, c)
				im.api.Parse()
			}()
			res[i] = fmt.Sprintf("%s\n%s\n%s\n%q", dump(), clState(im.api), im.api.Lookup("v"), out.String())
			restore()
		}
		if res[0] != res[1] {
			t.Errorf("args %q %q %q:\n upstream %s\n ours     %s", a, b, c, res[0], res[1])
		}
	})
}

func FuzzDiffPFlagFromGoFlag(f *testing.F) {
	for _, s := range goFuzzSeeds {
		f.Add(s[0], s[1], s[2])
	}
	f.Add("v", "usage", "true")
	f.Add("", "", "")
	f.Fuzz(func(t *testing.T, name, usage, def string) {
		var res [2]string
		for i, im := range clImpls {
			for _, val := range []goflag.Value{&goBoolValue{v: def == "true"}, &goPlainValue{s: def}, &goNotBoolValue{s: def}} {
				res[i] += im.api.FlagFromGo(&goflag.Flag{Name: name, Usage: usage, Value: val, DefValue: def}) + "\n"
			}
			var out bytes.Buffer
			restore := im.reset(0, &out)
			func() {
				defer func() {
					if r := recover(); r != nil {
						res[i] += fmt.Sprint("PANIC ", r)
					}
				}()
				im.api.AddGoFlag(&goflag.Flag{Name: name, Usage: usage, Value: &goPlainValue{s: def}})
				res[i] += im.api.Lookup(name) + "|" + im.api.ShorthandLookup(name)
			}()
			restore()
		}
		if res[0] != res[1] {
			t.Errorf("name %q usage %q def %q:\n upstream %s\n ours     %s", name, usage, def, res[0], res[1])
		}
	})
}
