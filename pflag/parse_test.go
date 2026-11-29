package pflag

import (
	"errors"
	"strings"
	"testing"
)

type parseSet struct {
	fs     *FlagSet
	b, c   *bool
	n      *int
	s      *string
	v      *int
	usage  int
	output *strings.Builder
}

func newParseSet(h ErrorHandling) *parseSet {
	p := &parseSet{fs: NewFlagSet("t", h), output: &strings.Builder{}}
	p.fs.SetOutput(p.output)
	p.b = p.fs.BoolP("bool", "b", false, "")
	p.c = p.fs.BoolP("cool", "c", false, "")
	p.n = p.fs.IntP("num", "n", 0, "")
	p.s = p.fs.StringP("str", "s", "", "")
	p.v = p.fs.CountP("verbose", "v", "")
	p.fs.Usage = func() { p.usage++ }
	return p
}

func TestParseValid(t *testing.T) {
	type want struct {
		b, c bool
		n    int
		s    string
		v    int
		args string
		dash int
	}
	cases := []struct {
		argv []string
		want want
	}{
		{nil, want{dash: -1}},
		{[]string{"--bool"}, want{b: true, dash: -1}},
		{[]string{"--bool=false"}, want{dash: -1}},
		{[]string{"--bool=true", "x"}, want{b: true, args: "x", dash: -1}},
		{[]string{"--num", "4"}, want{n: 4, dash: -1}},
		{[]string{"--num=0x10"}, want{n: 16, dash: -1}},
		{[]string{"--str="}, want{dash: -1}},
		{[]string{"--str=a=b"}, want{s: "a=b", dash: -1}},
		{[]string{"-n", "4"}, want{n: 4, dash: -1}},
		{[]string{"-n4"}, want{n: 4, dash: -1}},
		{[]string{"-n=4"}, want{n: 4, dash: -1}},
		{[]string{"-bc"}, want{b: true, c: true, dash: -1}},
		{[]string{"-bcn7"}, want{b: true, c: true, n: 7, dash: -1}},
		{[]string{"-bcn", "7"}, want{b: true, c: true, n: 7, dash: -1}},
		{[]string{"-vvv"}, want{v: 3, dash: -1}},
		{[]string{"-v", "-v"}, want{v: 2, dash: -1}},
		{[]string{"--verbose=5"}, want{v: 5, dash: -1}},
		{[]string{"-b=false"}, want{dash: -1}},
		{[]string{"-sab"}, want{s: "ab", dash: -1}},
		{[]string{"-s=ab"}, want{s: "ab", dash: -1}},
		{[]string{"-s="}, want{s: "=", dash: -1}},
		{[]string{"-s", ""}, want{dash: -1}},
		{[]string{"a", "-b", "c"}, want{b: true, args: "a c", dash: -1}},
		{[]string{"-", "x"}, want{args: "- x", dash: -1}},
		{[]string{"", "x"}, want{args: " x", dash: -1}},
		{[]string{"a", "--", "-b", "c"}, want{args: "a -b c", dash: 1}},
		{[]string{"--"}, want{dash: 0}},
		{[]string{"-b", "--", "--"}, want{b: true, args: "--", dash: 0}},
		{[]string{"--num", "-3"}, want{n: -3, dash: -1}},
		{[]string{"--str", "--bool"}, want{s: "--bool", dash: -1}},
		{[]string{"-test.v=true", "-b"}, want{b: true, dash: -1}},
	}
	for _, tc := range cases {
		p := newParseSet(ContinueOnError)
		if err := p.fs.Parse(tc.argv); err != nil {
			t.Errorf("%q: %v", tc.argv, err)
			continue
		}
		got := want{*p.b, *p.c, *p.n, *p.s, *p.v, strings.Join(p.fs.Args(), " "), p.fs.ArgsLenAtDash()}
		if got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.argv, got, tc.want)
		}
		if !p.fs.Parsed() || p.usage != 0 || p.output.Len() != 0 {
			t.Errorf("%q: parsed %v, usage calls %d, output %q", tc.argv, p.fs.Parsed(), p.usage, p.output.String())
		}
	}
}

func TestParseNotInterspersed(t *testing.T) {
	p := newParseSet(ContinueOnError)
	p.fs.SetInterspersed(false)
	if err := p.fs.Parse([]string{"-b", "a", "-c", "--num=3"}); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "Args", p.fs.Args(), "a", "-c", "--num=3")
	if !*p.b || *p.c || *p.n != 0 {
		t.Errorf("b=%v c=%v n=%d", *p.b, *p.c, *p.n)
	}
}

func TestParseResetsArgs(t *testing.T) {
	p := newParseSet(ContinueOnError)
	_ = p.fs.Parse([]string{"a", "b"})
	_ = p.fs.Parse(nil)
	if p.fs.NArg() != 0 {
		t.Errorf("args survive a second Parse: %q", p.fs.Args())
	}
	if p.fs.Args() == nil {
		t.Errorf("Args() is nil after Parse")
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"--zz"}, "unknown flag: --zz"},
		{[]string{"--zz=1"}, "unknown flag: --zz"},
		{[]string{"-z"}, "unknown shorthand flag: 'z' in -z"},
		{[]string{"-bz"}, "unknown shorthand flag: 'z' in -z"},
		{[]string{"-zb"}, "unknown shorthand flag: 'z' in -zb"},
		{[]string{"--num"}, "flag needs an argument: --num"},
		{[]string{"-n"}, "flag needs an argument: 'n' in -n"},
		{[]string{"-bn"}, "flag needs an argument: 'n' in -n"},
		{[]string{"--num=abc"}, `invalid argument "abc" for "-n, --num" flag: must be an integer`},
		{[]string{"-n", "abc"}, `invalid argument "abc" for "-n, --num" flag: must be an integer`},
		{[]string{"--bool=maybe"}, `invalid argument "maybe" for "-b, --bool" flag: must be true or false`},
		{[]string{"---num"}, "bad flag syntax: ---num"},
		{[]string{"--=x"}, "bad flag syntax: --=x"},
		{[]string{"-b", "--=x", "-c"}, "bad flag syntax: --=x"},
	}
	for _, tc := range cases {
		p := newParseSet(ContinueOnError)
		err := p.fs.Parse(tc.argv)
		wantErr(t, strings.Join(tc.argv, " "), err, tc.want)
		if p.usage != 0 || p.output.Len() != 0 {
			t.Errorf("%q: ContinueOnError printed (usage %d, output %q)", tc.argv, p.usage, p.output.String())
		}
	}
}

func TestParseErrorTypes(t *testing.T) {
	p := newParseSet(ContinueOnError)
	var ne *NotExistError
	err := p.fs.Parse([]string{"-bz"})
	if !errors.As(err, &ne) || ne.GetSpecifiedName() != "z" || ne.GetSpecifiedShortnames() != "z" {
		t.Errorf("unknown shorthand error = %#v", err)
	}
	var vr *ValueRequiredError
	err = p.fs.Parse([]string{"-bn"})
	if !errors.As(err, &vr) || vr.GetFlag() != p.fs.Lookup("num") || vr.GetSpecifiedName() != "n" || vr.GetSpecifiedShortnames() != "n" {
		t.Errorf("value required error = %#v", err)
	}
	err = p.fs.Parse([]string{"--num"})
	if !errors.As(err, &vr) || vr.GetSpecifiedName() != "num" || vr.GetSpecifiedShortnames() != "" {
		t.Errorf("long value required error = %#v", err)
	}
	var is *InvalidSyntaxError
	err = p.fs.Parse([]string{"--=x"})
	if !errors.As(err, &is) || is.GetSpecifiedFlag() != "--=x" {
		t.Errorf("invalid syntax error = %#v", err)
	}
}

func TestParseHelp(t *testing.T) {
	for _, argv := range [][]string{{"--help"}, {"-h"}, {"-bh"}, {"--help=1"}} {
		p := newParseSet(ContinueOnError)
		err := p.fs.Parse(argv)
		if err != ErrHelp || p.usage != 1 {
			t.Errorf("%q: err %v, usage calls %d", argv, err, p.usage)
		}
	}
	// a defined help flag wins
	p := newParseSet(ContinueOnError)
	h := p.fs.Bool("help", false, "")
	if err := p.fs.Parse([]string{"--help"}); err != nil || !*h || p.usage != 0 {
		t.Errorf("defined --help: %v %v %d", err, *h, p.usage)
	}
	p = newParseSet(ContinueOnError)
	hh := p.fs.BoolP("hh", "h", false, "")
	if err := p.fs.Parse([]string{"-h"}); err != nil || !*hh || p.usage != 0 {
		t.Errorf("defined -h: %v %v %d", err, *hh, p.usage)
	}
}

func TestParseFailPrintsUsageUnlessContinue(t *testing.T) {
	for _, h := range []ErrorHandling{ExitOnError, PanicOnError} {
		for _, argv := range [][]string{{"--zz"}, {"-z"}, {"--num"}, {"-n"}, {"--num=x"}, {"-n", "x"}, {"---x"}} {
			p := newParseSet(h)
			var exit []int
			defer func(old func(int)) { osExit = old }(osExit)
			osExit = func(c int) { exit = append(exit, c) }
			var got any
			if h == PanicOnError {
				got = panics(func() { _ = p.fs.Parse(argv) })
				if e, ok := got.(error); !ok || e == nil {
					t.Errorf("%v %q: panic value %v", h, argv, got)
				}
			} else {
				_ = p.fs.Parse(argv)
				if len(exit) != 1 || exit[0] != 2 {
					t.Errorf("%v %q: exit codes %v", h, argv, exit)
				}
			}
			if p.usage != 1 {
				t.Errorf("%v %q: usage printed %d times", h, argv, p.usage)
			}
		}
	}
}

func TestExitOnErrorPrintsErrorAndExits(t *testing.T) {
	defer func(old func(int)) { osExit = old }(osExit)
	var exit []int
	osExit = func(c int) { exit = append(exit, c) }
	p := newParseSet(ExitOnError)
	p.fs.Usage = nil
	if err := p.fs.Parse([]string{"--zz"}); err != nil {
		t.Errorf("Parse returned %v after exit", err)
	}
	want := "Usage of t:\n" + p.fs.FlagUsages() + "unknown flag: --zz\n"
	if p.output.String() != want || len(exit) != 1 || exit[0] != 2 {
		t.Errorf("output %q (want %q), exit %v", p.output.String(), want, exit)
	}
	exit = nil
	p.output.Reset()
	p.fs.Usage = func() {}
	if err := p.fs.Parse([]string{"-h"}); err != nil || p.output.Len() != 0 || len(exit) != 1 || exit[0] != 0 {
		t.Errorf("help: err %v, output %q, exit %v", err, p.output.String(), exit)
	}
	// success does not exit
	exit = nil
	if err := p.fs.Parse([]string{"-b"}); err != nil || len(exit) != 0 {
		t.Errorf("success: err %v, exit %v", err, exit)
	}
}

func TestPanicOnErrorPanicsWithTheError(t *testing.T) {
	p := newParseSet(PanicOnError)
	r := panics(func() { _ = p.fs.Parse([]string{"-h"}) })
	if r != ErrHelp {
		t.Errorf("panic = %v, want ErrHelp", r)
	}
	if r := panics(func() { _ = p.fs.Parse([]string{"-b"}) }); r != nil {
		t.Errorf("panic on success: %v", r)
	}
}

func TestDefaultUsageFunction(t *testing.T) {
	fs, out := capture()
	fs.Int("num", 0, "the number")
	err := fs.Parse([]string{"-h"})
	if err != ErrHelp || out.String() != "Usage of t:\n      --num int   the number\n" {
		t.Errorf("err %v, output %q", err, out.String())
	}
}

func TestParseUnknownFlagsHandling(t *testing.T) {
	type cfg func(*FlagSet)
	ignore := func(f *FlagSet) { f.ParseErrorsAllowlist.UnknownFlagsHandling = IgnoreUnknownFlag }
	ignoreOld := func(f *FlagSet) { f.ParseErrorsAllowlist.UnknownFlags = true }
	ignoreWL := func(f *FlagSet) { f.ParseErrorsWhitelist.UnknownFlags = true }
	passWL := func(f *FlagSet) { f.ParseErrorsWhitelist.UnknownFlagsHandling = PassUnknownFlagToArgs }
	pass := func(f *FlagSet) { f.ParseErrorsAllowlist.UnknownFlagsHandling = PassUnknownFlagToArgs }
	passOverIgnoreOld := func(f *FlagSet) {
		f.ParseErrorsAllowlist.UnknownFlagsHandling = PassUnknownFlagToArgs
		f.ParseErrorsAllowlist.UnknownFlags = true
	}
	allowOverWL := func(f *FlagSet) {
		f.ParseErrorsAllowlist.UnknownFlagsHandling = PassUnknownFlagToArgs
		f.ParseErrorsWhitelist.UnknownFlagsHandling = IgnoreUnknownFlag
	}
	oldOverWL := func(f *FlagSet) {
		f.ParseErrorsAllowlist.UnknownFlags = true
		f.ParseErrorsWhitelist.UnknownFlagsHandling = PassUnknownFlagToArgs
	}
	cases := []struct {
		name string
		set  cfg
		argv []string
		args string
		b    bool
	}{
		{"ignore long", ignore, []string{"--zz", "-b"}, "", true},
		{"ignore long arg", ignore, []string{"--zz", "a", "-b"}, "", true},
		{"ignore long arg twice", ignore, []string{"--zz", "a", "c", "-b"}, "c", true},
		{"ignore long arg only", ignore, []string{"--zz", "a"}, "", false},
		{"ignore long value", ignore, []string{"--zz=1", "a", "-b"}, "a", true},
		{"ignore long empty first", ignore, []string{"--zz", "", "x", "-b"}, "x", true},
		{"ignore short", ignore, []string{"-z", "-b"}, "", true},
		{"ignore short arg", ignore, []string{"-z", "a"}, "", false},
		{"ignore short eq", ignore, []string{"-z=1", "a", "-b"}, "a", true},
		{"ignore short group", ignore, []string{"-zb"}, "", true},
		{"ignore old field", ignoreOld, []string{"--zz", "-b"}, "", true},
		{"ignore whitelist", ignoreWL, []string{"--zz", "-b"}, "", true},
		{"pass long", pass, []string{"--zz", "-b"}, "--zz", true},
		{"pass long value", pass, []string{"--zz=1", "x"}, "--zz=1 x", false},
		{"pass short", pass, []string{"-z", "x"}, "-z x", false},
		{"pass short eq", pass, []string{"-z=1"}, "-z=1", false},
		{"pass short group", pass, []string{"-zbq"}, "-zq", true},
		{"pass short group eq", pass, []string{"-bz=1"}, "-z=1", true},
		{"pass whitelist", passWL, []string{"--zz"}, "--zz", false},
		{"pass wins over old", passOverIgnoreOld, []string{"--zz", "x"}, "--zz x", false},
		{"allowlist wins over whitelist", allowOverWL, []string{"--zz", "x"}, "--zz x", false},
		{"old allowlist field wins over whitelist handling", oldOverWL, []string{"--zz", "x", "y"}, "y", false},
	}
	for _, tc := range cases {
		p := newParseSet(ContinueOnError)
		tc.set(p.fs)
		if err := p.fs.Parse(tc.argv); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := strings.Join(p.fs.Args(), " "); got != tc.args || *p.b != tc.b {
			t.Errorf("%s: args %q b %v, want %q %v", tc.name, got, *p.b, tc.args, tc.b)
		}
	}
	// the default still errors, and prints nothing under ContinueOnError
	p := newParseSet(ContinueOnError)
	if getH := p.fs.getUnknownFlagsHandling(); getH != ErrorOnUnknownFlag {
		t.Errorf("default handling = %v", getH)
	}
}

func TestUnknownFlagErrorText(t *testing.T) {
	wantErr(t, "unknownFlagError", &unknownFlagError{UnknownFlags: "-xy"}, "unknown flag: -xy")
}

func TestStripUnknownFlagValue(t *testing.T) {
	if got := stripUnknownFlagValue(nil); got != nil {
		t.Errorf("nil -> %v", got)
	}
	wantStrings(t, "flag next", stripUnknownFlagValue([]string{"-a", "b"}), "-a", "b")
	wantStrings(t, "value then more", stripUnknownFlagValue([]string{"v", "b"}), "b")
	if got := stripUnknownFlagValue([]string{"v"}); got != nil {
		t.Errorf("last value -> %v", got)
	}
	wantStrings(t, "empty value", stripUnknownFlagValue([]string{"", "b"}), "b")
}

func TestShorthandDeprecatedMessage(t *testing.T) {
	p := newParseSet(ContinueOnError)
	_ = p.fs.MarkShorthandDeprecated("bool", "use --bool")
	if err := p.fs.Parse([]string{"-b"}); err != nil {
		t.Fatal(err)
	}
	if p.output.String() != "Flag shorthand -b has been deprecated, use --bool\n" {
		t.Errorf("output = %q", p.output.String())
	}
	p.output.Reset()
	_ = p.fs.Parse([]string{"--bool"})
	if p.output.Len() != 0 {
		t.Errorf("long form printed %q", p.output.String())
	}
}

func TestDeprecatedMessageUsesTypedName(t *testing.T) {
	p := newParseSet(ContinueOnError)
	p.fs.SetNormalizeFunc(func(_ *FlagSet, name string) NormalizedName {
		return NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})
	p.fs.Bool("old-name", false, "")
	_ = p.fs.MarkDeprecated("old-name", "gone")
	if err := p.fs.Parse([]string{"--old_name"}); err != nil {
		t.Fatal(err)
	}
	if p.output.String() != "Flag --old_name has been deprecated, gone\n" {
		t.Errorf("output = %q", p.output.String())
	}
	p.output.Reset()
	_ = p.fs.Set("old-name", "true")
	if p.output.String() != "Flag --old-name has been deprecated, gone\n" {
		t.Errorf("Set output = %q", p.output.String())
	}
}

func TestParseAll(t *testing.T) {
	p := newParseSet(ContinueOnError)
	var seen []string
	err := p.fs.ParseAll([]string{"-b", "x", "--num=3", "-cn", "4", "--", "y"}, func(f *Flag, v string) error {
		seen = append(seen, f.Name+"="+v)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "calls", seen, "bool=true", "num=3", "cool=true", "num=4")
	wantStrings(t, "Args", p.fs.Args(), "x", "y")
	if *p.b || *p.n != 0 || !p.fs.Parsed() || p.fs.NFlag() != 0 {
		t.Errorf("ParseAll set values: b=%v n=%d", *p.b, *p.n)
	}

	err = p.fs.ParseAll([]string{"-b"}, func(*Flag, string) error { return errBoom })
	wantErr(t, "callback error", err, "boom")
	err = p.fs.ParseAll([]string{"--zz"}, func(*Flag, string) error { return nil })
	wantErr(t, "unknown", err, "unknown flag: --zz")
	if err := p.fs.ParseAll(nil, nil); err != nil || p.fs.Args() == nil {
		t.Errorf("ParseAll(nil) = %v, args %v", err, p.fs.Args())
	}
}

func TestParseAllHandlesErrors(t *testing.T) {
	defer func(old func(int)) { osExit = old }(osExit)
	var exit []int
	osExit = func(c int) { exit = append(exit, c) }
	p := newParseSet(ExitOnError)
	_ = p.fs.ParseAll([]string{"--zz"}, func(*Flag, string) error { return nil })
	if len(exit) != 1 || exit[0] != 2 || !strings.HasSuffix(p.output.String(), "unknown flag: --zz\n") {
		t.Errorf("exit %v output %q", exit, p.output.String())
	}
	p = newParseSet(PanicOnError)
	if r := panics(func() { _ = p.fs.ParseAll([]string{"--zz"}, nil) }); r == nil {
		t.Errorf("no panic")
	}
}

func TestParseCallbackErrorIsFailed(t *testing.T) {
	p := newParseSet(PanicOnError)
	p.fs.Var(&failValue{errBoom}, "f", "")
	r := panics(func() { _ = p.fs.Parse([]string{"--f=1"}) })
	if err, ok := r.(error); !ok || !errors.Is(err, errBoom) || p.usage != 1 {
		t.Errorf("panic %v, usage %d", r, p.usage)
	}
}
