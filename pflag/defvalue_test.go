package pflag

import (
	"fmt"
	"strconv"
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
//
// Scalars keep the saving (the default is held typed in the Flag and formatted
// at first read); slices and maps are formatted at definition again, as before,
// because the caller can write into their backing store.
const (
	baseAllocs           = 1
	stringAllocs         = 4
	boolAllocs           = 4
	intAllocs            = 4
	int64Allocs          = 4
	floatAllocs          = 4
	durationAllocs       = 4
	stringSliceAllocs    = 7
	intSliceAllocs       = 7
	stringToStringAllocs = 9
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
	// (scalars only: a slice or a map shares its backing store with the
	// caller, who may write into it, so its text is taken at definition)
	for _, e := range fs.formal {
		fl := e.flag
		if fl.Name == "l" || fl.Name == "m" {
			if fl.DefValue == "" || fl.defKind != defNone {
				t.Fatalf("%s did not format its default at registration: %q kind=%v", fl.Name, fl.DefValue, fl.defKind)
			}
			continue
		}
		if fl.DefValue != "" || fl.defKind == defNone {
			t.Fatalf("%s formatted its default at registration: %q kind=%v", fl.Name, fl.DefValue, fl.defKind)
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
	if flag.DefValue != "7" || flag.defKind != defNone {
		t.Errorf("VarPF flag: %q kind=%v", flag.DefValue, flag.defKind)
	}
	// a flag built by hand keeps the text it was given
	fh := quiet()
	fh.AddFlag(&Flag{Name: "h", Value: newIntValue(3, &n), DefValue: "given"})
	if got := fh.Lookup("h").DefValue; got != "given" {
		t.Errorf("hand-built flag DefValue = %q", got)
	}
}

// every scalar kind keeps the text its Value gave at definition, whatever is
// written to the variable afterwards, at the extremes of its range.
func TestDefValueEveryScalarKind(t *testing.T) {
	fs := quiet()
	var (
		s   string
		bt  bool
		bf  bool
		i   int
		i8  int8
		i16 int16
		i32 int32
		i64 int64
		u   uint
		u8  uint8
		u16 uint16
		u32 uint32
		u64 uint64
		f32 float32
		f64 float64
		d   time.Duration
		c   int
	)
	fs.StringVar(&s, "s", "a b", "")
	fs.BoolVar(&bt, "bt", true, "")
	fs.BoolVar(&bf, "bf", false, "")
	fs.IntVar(&i, "i", -123456789, "")
	fs.Int8Var(&i8, "i8", -128, "")
	fs.Int16Var(&i16, "i16", -32768, "")
	fs.Int32Var(&i32, "i32", -2147483648, "")
	fs.Int64Var(&i64, "i64", -9223372036854775808, "")
	fs.UintVar(&u, "u", ^uint(0), "") // the largest uint of the platform: 32 bits on 386
	fs.Uint8Var(&u8, "u8", 255, "")
	fs.Uint16Var(&u16, "u16", 65535, "")
	fs.Uint32Var(&u32, "u32", 4294967295, "")
	fs.Uint64Var(&u64, "u64", 18446744073709551615, "")
	fs.Float32Var(&f32, "f32", 0.1, "")
	fs.Float64Var(&f64, "f64", -0.1, "")
	fs.DurationVar(&d, "d", -90*time.Minute, "")
	fs.CountVar(&c, "c", "")
	s, bt, bf, i, i8, i16, i32, i64 = "z", false, true, 1, 1, 1, 1, 1
	u, u8, u16, u32, u64, f32, f64, d, c = 1, 1, 1, 1, 1, 7, 7, 1, 1
	want := map[string]string{
		"s": "a b", "bt": "true", "bf": "false", "i": "-123456789", "i8": "-128", "i16": "-32768",
		"i32": "-2147483648", "i64": "-9223372036854775808", "u": strconv.FormatUint(uint64(^uint(0)), 10), "u8": "255",
		"u16": "65535", "u32": "4294967295", "u64": "18446744073709551615", "f32": "0.1", "f64": "-0.1",
		"d": "-1h30m0s", "c": "0",
	}
	if len(want) != 17 {
		t.Fatalf("table has %d rows", len(want))
	}
	for name, w := range want {
		if got := fs.Lookup(name).DefValue; got != w {
			t.Errorf("%s DefValue = %q, want %q", name, got, w)
		}
	}
}
