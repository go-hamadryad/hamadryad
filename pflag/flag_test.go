package pflag

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func TestOutputDefaultsToStderr(t *testing.T) {
	recoverTo(t, "Output", func() {
		fs := NewFlagSet("t", ContinueOnError)
		if fs.Output() != os.Stderr {
			t.Errorf("Output() = %v, want os.Stderr", fs.Output())
		}
		fs.SetOutput(io.Discard)
		if fs.Output() != io.Discard {
			t.Errorf("Output() ignores SetOutput")
		}
		fs.SetOutput(nil)
		if fs.Output() != os.Stderr {
			t.Errorf("SetOutput(nil) does not restore stderr")
		}
	})
}

func TestNameInitAndDefaults(t *testing.T) {
	fs := NewFlagSet("x", PanicOnError)
	if fs.Name() != "x" || fs.errorHandling != PanicOnError || fs.ArgsLenAtDash() != -1 || !fs.SortFlags || !fs.interspersed {
		t.Errorf("NewFlagSet = %+v", fs)
	}
	var z FlagSet
	z.Init("y", ExitOnError)
	if z.Name() != "y" || z.errorHandling != ExitOnError || z.ArgsLenAtDash() != -1 {
		t.Errorf("Init = %+v", z)
	}
	if fs.Parsed() {
		t.Errorf("a fresh set is parsed")
	}
	fs.SetInterspersed(false)
	if fs.interspersed {
		t.Errorf("SetInterspersed(false) ignored")
	}
}

func TestVisitOrders(t *testing.T) {
	recoverTo(t, "Visit", func() {
		fs := quiet()
		n := 0
		fs.VisitAll(func(*Flag) { n++ })
		fs.Visit(func(*Flag) { n++ })
		if n != 0 {
			t.Errorf("visited %d flags of an empty set", n)
		}
		fs.Bool("b", false, "")
		fs.Bool("a", false, "")
		fs.Bool("c", false, "")
		_ = fs.Set("c", "true")
		_ = fs.Set("a", "true")
		if g := names(fs, fs.VisitAll); g != "a,b,c" {
			t.Errorf("sorted VisitAll = %s", g)
		}
		if g := names(fs, fs.Visit); g != "a,c" {
			t.Errorf("sorted Visit = %s", g)
		}
		fs.SortFlags = false
		if g := names(fs, fs.VisitAll); g != "b,a,c" {
			t.Errorf("ordered VisitAll = %s", g)
		}
		if g := names(fs, fs.Visit); g != "c,a" {
			t.Errorf("ordered Visit = %s", g)
		}
		// the sorted caches follow the sets as they grow
		fs.SortFlags = true
		fs.Bool("0", false, "")
		_ = fs.Set("b", "true")
		if g := names(fs, fs.VisitAll); g != "0,a,b,c" {
			t.Errorf("sorted VisitAll after growth = %s", g)
		}
		if g := names(fs, fs.Visit); g != "a,b,c" {
			t.Errorf("sorted Visit after growth = %s", g)
		}
	})
}

func TestHasFlags(t *testing.T) {
	fs := quiet()
	if fs.HasFlags() || fs.HasAvailableFlags() {
		t.Errorf("an empty set has flags")
	}
	fs.Bool("a", false, "")
	if !fs.HasFlags() || !fs.HasAvailableFlags() {
		t.Errorf("a visible flag is not there")
	}
	_ = fs.MarkHidden("a")
	if !fs.HasFlags() || fs.HasAvailableFlags() {
		t.Errorf("a hidden flag is available")
	}
	fs.Bool("b", false, "")
	if !fs.HasAvailableFlags() {
		t.Errorf("a visible flag next to a hidden one is not available")
	}
}

func TestLookupSmallAndIndexed(t *testing.T) {
	fs := quiet()
	for i := 0; i < indexThreshold+4; i++ {
		fs.Bool(fmt.Sprintf("f%02d", i), false, "")
		for j := 0; j <= i; j++ {
			name := fmt.Sprintf("f%02d", j)
			if f := fs.Lookup(name); f == nil || f.Name != name {
				t.Fatalf("with %d flags Lookup(%s) = %v", i+1, name, f)
			}
		}
		if fs.Lookup("zz") != nil {
			t.Fatalf("with %d flags Lookup(zz) found a flag", i+1)
		}
		if i+1 > indexThreshold && fs.index == nil {
			t.Fatalf("no index with %d flags", i+1)
		}
		if i+1 <= indexThreshold && fs.index != nil {
			t.Fatalf("an index with %d flags", i+1)
		}
	}
}

func TestLookupNormalized(t *testing.T) {
	fs := quiet()
	fs.SetNormalizeFunc(func(_ *FlagSet, name string) NormalizedName {
		return NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})
	fs.Bool("a_b", false, "")
	if f := fs.Lookup("a-b"); f == nil || f.Name != "a-b" {
		t.Errorf("Lookup(a-b) = %v", f)
	}
	if fs.Lookup("a_b") != fs.Lookup("a-b") {
		t.Errorf("Lookup does not normalize")
	}
}

func TestSetNormalizeFuncRenames(t *testing.T) {
	fs := quiet()
	for i := 0; i < indexThreshold+2; i++ {
		fs.Bool(fmt.Sprintf("a_%d", i), false, "")
	}
	_ = fs.Lookup("a_0") // builds the index under the old names
	_ = fs.Set("a_3", "true")
	_ = names(fs, fs.VisitAll)
	_ = names(fs, fs.Visit)
	fs.SetNormalizeFunc(func(_ *FlagSet, name string) NormalizedName {
		return NormalizedName(strings.ReplaceAll(name, "_", "-"))
	})
	if fs.Lookup("a-3") == nil || fs.Lookup("a_3") == nil {
		t.Errorf("renamed flag not found")
	}
	if g := names(fs, fs.Visit); g != "a-3" {
		t.Errorf("Visit after rename = %s", g)
	}
	if g := names(fs, fs.VisitAll); !strings.HasPrefix(g, "a-0,a-1,a-2,a-3") {
		t.Errorf("VisitAll after rename = %s", g)
	}
	if fs.GetNormalizeFunc() == nil || fs.GetNormalizeFunc()(fs, "x_y") != "x-y" {
		t.Errorf("GetNormalizeFunc lost the function")
	}
	if !fs.Changed("a_3") || fs.Changed("a_2") {
		t.Errorf("Changed after rename")
	}
}

// TestFlagRenamedByAnotherSet: sets share flags, so one that normalizes names
// renames them for all; each set must go on finding them by its own name.
func TestFlagRenamedByAnotherSet(t *testing.T) {
	for _, n := range []int{4, 20, indexThreshold, indexThreshold + 1} {
		a, b := quiet(), quiet()
		for i := range n {
			a.String(fmt.Sprintf("a_%02d", i), "", "")
		}
		b.SetNormalizeFunc(dashes)
		b.AddFlagSet(a)
		if f := a.Lookup("a_01"); f == nil || f.Name != "a-01" || f != b.Lookup("a_01") {
			t.Fatalf("%d flags: Lookup(a_01) = %v", n, f)
		}
		if a.Lookup("a-01") != nil {
			t.Errorf("%d flags: the set answers to another set's name", n)
		}
		if err := a.Parse([]string{"--a_02=x"}); err != nil || !a.Changed("a_02") {
			t.Errorf("%d flags: Parse = %v, changed %v", n, err, a.Changed("a_02"))
		}
		if panics(func() { a.String("a_03", "", "") }) == nil {
			t.Errorf("%d flags: a_03 defined twice", n)
		}
		if p := panics(func() { a.String("a-03", "", "") }); p != nil {
			t.Errorf("%d flags: a-03 refused: %v", n, p)
		}
	}
}

// TestSetNormalizeFuncCollision: the renamed flag takes the name, whichever
// was defined first; the other leaves the sorted visit and the availability.
func TestSetNormalizeFuncCollision(t *testing.T) {
	for _, order := range [][2]string{{"a_b", "a-b"}, {"a-b", "a_b"}} {
		fs := quiet()
		fs.String(order[0], "", "")
		fs.String(order[1], "", "")
		renamed, loser := fs.Lookup("a_b"), fs.Lookup("a-b")
		_ = fs.Set("a_b", "1")
		renamed.Hidden = true
		fs.SetNormalizeFunc(dashes)
		if fs.Lookup("a-b") != renamed {
			t.Errorf("%v: the renamed flag did not take the name", order)
		}
		if g := names(fs, fs.VisitAll); g != "a-b" {
			t.Errorf("%v: sorted VisitAll = %s", order, g)
		}
		if fs.HasAvailableFlags() {
			t.Errorf("%v: a flag no lookup reaches is available", order)
		}
		fs.SetNormalizeFunc(func(_ *FlagSet, name string) NormalizedName {
			return NormalizedName(strings.ReplaceAll(name, "-", "."))
		})
		if fs.Lookup("a.b") != renamed || loser.Name != "a-b" {
			t.Errorf("%v: after a second rename a.b = %v, loser %s", order, fs.Lookup("a.b"), loser.Name)
		}
	}
}

// TestSetNormalizeFuncCollisionThenRename: a flag renamed after a collision
// does not give the name back to the flag that lost it.
func TestSetNormalizeFuncCollisionThenRename(t *testing.T) {
	fs := quiet()
	fs.String("a_b", "", "")
	fs.String("a-b", "", "")
	fs.String("c_d", "", "")
	renamed := fs.Lookup("a_b")
	fs.SetNormalizeFunc(dashes)
	if fs.Lookup("a-b") != renamed {
		t.Errorf("the later rename gave a-b back to the flag that lost it")
	}
	if g := names(fs, fs.VisitAll); g != "a-b,c-d" {
		t.Errorf("sorted VisitAll = %s", g)
	}
}

// TestSetNormalizeFuncKeepsScan: a function that renames nothing builds no map.
func TestSetNormalizeFuncKeepsScan(t *testing.T) {
	fs := quiet()
	fs.String("a-b", "", "")
	fs.SetNormalizeFunc(dashes)
	if fs.index != nil {
		t.Errorf("an index though no flag was renamed")
	}
}

func dashes(_ *FlagSet, name string) NormalizedName {
	return NormalizedName(strings.ReplaceAll(name, "_", "-"))
}

func TestGetNormalizeFuncDefault(t *testing.T) {
	fs := quiet()
	if got := fs.GetNormalizeFunc()(fs, "A_b"); got != "A_b" {
		t.Errorf("default normalize = %q", got)
	}
}

func TestShorthandLookup(t *testing.T) {
	fs, out := capture()
	fs.BoolP("alpha", "a", false, "")
	fs.BoolP("beta", "b", false, "")
	fs.Bool("gamma", false, "")
	if fs.ShorthandLookup("") != nil {
		t.Errorf("ShorthandLookup(\"\") is not nil")
	}
	if f := fs.ShorthandLookup("b"); f == nil || f.Name != "beta" {
		t.Errorf("ShorthandLookup(b) = %v", f)
	}
	if fs.ShorthandLookup("z") != nil {
		t.Errorf("ShorthandLookup(z) found a flag")
	}
	p := panics(func() { fs.ShorthandLookup("ab") })
	want := `can not look up shorthand which is more than one ASCII character: "ab"`
	if p != want || out.String() != want {
		t.Errorf("panic %v, output %q, want %q", p, out.String(), want)
	}
}

func TestGetFlagTypeErrors(t *testing.T) {
	fs := quiet()
	fs.Int("n", 3, "")
	_, err := fs.GetString("nope")
	wantErr(t, "missing", err, `flag "nope" does not exist`)
	var ne *NotExistError
	if !errors.As(err, &ne) || ne.GetSpecifiedName() != "nope" || ne.GetSpecifiedShortnames() != "" {
		t.Errorf("missing flag error = %#v", err)
	}
	_, err = fs.GetString("n")
	wantErr(t, "wrong type", err, "trying to get string value of flag of type int")
	if v, err := fs.GetInt("n"); v != 3 || err != nil {
		t.Errorf("GetInt = %d, %v", v, err)
	}
}

func TestMarks(t *testing.T) {
	fs := quiet()
	fs.BoolP("a", "x", false, "")
	for name, err := range map[string]error{
		"MarkDeprecated":          fs.MarkDeprecated("nope", "msg"),
		"MarkShorthandDeprecated": fs.MarkShorthandDeprecated("nope", "msg"),
		"MarkHidden":              fs.MarkHidden("nope"),
	} {
		wantErr(t, name, err, `flag "nope" does not exist`)
	}
	wantErr(t, "empty deprecation", fs.MarkDeprecated("a", ""), `deprecated message for flag "a" must be set`)
	wantErr(t, "empty shorthand deprecation", fs.MarkShorthandDeprecated("a", ""), `deprecated message for flag "a" must be set`)
	if f := fs.Lookup("a"); f.Deprecated != "" || f.Hidden || f.ShorthandDeprecated != "" {
		t.Errorf("a refused mark changed the flag: %+v", f)
	}
	if err := fs.MarkDeprecated("a", "use b"); err != nil {
		t.Errorf("MarkDeprecated = %v", err)
	}
	if f := fs.Lookup("a"); f.Deprecated != "use b" || !f.Hidden || f.ShorthandDeprecated != "" {
		t.Errorf("MarkDeprecated flag = %+v", f)
	}
	if err := fs.MarkShorthandDeprecated("a", "use -y"); err != nil {
		t.Errorf("MarkShorthandDeprecated = %v", err)
	}
	if f := fs.Lookup("a"); f.ShorthandDeprecated != "use -y" {
		t.Errorf("MarkShorthandDeprecated flag = %+v", f)
	}
	fs.Bool("h", false, "")
	if err := fs.MarkHidden("h"); err != nil || !fs.Lookup("h").Hidden {
		t.Errorf("MarkHidden = %v, %+v", err, fs.Lookup("h"))
	}
}

func TestSet(t *testing.T) {
	fs, out := capture()
	n := fs.IntP("num", "n", 0, "")
	fs.Bool("b", false, "")
	fs.Var(&failValue{errBoom}, "f", "")
	_ = fs.MarkDeprecated("b", "use c")

	err := fs.Set("nope", "1")
	wantErr(t, "Set missing", err, "no such flag -nope")
	var ne *NotExistError
	if !errors.As(err, &ne) {
		t.Errorf("Set missing: %T", err)
	}

	err = fs.Set("num", "x")
	wantErr(t, "Set invalid", err, `invalid argument "x" for "-n, --num" flag: must be an integer`)
	var iv *InvalidValueError
	if !errors.As(err, &iv) || iv.GetFlag() != fs.Lookup("num") || iv.GetValue() != "x" {
		t.Errorf("Set invalid: %#v", err)
	}
	if fs.Changed("num") || fs.NFlag() != 0 {
		t.Errorf("a refused value marked the flag changed")
	}
	err = fs.Set("f", "x")
	if !errors.Is(err, errBoom) {
		t.Errorf("Set does not unwrap to the cause: %v", err)
	}
	wantErr(t, "Set invalid long only", err, `invalid argument "x" for "--f" flag: boom`)

	if err := fs.Set("num", "5"); err != nil || *n != 5 || !fs.Changed("num") || fs.NFlag() != 1 {
		t.Errorf("Set num = %v, %d, %d", err, *n, fs.NFlag())
	}
	if err := fs.Set("num", "6"); err != nil || *n != 6 || fs.NFlag() != 1 {
		t.Errorf("second Set num = %v, %d, %d", err, *n, fs.NFlag())
	}
	if out.Len() != 0 {
		t.Errorf("a plain Set wrote %q", out.String())
	}
	if err := fs.Set("b", "true"); err != nil {
		t.Errorf("Set b = %v", err)
	}
	if out.String() != "Flag --b has been deprecated, use c\n" {
		t.Errorf("deprecation message = %q", out.String())
	}
}

func TestSetKeepsEachFlagOnceInOrder(t *testing.T) {
	fs := quiet()
	fs.Bool("a", false, "")
	fs.Bool("b", false, "")
	fs.SortFlags = false
	_ = fs.Set("b", "true")
	fs.Lookup("b").Changed = false // someone resets it by hand
	_ = fs.Set("b", "true")
	_ = fs.Set("a", "true")
	if fs.NFlag() != 2 || names(fs, fs.Visit) != "b,a" {
		t.Errorf("NFlag = %d, Visit = %s", fs.NFlag(), names(fs, fs.Visit))
	}
}

func TestSetAnnotation(t *testing.T) {
	fs := quiet()
	fs.Bool("a", false, "")
	wantErr(t, "missing", fs.SetAnnotation("nope", "k", nil), "no such flag -nope")
	if err := fs.SetAnnotation("a", "k", []string{"v"}); err != nil {
		t.Fatal(err)
	}
	if err := fs.SetAnnotation("a", "k2", []string{"w"}); err != nil {
		t.Fatal(err)
	}
	a := fs.Lookup("a").Annotations
	if len(a) != 2 || a["k"][0] != "v" || a["k2"][0] != "w" {
		t.Errorf("Annotations = %v", a)
	}
	_ = fs.SetAnnotation("a", "k", []string{"z"})
	if fs.Lookup("a").Annotations["k"][0] != "z" {
		t.Errorf("SetAnnotation does not replace")
	}
}

func TestChanged(t *testing.T) {
	fs := quiet()
	fs.Bool("a", false, "")
	if fs.Changed("a") || fs.Changed("nope") {
		t.Errorf("Changed before any Set")
	}
	_ = fs.Set("a", "true")
	if !fs.Changed("a") || fs.Changed("nope") {
		t.Errorf("Changed after Set")
	}
}

func TestAddFlagPanics(t *testing.T) {
	fs, out := capture()
	fs.BoolP("a", "x", false, "")

	p := panics(func() { fs.Bool("a", false, "") })
	if p != "t flag redefined: a" || out.String() != "t flag redefined: a\n" {
		t.Errorf("redefined: panic %v, output %q", p, out.String())
	}
	out.Reset()

	p = panics(func() { fs.BoolP("c", "xy", false, "") })
	want := `"xy" shorthand is more than one ASCII character`
	if p != want || out.String() != want {
		t.Errorf("long shorthand: panic %v, output %q", p, out.String())
	}
	out.Reset()

	p = panics(func() { fs.BoolP("d", "x", false, "") })
	want = `unable to redefine 'x' shorthand in "t" flagset: it's already used for "a" flag`
	if p != want || out.String() != want {
		t.Errorf("shorthand reuse: panic %v, output %q", p, out.String())
	}
}

func TestAddFlagNormalizesAndDetectsBoolean(t *testing.T) {
	fs := quiet()
	fs.SetNormalizeFunc(func(_ *FlagSet, name string) NormalizedName { return NormalizedName(strings.ToLower(name)) })
	fs.Var(&boolishValue{}, "AbC", "")
	fs.Var(&notBoolValue{}, "dEf", "")
	fs.Var(&plainValue{}, "ghi", "")
	if f := fs.Lookup("abc"); f == nil || f.Name != "abc" || f.NoOptDefVal != "true" {
		t.Errorf("custom bool flag = %+v", f)
	}
	if f := fs.Lookup("def"); f.NoOptDefVal != "" {
		t.Errorf("IsBoolFlag()==false flag got NoOptDefVal %q", f.NoOptDefVal)
	}
	if f := fs.Lookup("ghi"); f.NoOptDefVal != "" {
		t.Errorf("plain flag got NoOptDefVal %q", f.NoOptDefVal)
	}
	fl := &Flag{Name: "x", Value: &boolishValue{}, NoOptDefVal: "maybe"}
	fs.AddFlag(fl)
	if fl.NoOptDefVal != "maybe" {
		t.Errorf("AddFlag overwrote NoOptDefVal: %q", fl.NoOptDefVal)
	}
}

func TestVarPFRecordsDefault(t *testing.T) {
	fs := quiet()
	v := &plainValue{s: "dflt"}
	f := fs.VarPF(v, "p", "q", "usage")
	if f.Name != "p" || f.Shorthand != "q" || f.Usage != "usage" || f.Value != v || f.DefValue != "dflt" {
		t.Errorf("VarPF = %+v", f)
	}
	_ = fs.Set("p", "other")
	if f.DefValue != "dflt" {
		t.Errorf("DefValue follows the value: %q", f.DefValue)
	}
}

func TestAddFlagSet(t *testing.T) {
	a, b := quiet(), quiet()
	a.Bool("x", false, "from a")
	b.Bool("x", true, "from b")
	b.Bool("y", false, "")
	a.AddFlagSet(nil)
	a.AddFlagSet(b)
	if a.Lookup("x").Usage != "from a" || a.Lookup("y") != b.Lookup("y") {
		t.Errorf("AddFlagSet: x = %+v", a.Lookup("x"))
	}
}

func TestArgAccessors(t *testing.T) {
	fs := quiet()
	fs.Bool("v", false, "")
	if err := fs.Parse([]string{"one", "--v", "two"}); err != nil {
		t.Fatal(err)
	}
	if fs.NArg() != 2 || fs.Arg(0) != "one" || fs.Arg(1) != "two" || fs.Arg(2) != "" || fs.Arg(-1) != "" {
		t.Errorf("Arg: %q %q %q %q, NArg %d", fs.Arg(-1), fs.Arg(0), fs.Arg(1), fs.Arg(2), fs.NArg())
	}
	wantStrings(t, "Args", fs.Args(), "one", "two")
}
