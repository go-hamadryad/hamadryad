package pflag

import (
	"fmt"
	"testing"
	"time"
)

// Registration allocation counts, exact (testing.AllocsPerRun is exact under
// load). Each figure is a whole run: NewFlagSet plus the definer, so the
// empty set is measured too and the cost of one definition is the difference.
// Before the default was formatted lazily (Go 1.27.4, main at 4ade5ee):
//
//	empty 1, String 4, Bool 4, Int 5, Int64 5, Float64 5, Duration 5,
//	StringSlice 8, IntSlice 9, StringToString 12
const (
	baseAllocs           = 1
	stringAllocs         = 4
	boolAllocs           = 4
	intAllocs            = 4
	int64Allocs          = 4
	floatAllocs          = 4
	durationAllocs       = 4
	stringSliceAllocs    = 6
	intSliceAllocs       = 6
	stringToStringAllocs = 8
)

func TestAllocsRegistration(t *testing.T) {
	newSet := func() *FlagSet { return NewFlagSet("x", ContinueOnError) }
	var sink *FlagSet
	for _, c := range []struct {
		name string
		want float64
		def  func(fs *FlagSet)
	}{
		{"empty set", baseAllocs, func(fs *FlagSet) {}},
		{"String", stringAllocs, func(fs *FlagSet) { fs.String("s", "dflt", "") }},
		{"Bool", boolAllocs, func(fs *FlagSet) { fs.Bool("b", true, "") }},
		{"Int 12345", intAllocs, func(fs *FlagSet) { fs.Int("i", 12345, "") }},
		{"Int64 -9876543", int64Allocs, func(fs *FlagSet) { fs.Int64("i", -9876543, "") }},
		{"Float64", floatAllocs, func(fs *FlagSet) { fs.Float64("f", 2.5, "") }},
		{"Duration", durationAllocs, func(fs *FlagSet) { fs.Duration("d", 90*time.Second, "") }},
		{"StringSlice", stringSliceAllocs, func(fs *FlagSet) { fs.StringSlice("l", []string{"a", "b", "c"}, "") }},
		{"IntSlice", intSliceAllocs, func(fs *FlagSet) { fs.IntSlice("l", []int{1, 2, 3}, "") }},
		{"StringToString", stringToStringAllocs, func(fs *FlagSet) { fs.StringToString("m", map[string]string{"a": "1", "b": "2"}, "") }},
	} {
		wantAllocs(t, "registration of "+c.name, c.want, func() {
			fs := newSet()
			c.def(fs)
			sink = fs
		})
	}
	_ = sink
}

// the default text must be what Value.String() said at definition, whenever
// it is first read, and must not follow the value afterwards.
func TestDefValueIsLazyButExact(t *testing.T) {
	fs := quiet()
	i := fs.Int("i", 12345, "")
	s := fs.String("s", "dflt", "")
	l := fs.StringSlice("l", []string{"a", "b"}, "")
	m := fs.StringToString("m", map[string]string{"k": "v"}, "")
	d := fs.Duration("d", 90*time.Second, "")
	b := fs.Bool("b", true, "")
	c := fs.Count("c", "")
	_, _, _, _, _, _, _ = i, s, l, m, d, b, c

	// nothing was formatted at definition
	for _, fl := range fs.formal {
		if fl.DefValue != "" || !fl.defPending {
			t.Fatalf("%s formatted its default at registration: %q pending=%v", fl.Name, fl.DefValue, fl.defPending)
		}
	}
	// the flag set up: read through every accessor kind, each on its own set
	want := map[string]string{"i": "12345", "s": "dflt", "l": "[a,b]", "m": "[k=v]", "d": "1m30s", "b": "true", "c": "0"}
	reads := map[string]func(fs *FlagSet, n string) *Flag{
		"Lookup":          func(fs *FlagSet, n string) *Flag { return fs.Lookup(n) },
		"ShorthandLookup": nil, // below, needs a shorthand
		"VisitAll": func(fs *FlagSet, n string) *Flag {
			var got *Flag
			fs.VisitAll(func(f *Flag) {
				if f.Name == n {
					got = f
				}
			})
			return got
		},
	}
	for how, read := range reads {
		if read == nil {
			continue
		}
		fs2 := quiet()
		fs2.Int("i", 12345, "")
		fs2.String("s", "dflt", "")
		fs2.StringSlice("l", []string{"a", "b"}, "")
		fs2.StringToString("m", map[string]string{"k": "v"}, "")
		fs2.Duration("d", 90*time.Second, "")
		fs2.Bool("b", true, "")
		fs2.Count("c", "")
		for n, w := range want {
			if got := read(fs2, n).DefValue; got != w {
				t.Errorf("%s(%q).DefValue = %q, want %q", how, n, got, w)
			}
		}
	}
	// the shorthand route
	fsh := quiet()
	fsh.IntP("i", "j", 12345, "")
	if got := fsh.ShorthandLookup("j").DefValue; got != "12345" {
		t.Errorf("ShorthandLookup DefValue = %q", got)
	}
	// parsing resolves the default before the first Set moves the value
	fp := quiet()
	pi := fp.Int("i", 12345, "")
	pl := fp.StringSlice("l", []string{"a", "b"}, "")
	if err := fp.Parse([]string{"--i=7", "--l=z"}); err != nil {
		t.Fatal(err)
	}
	if *pi != 7 || fmt.Sprint(*pl) != "[z]" {
		t.Fatalf("parse gave %v %v", *pi, *pl)
	}
	if got := fp.Lookup("i").DefValue; got != "12345" {
		t.Errorf("DefValue after --i=7 = %q, want 12345", got)
	}
	if got := fp.Lookup("l").DefValue; got != "[a,b]" {
		t.Errorf("DefValue after --l=z = %q, want [a,b]", got)
	}
	// and so does Set
	fq := quiet()
	qi := fq.Int("i", 12345, "")
	if err := fq.Set("i", "8"); err != nil || *qi != 8 {
		t.Fatalf("Set = %v, %v", err, *qi)
	}
	if got := fq.Lookup("i").DefValue; got != "12345" {
		t.Errorf("DefValue after Set = %q", got)
	}
	// a flag returned by VarPF is already resolved
	fv := quiet()
	n := 5
	flag := fv.VarPF(newIntValue(7, &n), "n", "", "")
	if flag.DefValue != "7" || flag.defPending {
		t.Errorf("VarPF flag: %q pending=%v", flag.DefValue, flag.defPending)
	}
	// a flag built by hand keeps the text it was given
	fh := quiet()
	fh.AddFlag(&Flag{Name: "h", Value: newIntValue(3, &n), DefValue: "given"})
	if got := fh.Lookup("h").DefValue; got != "given" {
		t.Errorf("hand-built flag DefValue = %q", got)
	}
}
