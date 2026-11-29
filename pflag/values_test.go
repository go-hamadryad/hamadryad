package pflag

import (
	"testing"
	"time"
)

func TestBoolFlag(t *testing.T) {
	fs := quiet()
	p := fs.BoolP("b", "x", true, "")
	var v bool
	fs.BoolVar(&v, "c", false, "")
	f := fs.Lookup("b")
	if !*p || f.DefValue != "true" || f.NoOptDefVal != "true" || f.Value.Type() != "bool" || fs.Lookup("c").NoOptDefVal != "true" {
		t.Errorf("bool flag = %+v, value %v", f, *p)
	}
	for in, want := range map[string]bool{"1": true, "t": true, "T": true, "TRUE": true, "true": true, "True": true, "0": false, "f": false, "F": false, "FALSE": false, "false": false, "False": false} {
		if err := f.Value.Set(in); err != nil || *p != want || f.Value.String() != map[bool]string{true: "true", false: "false"}[want] {
			t.Errorf("Set(%q) = %v, value %v", in, err, *p)
		}
	}
	wantErr(t, "bad bool", f.Value.Set("yes"), "must be true or false")
	if !f.Value.(boolFlag).IsBoolFlag() {
		t.Errorf("IsBoolFlag false")
	}
	_ = fs.Set("b", "false")
	if got, err := fs.GetBool("b"); err != nil || got {
		t.Errorf("GetBool = %v, %v", got, err)
	}
	_ = fs.Set("b", "true")
	if got, err := fs.GetBool("b"); err != nil || !got {
		t.Errorf("GetBool after Set = %v, %v", got, err)
	}
	if _, err := fs.GetBool("nope"); err == nil {
		t.Errorf("GetBool of a missing flag succeeded")
	}
	fs.Int("i", 0, "")
	if got, err := fs.GetBool("i"); err == nil || got {
		t.Errorf("GetBool of an int = %v, %v", got, err)
	}
	// a Value that lies about its text must not parse
	fs.Var(&typeNamed{plainValue{s: "maybe"}, "bool"}, "liar", "")
	if _, err := fs.GetBool("liar"); err == nil {
		t.Errorf("GetBool of unparsable text succeeded")
	}
}

func TestBoolFuncFlag(t *testing.T) {
	fs := quiet()
	var got []string
	fs.BoolFuncP("bf", "x", "usage", func(s string) error { got = append(got, s); return nil })
	fs.BoolFunc("bg", "usage", func(string) error { return errBoom })
	f := fs.Lookup("bf")
	if f.NoOptDefVal != "true" || f.DefValue != "" || f.Value.Type() != "boolfunc" || f.Shorthand != "x" {
		t.Errorf("boolfunc flag = %+v", f)
	}
	if err := fs.Parse([]string{"--bf", "-x", "--bf=false"}); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "calls", got, "true", "true", "false")
	err := fs.Parse([]string{"--bg"})
	wantErr(t, "failing callback", err, `invalid argument "true" for "--bg" flag: boom`)
}

func TestFuncFlag(t *testing.T) {
	fs := quiet()
	var got []string
	fs.FuncP("f", "x", "usage", func(s string) error { got = append(got, s); return nil })
	fs.Func("g", "usage", func(string) error { return errBoom })
	f := fs.Lookup("f")
	if f.NoOptDefVal != "" || f.DefValue != "" || f.Value.Type() != "func" || f.Shorthand != "x" || f.Value.String() != "" {
		t.Errorf("func flag = %+v", f)
	}
	if err := fs.Parse([]string{"--f=1", "-x", "2", "--f", "3"}); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "calls", got, "1", "2", "3")
	wantErr(t, "missing arg", fs.Parse([]string{"--f"}), "flag needs an argument: --f")
	wantErr(t, "failing callback", fs.Parse([]string{"--g=v"}), `invalid argument "v" for "--g" flag: boom`)
}

func TestStringFlag(t *testing.T) {
	fs := quiet()
	p := fs.StringP("s", "x", "dflt", "")
	var v string
	fs.StringVar(&v, "t", "tt", "")
	fs.StringVarP(&v, "u", "u", "uu", "")
	if v != "uu" || *p != "dflt" || fs.Lookup("s").DefValue != "dflt" || fs.Lookup("s").Shorthand != "x" || fs.Lookup("s").Shorthand == "" || fs.Lookup("t").Shorthand != "" {
		t.Errorf("string flags: %q %q %+v", v, *p, fs.Lookup("s"))
	}
	if q := fs.String("w", "ww", ""); *q != "ww" {
		t.Errorf("String = %q", *q)
	}
	if err := fs.Parse([]string{"--s=a b"}); err != nil || *p != "a b" {
		t.Errorf("Parse = %v, %q", err, *p)
	}
	if got, err := fs.GetString("s"); err != nil || got != "a b" {
		t.Errorf("GetString = %q, %v", got, err)
	}
	if fs.Lookup("s").Value.Type() != "string" {
		t.Errorf("Type")
	}
}

func TestIntFlag(t *testing.T) {
	fs := quiet()
	p := fs.IntP("n", "x", 7, "")
	var v int
	fs.IntVar(&v, "m", 8, "")
	var w int
	fs.IntVarP(&w, "o", "o", 9, "")
	q := fs.Int("q", 10, "")
	if *p != 7 || v != 8 || w != 9 || *q != 10 || fs.Lookup("n").DefValue != "7" || fs.Lookup("n").Shorthand != "x" || fs.Lookup("m").Shorthand != "" || fs.Lookup("o").Shorthand != "o" {
		t.Errorf("int flags: %d %d %d %d", *p, v, w, *q)
	}
	f := fs.Lookup("n")
	for in, want := range map[string]int{"12": 12, "-3": -3, "0x1F": 31, "0o17": 15, "017": 15, "0b11": 3, "1_000": 1000} {
		if err := f.Value.Set(in); err != nil || *p != want || f.Value.String() != itoa(want) {
			t.Errorf("Set(%q) = %v, value %d", in, err, *p)
		}
	}
	for _, in := range []string{"", "x", "1.5", "99999999999999999999"} {
		wantErr(t, "Set "+in, f.Value.Set(in), "must be an integer")
	}
	if f.Value.Type() != "int" || f.NoOptDefVal != "" {
		t.Errorf("int flag = %+v", f)
	}
	_ = fs.Set("n", "42")
	if got, err := fs.GetInt("n"); err != nil || got != 42 {
		t.Errorf("GetInt = %d, %v", got, err)
	}
	if _, err := fs.GetInt("nope"); err == nil {
		t.Errorf("GetInt of a missing flag succeeded")
	}
	fs.String("s", "", "")
	if _, err := fs.GetInt("s"); err == nil {
		t.Errorf("GetInt of a string succeeded")
	}
	fs.Var(&typeNamed{plainValue{s: "x"}, "int"}, "liar", "")
	if _, err := fs.GetInt("liar"); err == nil {
		t.Errorf("GetInt of unparsable text succeeded")
	}
}

func itoa(i int) string {
	n := i
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func TestCountFlag(t *testing.T) {
	fs := quiet()
	p := fs.CountP("v", "x", "")
	var v int
	fs.CountVar(&v, "w", "")
	var u int
	fs.CountVarP(&u, "u", "u", "")
	q := fs.Count("q", "")
	f := fs.Lookup("v")
	if f.NoOptDefVal != "+1" || f.DefValue != "0" || f.Value.Type() != "count" || f.Shorthand != "x" || fs.Lookup("w").NoOptDefVal != "+1" || fs.Lookup("w").Shorthand != "" || fs.Lookup("u").Shorthand != "u" || fs.Lookup("q").Shorthand != "" {
		t.Errorf("count flag = %+v", f)
	}
	if err := fs.Parse([]string{"-xx", "--v", "--v=10", "--v", "-x"}); err != nil {
		t.Fatal(err)
	}
	if *p != 12 || v != 0 || *q != 0 {
		t.Errorf("count = %d", *p)
	}
	if got, err := fs.GetCount("v"); err != nil || got != 12 {
		t.Errorf("GetCount = %d, %v", got, err)
	}
	if err := f.Value.Set("x"); err == nil {
		t.Errorf("Set(x) succeeded")
	}
	if err := f.Value.Set("3"); err != nil || *p != 3 || f.Value.String() != "3" {
		t.Errorf("Set(3) = %v, %d", err, *p)
	}
	if err := f.Value.Set("+1"); err != nil || *p != 4 {
		t.Errorf("Set(+1) = %v, %d", err, *p)
	}
	if _, err := fs.GetCount("nope"); err == nil {
		t.Errorf("GetCount of a missing flag succeeded")
	}
	fs.Int("i", 0, "")
	if _, err := fs.GetCount("i"); err == nil {
		t.Errorf("GetCount of an int succeeded")
	}
	fs.Var(&typeNamed{plainValue{s: "x"}, "count"}, "liar", "")
	if _, err := fs.GetCount("liar"); err == nil {
		t.Errorf("GetCount of unparsable text succeeded")
	}
}

func TestDurationFlag(t *testing.T) {
	fs := quiet()
	p := fs.DurationP("d", "x", time.Second, "")
	var v time.Duration
	fs.DurationVar(&v, "e", 2*time.Minute, "")
	var w time.Duration
	fs.DurationVarP(&w, "f", "f", 3*time.Hour, "")
	q := fs.Duration("q", 0, "")
	f := fs.Lookup("d")
	if *p != time.Second || v != 2*time.Minute || w != 3*time.Hour || *q != 0 || f.DefValue != "1s" || f.Shorthand != "x" || f.Value.Type() != "duration" || fs.Lookup("e").Shorthand != "" || fs.Lookup("f").Shorthand != "f" || fs.Lookup("q").Shorthand != "" {
		t.Errorf("duration flags: %v %v %v %v %+v", *p, v, w, *q, f)
	}
	if err := fs.Parse([]string{"--d=1h30m"}); err != nil || *p != 90*time.Minute || f.Value.String() != "1h30m0s" {
		t.Errorf("Parse = %v, %v", err, *p)
	}
	wantErr(t, "bad duration", f.Value.Set("5"), `must be a duration like "30s" or "5m"`)
	if got, err := fs.GetDuration("d"); err != nil || got != 90*time.Minute {
		t.Errorf("GetDuration = %v, %v", got, err)
	}
	if _, err := fs.GetDuration("nope"); err == nil {
		t.Errorf("GetDuration of a missing flag succeeded")
	}
	fs.Int("i", 0, "")
	if _, err := fs.GetDuration("i"); err == nil {
		t.Errorf("GetDuration of an int succeeded")
	}
	fs.Var(&typeNamed{plainValue{s: "x"}, "duration"}, "liar", "")
	if _, err := fs.GetDuration("liar"); err == nil {
		t.Errorf("GetDuration of unparsable text succeeded")
	}
}

func TestStringSliceFlag(t *testing.T) {
	fs := quiet()
	p := fs.StringSliceP("ss", "x", []string{"a", "b"}, "")
	var v []string
	fs.StringSliceVar(&v, "tt", []string{"c"}, "")
	var w []string
	fs.StringSliceVarP(&w, "uu", "u", nil, "")
	q := fs.StringSlice("qq", nil, "")
	f := fs.Lookup("ss")
	if f.DefValue != "[a,b]" || f.Value.Type() != "stringSlice" || f.Shorthand != "x" || len(v) != 1 || fs.Lookup("tt").Shorthand != "" || fs.Lookup("uu").Shorthand != "u" || fs.Lookup("qq").Shorthand != "" || fs.Lookup("uu").DefValue != "[]" || len(*q) != 0 {
		t.Errorf("flag = %+v", f)
	}
	if err := fs.Parse([]string{"--ss=x,y", "--ss", `"p,q",r`, "-x", ""}); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "value", *p, "x", "y", "p,q", "r")
	if f.Value.String() != `[x,y,"p,q",r]` {
		t.Errorf("String = %s", f.Value.String())
	}
	sv := f.Value.(SliceValue)
	wantStrings(t, "GetSlice", sv.GetSlice(), "x", "y", "p,q", "r")
	if err := sv.Append("z"); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "Append", *p, "x", "y", "p,q", "r", "z")
	if err := sv.Replace([]string{"only"}); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "Replace", *p, "only")
	wantErr(t, "bad csv", f.Value.Set(`"unterminated`), `parse error on line 1, column 14: extraneous or missing " in quoted-field`)
	got, err := fs.GetStringSlice("ss")
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "GetStringSlice", got, "only")
	_ = sv.Replace(nil)
	got, err = fs.GetStringSlice("ss")
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("GetStringSlice of empty = %#v, %v", got, err)
	}
	got, err = fs.GetStringSlice("nope")
	if err == nil || got == nil || len(got) != 0 {
		t.Errorf("GetStringSlice of a missing flag = %#v, %v", got, err)
	}
	fs.Int("i", 0, "")
	if _, err = fs.GetStringSlice("i"); err == nil {
		t.Errorf("GetStringSlice of an int succeeded")
	}
}

func TestStringSliceReplacesThenAppends(t *testing.T) {
	var s []string
	v := newStringSliceValue([]string{"d"}, &s)
	_ = v.Set("a,b")
	wantStrings(t, "first Set replaces the default", s, "a", "b")
	_ = v.Set("c")
	wantStrings(t, "second Set appends", s, "a", "b", "c")
	_ = v.Set("")
	wantStrings(t, "empty Set appends nothing", s, "a", "b", "c")
}

func TestStringArrayFlag(t *testing.T) {
	fs := quiet()
	p := fs.StringArrayP("sa", "x", []string{"a"}, "")
	var v []string
	fs.StringArrayVar(&v, "tt", nil, "")
	var w []string
	fs.StringArrayVarP(&w, "uu", "u", nil, "")
	q := fs.StringArray("qq", nil, "")
	f := fs.Lookup("sa")
	if f.DefValue != "[a]" || f.Value.Type() != "stringArray" || f.Shorthand != "x" || fs.Lookup("tt").Shorthand != "" || fs.Lookup("uu").Shorthand != "u" || fs.Lookup("qq").Shorthand != "" || len(*q) != 0 {
		t.Errorf("flag = %+v", f)
	}
	if err := fs.Parse([]string{"--sa=x,y", "--sa", "z", "-x", ""}); err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "value", *p, "x,y", "z", "")
	if f.Value.String() != `["x,y",z,]` {
		t.Errorf("String = %s", f.Value.String())
	}
	sv := f.Value.(SliceValue)
	got := sv.GetSlice()
	wantStrings(t, "GetSlice", got, "x,y", "z", "")
	got[0] = "mutated"
	if (*p)[0] != "x,y" {
		t.Errorf("GetSlice shares storage")
	}
	repl := []string{"r"}
	_ = sv.Replace(repl)
	repl[0] = "mutated"
	wantStrings(t, "Replace", *p, "r")
	_ = sv.Append("s")
	wantStrings(t, "Append", *p, "r", "s")
	got2, err := fs.GetStringArray("sa")
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "GetStringArray", got2, "r", "s")
	_ = sv.Replace(nil)
	got2, err = fs.GetStringArray("sa")
	if err != nil || got2 == nil || len(got2) != 0 {
		t.Errorf("GetStringArray of empty = %#v, %v", got2, err)
	}
	got2, err = fs.GetStringArray("nope")
	if err == nil || got2 == nil || len(got2) != 0 {
		t.Errorf("GetStringArray of a missing flag = %#v, %v", got2, err)
	}
	fs.Int("i", 0, "")
	if _, err = fs.GetStringArray("i"); err == nil {
		t.Errorf("GetStringArray of an int succeeded")
	}
}

func TestStringArrayReplacesDefaultThenAppends(t *testing.T) {
	var s []string
	v := newStringArrayValue([]string{"d"}, &s)
	_ = v.Set("a")
	wantStrings(t, "first Set replaces the default", s, "a")
	_ = v.Set("b")
	wantStrings(t, "second Set appends", s, "a", "b")
}

func TestCSVHelpers(t *testing.T) {
	got, err := readAsCSV("")
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("readAsCSV(\"\") = %#v, %v", got, err)
	}
	got, err = readAsCSV(`a,"b,c",d`)
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "readAsCSV", got, "a", "b,c", "d")
	if s, err := writeAsCSV([]string{"a", "b,c", `d"e`}); err != nil || s != `a,"b,c","d""e"` {
		t.Errorf("writeAsCSV = %q, %v", s, err)
	}
	got, err = sliceFromString("[]")
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("sliceFromString([]) = %#v, %v", got, err)
	}
	got, err = sliceFromString("[a,b]")
	wantStrings(t, "sliceFromString", got, "a", "b")
	if err != nil {
		t.Error(err)
	}
}
