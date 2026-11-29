package pflag

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUnquoteUsage(t *testing.T) {
	mk := func(usage string, v Value) *Flag { return &Flag{Usage: usage, Value: v} }
	var i int
	var i2 int
	var ss []string
	cases := []struct {
		f           *Flag
		name, usage string
	}{
		{mk("a `file` to read", newStringValue("", new(string))), "file", "a file to read"},
		{mk("a `file to read", newStringValue("", new(string))), "string", "a `file to read"},
		{mk("`x`", newIntValue(0, &i)), "x", "x"},
		{mk("pre `a b` post `c`", newIntValue(0, &i)), "a b", "pre a b post `c`"},
		{mk("``", newIntValue(0, &i)), "", ""},
		{mk("plain", newIntValue(0, &i)), "int", "plain"},
		{mk("plain", newStringValue("", new(string))), "string", "plain"},
		{mk("plain", newBoolValue(false, new(bool))), "", "plain"},
		{mk("plain", boolfuncValue(nil)), "", "plain"},
		{mk("plain", funcValue(nil)), "value", "plain"},
		{mk("plain", newCountValue(0, &i2)), "count", "plain"},
		{mk("plain", newDurationValue(0, new(time.Duration))), "duration", "plain"},
		{mk("plain", newStringSliceValue(nil, &ss)), "strings", "plain"},
		{mk("plain", newStringArrayValue(nil, &ss)), "stringArray", "plain"},
		{mk("plain", &plainValue{}), "plain", "plain"},
		{mk("plain", &boolishValue{}), "", "plain"},
		{mk("plain", &notBoolValue{}), "plain", "plain"},
	}
	for _, tc := range cases {
		name, usage := UnquoteUsage(tc.f)
		if name != tc.name || usage != tc.usage {
			t.Errorf("UnquoteUsage(%q, %s) = (%q, %q), want (%q, %q)", tc.f.Usage, tc.f.Value.Type(), name, usage, tc.name, tc.usage)
		}
	}
}

type typeNamed struct {
	plainValue
	typ string
}

func (v *typeNamed) Type() string { return v.typ }

func TestUnquoteUsageTypeNames(t *testing.T) {
	for typ, want := range map[string]string{
		"bool": "", "boolfunc": "", "func": "value", "float64": "float", "int64": "int",
		"uint64": "uint", "stringSlice": "strings", "intSlice": "ints", "uintSlice": "uints",
		"boolSlice": "bools", "other": "other", "int": "int", "uint": "uint", "float32": "float32",
	} {
		name, _ := UnquoteUsage(&Flag{Value: &typeNamed{typ: typ}})
		if name != want {
			t.Errorf("type %s -> %q, want %q", typ, name, want)
		}
	}
}

func TestDefaultIsZeroValue(t *testing.T) {
	var ss []string
	var i int
	cases := []struct {
		v    Value
		def  string
		zero bool
	}{
		{newBoolValue(false, new(bool)), "false", true},
		{newBoolValue(false, new(bool)), "", true},
		{newBoolValue(false, new(bool)), "true", false},
		{&boolishValue{}, "false", true},
		{&boolishValue{}, "x", false},
		{boolfuncValue(nil), "", true},
		{boolfuncValue(nil), "x", false},
		{newDurationValue(0, new(time.Duration)), "0", true},
		{newDurationValue(0, new(time.Duration)), "0s", true},
		{newDurationValue(0, new(time.Duration)), "1s", false},
		{newDurationValue(0, new(time.Duration)), "false", false},
		{newIntValue(0, &i), "0", true},
		{newIntValue(0, &i), "1", false},
		{newIntValue(0, &i), "", false},
		{newCountValue(0, &i), "0", true},
		{newCountValue(0, &i), "2", false},
		{newStringValue("", new(string)), "", true},
		{newStringValue("", new(string)), "0", false},
		{newStringValue("", new(string)), "false", false},
		{newStringSliceValue(nil, &ss), "[]", true},
		{newStringSliceValue(nil, &ss), "[a]", false},
		{newStringSliceValue(nil, &ss), "", false},
		{newStringArrayValue(nil, &ss), "[]", true},
		{newStringArrayValue(nil, &ss), "[a]", false},
		{&plainValue{}, "false", true},
		{&plainValue{}, "<nil>", true},
		{&plainValue{}, "", true},
		{&plainValue{}, "0", true},
		{&plainValue{}, "x", false},
		{&plainValue{}, "[]", false},
		{&plainValue{}, "0s", false},
		{&notBoolValue{}, "x", false},
	}
	for _, tc := range cases {
		f := &Flag{Value: tc.v, DefValue: tc.def}
		if got := f.defaultIsZeroValue(); got != tc.zero {
			t.Errorf("%s default %q: zero = %v, want %v", tc.v.Type(), tc.def, got, tc.zero)
		}
	}
}

func usageSet() *FlagSet {
	fs := quiet()
	fs.BoolP("verbose", "v", false, "be loud")
	fs.StringP("name", "n", "joe", "the `who` to greet")
	fs.Int("count", 3, "how many")
	fs.Duration("wait", time.Second, "")
	fs.StringSlice("tags", []string{"a", "b"}, "tags\nsecond line")
	fs.String("opt", "", "optional")
	fs.Lookup("opt").NoOptDefVal = "dflt"
	fs.CountP("level", "l", "level")
	fs.Bool("hid", false, "hidden")
	_ = fs.MarkHidden("hid")
	fs.Int("old", 1, "old one")
	_ = fs.MarkDeprecated("old", "use count")
	fs.Bool("yes", true, "yes")
	fs.StringArray("arr", nil, "arrays of strings that is a long text so as to need wrapping to be tested properly ok")
	fs.BoolFunc("bf", "a func", func(string) error { return nil })
	fs.Func("fn", "a func", func(string) error { return nil })
	return fs
}

func TestFlagUsagesGolden(t *testing.T) {
	for _, cols := range []int{0, 40, 80} {
		want, err := os.ReadFile(fmt.Sprintf("testdata/usage_%d.golden", cols))
		if err != nil {
			t.Fatal(err)
		}
		if got := usageSet().FlagUsagesWrapped(cols); got != string(want) {
			t.Errorf("cols %d:\n%s\nwant:\n%s", cols, got, want)
		}
	}
	fs := usageSet()
	if fs.FlagUsages() != fs.FlagUsagesWrapped(0) {
		t.Errorf("FlagUsages differs from FlagUsagesWrapped(0)")
	}
}

func TestFlagUsagesUnsortedAndShorthandDeprecated(t *testing.T) {
	fs := quiet()
	fs.SortFlags = false
	fs.BoolP("zeta", "z", false, "last")
	fs.BoolP("alpha", "a", false, "first")
	_ = fs.MarkShorthandDeprecated("zeta", "gone")
	want := "      --zeta[=true|false]    last\n  -a, --alpha[=true|false]   first\n"
	if got := fs.FlagUsages(); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestNoOptDefValSuffixes(t *testing.T) {
	fs := quiet()
	fs.Bool("b1", false, "")
	fs.Lookup("b1").NoOptDefVal = "false"
	fs.Int("i", 0, "")
	fs.Lookup("i").NoOptDefVal = "7"
	fs.Count("c", "")
	fs.Lookup("c").NoOptDefVal = "+2"
	fs.BoolFunc("bf", "", func(string) error { return nil })
	fs.Lookup("bf").NoOptDefVal = "x"
	got := fs.FlagUsages()
	for _, sub := range []string{"--b1[=true|false][=false]", "--bf[=x]", "--c count[=+2]", "--i int[=7]"} {
		if !strings.Contains(got, sub) {
			t.Errorf("usage lacks %q:\n%s", sub, got)
		}
	}
	fs.Lookup("bf").NoOptDefVal = "true"
	fs.Lookup("c").NoOptDefVal = "+1"
	got = fs.FlagUsages()
	if strings.Contains(got, "--bf[") || strings.Contains(got, "--c count[") {
		t.Errorf("default NoOptDefVal printed:\n%s", got)
	}
}

func TestPrintDefaultsAndDefaultUsage(t *testing.T) {
	fs, out := capture()
	fs.Int("n", 2, "num")
	fs.PrintDefaults()
	if out.String() != fs.FlagUsages() || out.String() != "      --n int   num (default 2)\n" {
		t.Errorf("PrintDefaults wrote %q", out.String())
	}
	out.Reset()
	defaultUsage(fs)
	if out.String() != "Usage of t:\n      --n int   num (default 2)\n" {
		t.Errorf("defaultUsage wrote %q", out.String())
	}
}

func TestWrap(t *testing.T) {
	long := "the quick brown fox jumps over the lazy dog and keeps running far away"
	cases := []struct {
		i, w int
		s    string
		want string
	}{
		{4, 0, "a\nb", "a\n    b"},
		{4, 0, "", ""},
		{10, 30, "short", "short"},
		{10, 80, long, "the quick brown fox jumps over the lazy dog and keeps running\n          far away"},
		{10, 40, long, "the quick brown fox\n          jumps over the lazy dog\n          and keeps running far away"},
		{30, 40, "a b c d e f g h", "\n                a b c d e f g h"},
		{30, 40, "a\nb", "\n                a\n                b"},
		{35, 45, "a\nb", "\n                a\n                b"},
		{20, 36, "a\nb", "a\n                b"},
		{40, 50, "x\ny", "\n                x\n                y"},
		{4, 40, "line one\nline two is rather longer than the first one", "line one\n    line two is rather longer than\n    the first one"},
	}
	for _, tc := range cases {
		if got := wrap(tc.i, tc.w, tc.s); got != tc.want {
			t.Errorf("wrap(%d, %d, %q) = %q, want %q", tc.i, tc.w, tc.s, got, tc.want)
		}
	}
}

func TestWrapN(t *testing.T) {
	cases := []struct {
		i, slop    int
		s          string
		head, tail string
	}{
		{10, 2, "short", "short", ""},
		{5, 5, "abcdefghi", "abcdefghi", ""},
		{5, 2, "ab cd ef gh", "ab", "cd ef gh"},
		{5, 2, "abcdefghij kl mn", "abcdefghij", "kl mn"},
		{5, 2, "abcdefghijklmn", "abcdefghijklmn", ""},
		{5, 0, " abcdefghij", " abcdefghij", ""},
		{8, 1, "ab\ncd efgh ij", "ab", "cd efgh ij"},
		{8, 1, "ab cd\nef gh ij", "ab cd", "ef gh ij"},
		{8, 1, "a\n\tbcd efgh", "a", "\tbcd efgh"},
		{4, 1, "\nabcdefgh", "\nabcdefgh", ""},
	}
	for _, tc := range cases {
		h, tl := wrapN(tc.i, tc.slop, tc.s)
		if h != tc.head || tl != tc.tail {
			t.Errorf("wrapN(%d, %d, %q) = (%q, %q), want (%q, %q)", tc.i, tc.slop, tc.s, h, tl, tc.head, tc.tail)
		}
	}
}
