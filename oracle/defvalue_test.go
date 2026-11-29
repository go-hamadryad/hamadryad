package oracle

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

// dset is what the default-text scenarios need of a FlagSet, spelled with
// builtin types so upstream and ours satisfy it unchanged.
type dset interface {
	IntVar(p *int, name string, value int, usage string)
	StringVar(p *string, name string, value string, usage string)
	BoolVar(p *bool, name string, value bool, usage string)
	DurationVar(p *time.Duration, name string, value time.Duration, usage string)
	Float64Var(p *float64, name string, value float64, usage string)
	Float32Var(p *float32, name string, value float32, usage string)
	UintVar(p *uint, name string, value uint, usage string)
	Int8Var(p *int8, name string, value int8, usage string)
	CountVar(p *int, name string, usage string)
	StringSliceVar(p *[]string, name string, value []string, usage string)
	IntSliceVar(p *[]int, name string, value []int, usage string)
}

// The scenarios take what differs between the packages through closures.
type dimpl struct {
	name string
	new  func() dfs
}

type dfs struct {
	fs      dset
	varFlag func(v interface {
		String() string
		Set(string) error
		Type() string
	}, name string)
	defValue func(name string) string
	usages   func() string
	parse    func(argv []string) error
}

type textValue struct{ p *string }

func (v textValue) String() string     { return *v.p }
func (v textValue) Set(s string) error { *v.p = s; return nil }
func (v textValue) Type() string       { return "text" }

var dimpls = []dimpl{
	{"upstream", func() dfs {
		fs := upstream.NewFlagSet("d", upstream.ContinueOnError)
		fs.SetOutput(&bytes.Buffer{})
		return dfs{fs,
			func(v interface {
				String() string
				Set(string) error
				Type() string
			}, n string) {
				fs.Var(v, n, "text flag")
			},
			func(n string) string { return fs.Lookup(n).DefValue },
			fs.FlagUsages, fs.Parse}
	}},
	{"ours", func() dfs {
		fs := ours.NewFlagSet("d", ours.ContinueOnError)
		fs.SetOutput(&bytes.Buffer{})
		return dfs{fs,
			func(v interface {
				String() string
				Set(string) error
				Type() string
			}, n string) {
				fs.Var(v, n, "text flag")
			},
			func(n string) string { return fs.Lookup(n).DefValue },
			fs.FlagUsages, fs.Parse}
	}},
}

// A scenario defines flags, then writes through the variables the way a
// program does, and returns what help would show.
type dscenario struct {
	name string
	run  func(d dfs) []string // flag names to read, after the writes
}

var dscenarios = []dscenario{
	{"shared int variable (aliases)", func(d dfs) []string {
		var n int
		d.fs.IntVar(&n, "a", 1, "first")
		d.fs.IntVar(&n, "b", 2, "second")
		return []string{"a", "b"}
	}},
	{"shared string, bool, duration, float variables", func(d dfs) []string {
		var s string
		var b bool
		var du time.Duration
		var f float64
		d.fs.StringVar(&s, "s1", "one", "")
		d.fs.StringVar(&s, "s2", "two", "")
		d.fs.BoolVar(&b, "b1", true, "")
		d.fs.BoolVar(&b, "b2", false, "")
		d.fs.DurationVar(&du, "d1", time.Second, "")
		d.fs.DurationVar(&du, "d2", time.Hour, "")
		d.fs.Float64Var(&f, "f1", 1.5, "")
		d.fs.Float64Var(&f, "f2", 2.5, "")
		return []string{"s1", "s2", "b1", "b2", "d1", "d2", "f1", "f2"}
	}},
	{"variable written after definition, before help", func(d dfs) []string {
		var (
			n  int
			s  string
			b  bool
			du time.Duration
			f  float64
			g  float32
			u  uint
			i8 int8
			c  int
		)
		d.fs.IntVar(&n, "n", 5, "")
		d.fs.StringVar(&s, "s", "dflt", "")
		d.fs.BoolVar(&b, "b", true, "")
		d.fs.DurationVar(&du, "d", 90*time.Second, "")
		d.fs.Float64Var(&f, "f", 0.1, "")
		d.fs.Float32Var(&g, "g", 0.1, "")
		d.fs.UintVar(&u, "u", 7, "")
		d.fs.Int8Var(&i8, "i8", -3, "")
		d.fs.CountVar(&c, "c", "")
		n, s, b, du, f, g, u, i8, c = 99, "changed", false, time.Minute, 9.75, 8.5, 100, 4, 3
		return []string{"n", "s", "b", "d", "f", "g", "u", "i8", "c"}
	}},
	{"slice variable written in place after definition", func(d dfs) []string {
		def := []string{"a", "b"}
		var p []string
		d.fs.StringSliceVar(&p, "l", def, "")
		p[0] = "z"
		ints := []int{1, 2}
		var q []int
		d.fs.IntSliceVar(&q, "i", ints, "")
		q[1] = 42
		return []string{"l", "i"}
	}},
	{"custom Value written after definition", func(d dfs) []string {
		s := "start"
		d.varFlag(textValue{&s}, "t")
		s = "later"
		return []string{"t"}
	}},
	{"variable written, then parsed", func(d dfs) []string {
		var n int
		d.fs.IntVar(&n, "n", 5, "")
		n = 6
		_ = d.parse([]string{"--n=7"})
		return []string{"n"}
	}},
}

func runDefScenario(im dimpl, sc dscenario) string {
	d := im.new()
	names := sc.run(d)
	var w strings.Builder
	for _, n := range names {
		fmt.Fprintf(&w, "%s=%q\n", n, d.defValue(n))
	}
	fmt.Fprintf(&w, "usages:\n%s", d.usages())
	return w.String()
}

func TestDifferentialDefValue(t *testing.T) {
	for _, sc := range dscenarios {
		want := runDefScenario(dimpls[0], sc)
		got := runDefScenario(dimpls[1], sc)
		if got != want {
			t.Errorf("%s\n--- upstream\n%s--- ours\n%s", sc.name, want, got)
		}
	}
}

// TestDifferentialDefValueControl proves the scenarios distinguish a default
// formatted at definition from one formatted from the variable at first read:
// upstream's text must show the definer's default, not the later write.
func TestDifferentialDefValueControl(t *testing.T) {
	got := runDefScenario(dimpls[0], dscenarios[0])
	if !strings.Contains(got, `a="1"`) || !strings.Contains(got, `b="2"`) {
		t.Errorf("shared variable: upstream dump does not show each flag's own default:\n%s", got)
	}
	got = runDefScenario(dimpls[0], dscenarios[2])
	if !strings.Contains(got, `n="5"`) || !strings.Contains(got, `s="dflt"`) {
		t.Errorf("written variable: upstream dump does not show the definition default:\n%s", got)
	}
	got = runDefScenario(dimpls[0], dscenarios[4])
	if !strings.Contains(got, `t="start"`) {
		t.Errorf("custom Value: upstream dump does not show the definition text:\n%s", got)
	}
}
