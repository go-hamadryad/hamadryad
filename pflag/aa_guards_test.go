package pflag

// These tests sort first on purpose: every call that a removed guard would
// turn into a nil dereference or an index panic runs under recoverTo, so the
// guard shows up as a failed assertion and not as a crashed test binary.

import (
	"strings"
	"testing"
)

func TestGuardNormalizeFirst(t *testing.T) {
	fs := quiet()
	recoverTo(t, "define", func() { fs.Bool("b", false, "") })
	recoverTo(t, "lookup", func() {
		if fs.Lookup("b") == nil {
			t.Errorf("flag not found")
		}
	})
}

func TestGuardMissingFlag(t *testing.T) {
	fs := quiet()
	fs.Bool("b", false, "")
	const missing = `flag "nope" does not exist`
	recoverTo(t, "MarkDeprecated", func() { wantErr(t, "MarkDeprecated", fs.MarkDeprecated("nope", "m"), missing) })
	recoverTo(t, "MarkShorthandDeprecated", func() { wantErr(t, "MarkShorthandDeprecated", fs.MarkShorthandDeprecated("nope", "m"), missing) })
	recoverTo(t, "MarkHidden", func() { wantErr(t, "MarkHidden", fs.MarkHidden("nope"), missing) })
	recoverTo(t, "Set", func() { wantErr(t, "Set", fs.Set("nope", "v"), "no such flag -nope") })
	recoverTo(t, "SetAnnotation", func() { wantErr(t, "SetAnnotation", fs.SetAnnotation("nope", "k", nil), "no such flag -nope") })
	recoverTo(t, "Changed", func() {
		if fs.Changed("nope") {
			t.Errorf("Changed of a missing flag is true")
		}
	})
	recoverTo(t, "Lookup", func() {
		if fs.Lookup("nope") != nil {
			t.Errorf("Lookup of a missing flag found one")
		}
	})
	recoverTo(t, "GetBool", func() { _, err := fs.GetBool("nope"); wantErr(t, "GetBool", err, missing) })
	recoverTo(t, "GetInt", func() { _, err := fs.GetInt("nope"); wantErr(t, "GetInt", err, missing) })
	recoverTo(t, "GetCount", func() { _, err := fs.GetCount("nope"); wantErr(t, "GetCount", err, missing) })
	recoverTo(t, "GetString", func() { _, err := fs.GetString("nope"); wantErr(t, "GetString", err, missing) })
	recoverTo(t, "GetDuration", func() { _, err := fs.GetDuration("nope"); wantErr(t, "GetDuration", err, missing) })
	recoverTo(t, "GetStringSlice", func() { _, err := fs.GetStringSlice("nope"); wantErr(t, "GetStringSlice", err, missing) })
	recoverTo(t, "GetStringArray", func() { _, err := fs.GetStringArray("nope"); wantErr(t, "GetStringArray", err, missing) })
	recoverTo(t, "type mismatch", func() {
		_, err := fs.GetInt("b")
		wantErr(t, "GetInt of a bool", err, "trying to get int value of flag of type bool")
		_, err = fs.GetCount("b")
		wantErr(t, "GetCount of a bool", err, "trying to get count value of flag of type bool")
	})
}

func TestGuardNormalizeFunc(t *testing.T) {
	fs := quiet()
	recoverTo(t, "default normalization", func() {
		fs.Bool("a_b", false, "")
		if fs.Lookup("a_b") == nil || fs.Lookup("a-b") != nil {
			t.Errorf("default normalization changed a name")
		}
	})
	fs = quiet()
	fs.SetNormalizeFunc(func(_ *FlagSet, name string) NormalizedName {
		return NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})
	recoverTo(t, "custom normalization", func() {
		fs.Bool("a_b", false, "")
		if fs.Lookup("a-b") == nil || fs.Lookup("a_b") == nil || fs.Lookup("a-b").Name != "a-b" {
			t.Errorf("custom normalization not applied")
		}
	})
}

func TestGuardShorthandLookup(t *testing.T) {
	fs := quiet()
	fs.BoolP("b", "x", false, "")
	recoverTo(t, "empty", func() {
		if fs.ShorthandLookup("") != nil {
			t.Errorf("ShorthandLookup(\"\") found a flag")
		}
	})
	recoverTo(t, "found", func() {
		if f := fs.ShorthandLookup("x"); f == nil || f.Name != "b" {
			t.Errorf("ShorthandLookup(x) = %v", f)
		}
		if fs.ShorthandLookup("y") != nil {
			t.Errorf("ShorthandLookup(y) found a flag")
		}
	})
	if p := panics(func() { fs.ShorthandLookup("xx") }); p == nil {
		t.Errorf("ShorthandLookup of two letters did not panic")
	}
}

func TestGuardArgIndex(t *testing.T) {
	fs := quiet()
	_ = fs.Parse([]string{"a", "b"})
	recoverTo(t, "Arg", func() {
		for i, want := range map[int]string{-1: "", 0: "a", 1: "b", 2: "", 99: ""} {
			if got := fs.Arg(i); got != want {
				t.Errorf("Arg(%d) = %q, want %q", i, got, want)
			}
		}
	})
}

func TestGuardAddFlagSetNil(t *testing.T) {
	fs := quiet()
	recoverTo(t, "AddFlagSet(nil)", func() { fs.AddFlagSet(nil) })
	other := quiet()
	other.Bool("o", false, "")
	fs.Bool("o", true, "")
	recoverTo(t, "AddFlagSet", func() { fs.AddFlagSet(other) })
	if fs.Lookup("o").DefValue != "true" || len(fs.formal) != 1 {
		t.Errorf("AddFlagSet replaced an existing flag")
	}
}

func TestGuardDefaultUsage(t *testing.T) {
	fs, out := capture()
	fs.Int("n", 0, "num")
	recoverTo(t, "-h with no Usage", func() { wantErr(t, "Parse -h", fs.Parse([]string{"-h"}), "pflag: help requested") })
	if !strings.HasPrefix(out.String(), "Usage of t:\n") {
		t.Errorf("default usage not printed: %q", out.String())
	}
	out.Reset()
	recoverTo(t, "--help with no Usage", func() { wantErr(t, "Parse --help", fs.Parse([]string{"--help"}), "pflag: help requested") })
	if !strings.HasPrefix(out.String(), "Usage of t:\n") {
		t.Errorf("default usage not printed: %q", out.String())
	}
}

func TestGuardStripUnknownFlagValue(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{nil, nil},
		{[]string{}, nil},
		{[]string{"x"}, nil},
		{[]string{"x", "y"}, []string{"y"}},
		{[]string{"-x", "y"}, []string{"-x", "y"}},
		{[]string{""}, nil},
		{[]string{"", "y"}, []string{"y"}},
	}
	for _, tc := range cases {
		recoverTo(t, "stripUnknownFlagValue", func() {
			wantStrings(t, "strip "+strings.Join(tc.in, " "), stripUnknownFlagValue(tc.in), tc.want...)
		})
	}
}

func TestGuardValueErrorsWhileParsing(t *testing.T) {
	for argv, want := range map[string]string{
		"-n=x":    `invalid argument "x" for "-n, --num" flag: must be an integer`,
		"--num=x": `invalid argument "x" for "-n, --num" flag: must be an integer`,
		"-n x":    `invalid argument "x" for "-n, --num" flag: must be an integer`,
	} {
		for _, handling := range []UnknownFlagsHandling{ErrorOnUnknownFlag, IgnoreUnknownFlag, PassUnknownFlagToArgs} {
			p := newParseSet(ContinueOnError)
			p.fs.ParseErrorsAllowlist.UnknownFlagsHandling = handling
			recoverTo(t, argv, func() { wantErr(t, argv, p.fs.Parse(strings.Fields(argv)), want) })
		}
	}
}

func TestGuardPassUnknownShorthandWithEquals(t *testing.T) {
	cases := []struct {
		argv []string
		args []string
		b    bool
	}{
		{[]string{"-z=b"}, []string{"-z=b"}, false},
		{[]string{"-z=bb"}, []string{"-z=bb"}, false},
		{[]string{"-zb"}, []string{"-z"}, true},
		{[]string{"-zbz"}, []string{"-zz"}, true},
		{[]string{"-z="}, []string{"-z="}, false},
		{[]string{"-bz=b"}, []string{"-z=b"}, true},
	}
	for _, tc := range cases {
		p := newParseSet(ContinueOnError)
		p.fs.ParseErrorsAllowlist.UnknownFlagsHandling = PassUnknownFlagToArgs
		recoverTo(t, strings.Join(tc.argv, " "), func() {
			if err := p.fs.Parse(tc.argv); err != nil {
				t.Errorf("%v: %v", tc.argv, err)
			}
			wantStrings(t, strings.Join(tc.argv, " ")+" args", p.fs.Args(), tc.args...)
			if *p.b != tc.b {
				t.Errorf("%v: b = %v, want %v", tc.argv, *p.b, tc.b)
			}
		})
	}
}

func TestGuardIgnoreUnknownShorthandWithEquals(t *testing.T) {
	p := newParseSet(ContinueOnError)
	p.fs.ParseErrorsAllowlist.UnknownFlagsHandling = IgnoreUnknownFlag
	recoverTo(t, "-z=b", func() {
		if err := p.fs.Parse([]string{"-z=b", "rest"}); err != nil {
			t.Fatal(err)
		}
		wantStrings(t, "args", p.fs.Args(), "rest")
		if *p.b {
			t.Errorf("b was set by the ignored value")
		}
	})
}

func TestGuardWrapNBounds(t *testing.T) {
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
		{3, 0, "abcd efg", "abcd", "efg"},
		{4, 1, "\nabcdefgh", "\nabcdefgh", ""},
		{8, 1, "ab\ncd efgh ij", "ab", "cd efgh ij"},
		{0, 0, "", "", ""},
		{0, 0, "a", "a", ""},
		{1, 0, "a b", "a", "b"},
	}
	for _, tc := range cases {
		recoverTo(t, "wrapN", func() {
			h, tl := wrapN(tc.i, tc.slop, tc.s)
			if h != tc.head || tl != tc.tail {
				t.Errorf("wrapN(%d, %d, %q) = (%q, %q), want (%q, %q)", tc.i, tc.slop, tc.s, h, tl, tc.head, tc.tail)
			}
		})
	}
}

func TestGuardBoolDefaultIsZero(t *testing.T) {
	for _, v := range []Value{newBoolValue(false, new(bool)), &boolishValue{}} {
		for def, want := range map[string]bool{"false": true, "": true, "0": false, "<nil>": false, "[]": false, "0s": false, "true": false} {
			f := &Flag{Value: v, DefValue: def}
			if got := f.defaultIsZeroValue(); got != want {
				t.Errorf("%T default %q: zero = %v, want %v", v, def, got, want)
			}
		}
	}
}
