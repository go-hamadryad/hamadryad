package flagtypes_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
	"github.com/go-hamadryad/hamadryad/pflag"
)

const testUUID = "0fc63daf-8483-4772-8e79-3d69d8477de4"

var testUUIDBytes = PartUUID{0x0f, 0xc6, 0x3d, 0xaf, 0x84, 0x83, 0x47, 0x72, 0x8e, 0x79, 0x3d, 0x69, 0xd8, 0x47, 0x7d, 0xe4}

func newPart() (*PartRef, *flagtypes.Union[PartRef]) {
	var p PartRef
	return &p, flagtypes.NewUnion[PartRef](&p, PartIndex(0), partForms, "", "0")
}

func TestUnionSetTable(t *testing.T) {
	long := strings.Repeat("é", 36)
	cases := []struct {
		arg   string
		want  PartRef
		which int
	}{
		{"1", PartIndex(1), 1},
		{"007", PartIndex(7), 1},
		{testUUID, testUUIDBytes, 0},
		{strings.ToUpper(testUUID), testUUIDBytes, 0},
		{"rootfs", PartName("rootfs"), 2},
		{"name:1", PartName("1"), 2}, // the GPT name that looks like an index
		{"index:1", PartIndex(1), 1}, // explicit, same as bare
		{"name:" + testUUID, PartName(testUUID), 2},
		{"uuid:" + testUUID, testUUIDBytes, 0},
		{"name:name:x", PartName("name:x"), 2}, // the prefix is removed once
		{long, PartName(long), 2},
		{"\U0001F600" + strings.Repeat("a", 34), PartName("\U0001F600" + strings.Repeat("a", 34)), 2}, // 2+34 units
		{"12345678-1234-1234-1234-12345678901", PartName("12345678-1234-1234-1234-12345678901"), 2},   // 35 bytes: not the uuid shape
	}
	for _, c := range cases {
		p, u := newPart()
		if err := u.Set(c.arg); err != nil {
			t.Errorf("Set(%q): %v", c.arg, err)
			continue
		}
		if !reflect.DeepEqual(*p, c.want) || !reflect.DeepEqual(u.Get(), c.want) {
			t.Errorf("Set(%q) = %#v, want %#v", c.arg, *p, c.want)
		}
		if u.Which() != c.which || u.Form() != &partForms[c.which] {
			t.Errorf("Set(%q): Which = %d", c.arg, u.Which())
		}
		if u.String() != c.arg {
			t.Errorf("String = %q, want the argument as given", u.String())
		}
	}
}

// A form that recognises its shape but finds it invalid refuses; the argument
// never falls through to a looser form.
func TestUnionRefusalDoesNotFallThrough(t *testing.T) {
	big := "99999999999999999999"
	cases := []struct {
		arg  string
		form string
		msg  string
	}{
		{big, "index", "index: index out of range"},
		{"2147483648", "index", "index: index out of range"},
		{"0fc63daf-8483-4772-8e79-3d69d8477deZ", "uuid", "uuid: not a hex digit"},
		{"name:", "name", "name: a GPT name is 1 to 36 UTF-16 units"},
		{strings.Repeat("a", 37), "name", "name: a GPT name is 1 to 36 UTF-16 units"},
		{"\U0001F600" + strings.Repeat("a", 35), "name", "name: a GPT name is 1 to 36 UTF-16 units"},
		{"", "name", "name: a GPT name is 1 to 36 UTF-16 units"},
		{"index:x", "index", `index: invalid value "x"`}, // a prefixed form that skips refuses
		{"index:abc", "index", `index: invalid value "abc"`},
		{"uuid:rootfs", "uuid", `uuid: invalid value "rootfs"`},
		{"uuid:ESP", "uuid", `uuid: invalid value "ESP"`},
		{"index:" + big, "index", "index: index out of range"},
	}
	for _, c := range cases {
		p, u := newPart()
		if err := u.Set("rootfs"); err != nil {
			t.Fatal(err)
		}
		err := u.Set(c.arg)
		if err == nil {
			t.Errorf("Set(%q) accepted as %#v", c.arg, *p)
			continue
		}
		if err.Error() != c.msg {
			t.Errorf("Set(%q) error %q, want %q", c.arg, err.Error(), c.msg)
		}
		if errors.Is(err, flagtypes.Skip) || strings.Contains(err.Error(), "not this form") {
			t.Errorf("Set(%q): the Skip sentinel leaked: %v", c.arg, err)
		}
		var fe *flagtypes.FormError
		if !errors.As(err, &fe) || fe.Form != c.form || fe.Arg != c.arg {
			t.Errorf("Set(%q): FormError = %+v", c.arg, fe)
		}
		// Atomic: value, Which and String keep the previous accepted state.
		if !reflect.DeepEqual(*p, PartName("rootfs")) || u.Which() != 2 || u.String() != "rootfs" {
			t.Errorf("Set(%q) changed the state: %#v %d %q", c.arg, *p, u.Which(), u.String())
		}
	}
}

func TestUnionFormErrorUnwrapsToParseError(t *testing.T) {
	boom := errors.New("boom")
	var v int
	u := flagtypes.NewUnion(&v, 0, []flagtypes.Form[int]{
		{Name: "f", Parse: func(string) (int, error) { return 0, boom }},
	}, "", "")
	err := u.Set("x")
	if !errors.Is(err, boom) || errors.Unwrap(err) != boom {
		t.Fatalf("Unwrap = %v", errors.Unwrap(err))
	}
}

// Only a bare Skip means "not my form". A wrapped one is a refusal that never
// leaks the sentinel text and never reaches a catch-all form behind it.
func TestUnionSkipBareAndWrapped(t *testing.T) {
	wrapped := fmt.Errorf("while parsing: %w", flagtypes.Skip)
	flattened := fmt.Errorf("while parsing: %v", flagtypes.Skip) // %v drops the sentinel
	form := func(name, prefix string, err error, ok bool) flagtypes.Form[int] {
		return flagtypes.Form[int]{Name: name, Prefix: prefix, Parse: func(string) (int, error) {
			if ok {
				return 1, nil
			}
			return 0, err
		}}
	}
	// Bare: falls through to the catch-all; prefixed, it is a refusal.
	var v int
	u := flagtypes.NewUnion(&v, 0, []flagtypes.Form[int]{
		form("a", "a:", flagtypes.Skip, false), form("b", "", nil, true),
	}, "", "")
	if err := u.Set("x"); err != nil || u.Which() != 1 {
		t.Errorf("bare skip must fall through: %v %d", err, u.Which())
	}
	if err := u.Set("a:x"); err == nil || err.Error() != `a: invalid value "x"` || errors.Is(err, flagtypes.Skip) {
		t.Errorf("bare prefixed skip: %v", err)
	}
	only := flagtypes.NewUnion(&v, 0, []flagtypes.Form[int]{form("a", "", flagtypes.Skip, false)}, "", "")
	var fe *flagtypes.FormError
	if err := only.Set("x"); !errors.As(err, &fe) || fe.Form != "" || err.Error() != "must be one of a" {
		t.Errorf("every form skipped: %v", err)
	}
	// Wrapped: a refusal, with a catch-all behind it that must NOT be reached,
	// and without the sentinel text, by the scan and by the prefix.
	w := flagtypes.NewUnion(&v, 7, []flagtypes.Form[int]{
		form("a", "a:", wrapped, false), form("b", "", nil, true),
	}, "", "")
	for _, arg := range []string{"x", "a:x"} {
		err := w.Set(arg)
		if err == nil || err.Error() != `a: invalid value "x"` || errors.Is(err, flagtypes.Skip) || strings.Contains(err.Error(), string(flagtypes.Skip)) || w.Which() != -1 || v != 7 {
			t.Errorf("wrapped Set(%q): %v (which %d, v %d)", arg, err, w.Which(), v)
		}
	}
	// A wrapper that flattens the sentinel to text is an ordinary refusal.
	fl := flagtypes.NewUnion(&v, 0, []flagtypes.Form[int]{form("a", "", flattened, false)}, "", "")
	if err := fl.Set("x"); err == nil || errors.Is(err, flagtypes.Skip) || err.Error() != "a: "+flattened.Error() {
		t.Errorf("flattened: %v", err)
	}
}

func TestUnionEverythingSkipped(t *testing.T) {
	var s Size
	u := flagtypes.NewUnion(&s, Size{Auto: true}, sizeForms, "", "auto")
	err := u.Set("12k")
	if err == nil || err.Error() != "must be one of auto, bytes" {
		t.Fatalf("err = %v", err)
	}
	var fe *flagtypes.FormError
	if !errors.As(err, &fe) || fe.Form != "" || fe.Err != nil || !reflect.DeepEqual(fe.Allowed, []string{"auto", "bytes"}) {
		t.Fatalf("FormError = %+v", fe)
	}
	if err := u.Set("auto"); err != nil || !s.Auto || u.Which() != 0 {
		t.Fatalf("auto: %v %+v", err, s)
	}
	if err := u.Set("4096"); err != nil || s != (Size{Bytes: 4096}) || u.Which() != 1 || u.String() != "4096" {
		t.Fatalf("bytes: %v %+v", err, s)
	}
	// bytes recognises digits, so an overflow refuses and never reads as "auto".
	if err := u.Set("99999999999999999999999"); err == nil || err.Error() != "bytes: out of range" || s.Bytes != 4096 {
		t.Fatalf("overflow: %v %+v", err, s)
	}
}

func TestUnionDefaultState(t *testing.T) {
	var s Size
	u := flagtypes.NewUnion(&s, Size{Auto: true}, sizeForms, "", "auto")
	if !s.Auto || u.String() != "auto" || u.Which() != -1 || u.Form() != nil {
		t.Fatalf("default: %+v %q %d", s, u.String(), u.Which())
	}
	// A refusal before any Set keeps the default state.
	if err := u.Set("1k"); err == nil || u.Which() != -1 || u.String() != "auto" || !s.Auto {
		t.Fatalf("refusal: %v", err)
	}
}

func TestUnionType(t *testing.T) {
	_, u := newPart()
	if u.Type() != "uuid|index|name" {
		t.Fatalf("Type = %q", u.Type())
	}
	var s Size
	if got := flagtypes.NewUnion(&s, Size{}, sizeForms, "", "").Type(); got != "auto|bytes" {
		t.Fatalf("Type = %q", got)
	}
	if got := flagtypes.NewUnion(&s, Size{}, sizeForms, "size", "").Type(); got != "size" {
		t.Fatalf("Type = %q", got)
	}
}

func TestUnionNilPointerPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("no panic")
		}
	}()
	flagtypes.NewUnion[Size](nil, Size{}, sizeForms, "", "")
}

func TestUnionValidate(t *testing.T) {
	parse := func(string) (int, error) { return 0, nil }
	f := func(name, prefix string, p func(string) (int, error)) flagtypes.Form[int] {
		return flagtypes.Form[int]{Name: name, Prefix: prefix, Parse: p}
	}
	cases := []struct {
		name  string
		forms []flagtypes.Form[int]
		want  string
	}{
		{"good", []flagtypes.Form[int]{f("a", "a:", parse), f("b", "b:", parse), f("c", "", parse)}, ""},
		{"no form", nil, "no form"},
		{"no name", []flagtypes.Form[int]{f("a", "", parse), f("", "", parse)}, "a form has no name"},
		{"no parse", []flagtypes.Form[int]{f("a", "", nil)}, "form a has no Parse"},
		{"repeated name", []flagtypes.Form[int]{f("a", "", parse), f("a", "", parse)}, "form name a is repeated"},
		{"unreachable prefix", []flagtypes.Form[int]{f("a", "n:", parse), f("b", "n:x", parse)}, "prefix n:x is unreachable behind n:"},
		{"same prefix", []flagtypes.Form[int]{f("a", "n:", parse), f("b", "n:", parse)}, "prefix n: is unreachable behind n:"},
		{"reachable: longer first", []flagtypes.Form[int]{f("a", "n:x", parse), f("b", "n:", parse)}, ""},
		{"no prefix on the earlier", []flagtypes.Form[int]{f("a", "", parse), f("b", "n:", parse)}, ""},
		{"no prefix on the later", []flagtypes.Form[int]{f("a", "n:", parse), f("b", "", parse)}, ""},
	}
	for _, c := range cases {
		var v int
		err := flagtypes.NewUnion(&v, 0, c.forms, "", "").Validate()
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if err == nil || err.Error() != "flagtypes: "+c.want {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	if _, u := newPart(); u.Validate() != nil {
		t.Errorf("the diskimage table: %v", u.Validate())
	}
}

// A matching Set allocates nothing: errors.Is on the sentinel is free.
func TestUnionSetAllocs(t *testing.T) {
	// Size is a plain struct: no interface boxing of the result to count
	// (PartName and PartUUID box into PartRef in the test's own Parse).
	var s Size
	u := flagtypes.NewUnion(&s, Size{Auto: true}, sizeForms, "", "auto")
	for _, arg := range []string{"auto", "4096"} {
		if n := testing.AllocsPerRun(200, func() { _ = u.Set(arg) }); n != 0 {
			t.Errorf("Set(%q) allocates %v", arg, n)
		}
	}
}

// Validate checks the table only: it runs no Parse and accepts a display-only
// default text such as "none", which no form reads.
func TestUnionValidateIgnoresDefaultText(t *testing.T) {
	calls := 0
	forms := []flagtypes.Form[int]{{Name: "n", Parse: func(string) (int, error) { calls++; return 0, nil }}}
	var v int
	u := flagtypes.NewUnion(&v, 0, forms, "int", "none")
	if err := u.Validate(); err != nil || calls != 0 {
		t.Fatalf("Validate: %v, %d Parse calls", err, calls)
	}
	if u.Which() != -1 || u.String() != "none" {
		t.Fatalf("Validate stored: %d %q", u.Which(), u.String())
	}
}

func TestUnionComplete(t *testing.T) {
	var s Size
	u := flagtypes.NewUnion(&s, Size{}, sizeForms, "", "auto")
	got, noSpace := u.Complete("")
	if !reflect.DeepEqual(got, []string{"auto\tfit the content"}) || noSpace {
		t.Fatalf("size: %q %v", got, noSpace)
	}
	_, p := newPart()
	got, noSpace = p.Complete("")
	want := []string{"uuid:", "index:", "name:\ta GPT name, even one that looks like an index"}
	if !reflect.DeepEqual(got, want) || !noSpace {
		t.Fatalf("part, empty: %q %v", got, noSpace)
	}
	if _, noSpace = p.Complete("na"); !noSpace {
		t.Fatal("only a prefix matches \"na\": NoSpace expected")
	}
	if _, noSpace = p.Complete("zzz"); noSpace {
		t.Fatal("nothing matches: no NoSpace")
	}
	// A literal value that matches wins over a prefix: the argument may be complete.
	mixed := []flagtypes.Form[Size]{
		{Name: "n", Prefix: "name:", Values: []string{"name"}, Parse: parseAuto},
	}
	m := flagtypes.NewUnion(&s, Size{}, mixed, "", "")
	if got, noSpace = m.Complete("na"); noSpace || !reflect.DeepEqual(got, []string{"name", "name:"}) {
		t.Fatalf("mixed: %q %v", got, noSpace)
	}
	if _, noSpace = m.Complete("name:"); !noSpace {
		t.Fatal("\"name:\" matches only the prefix")
	}
}

func TestUnionThroughPflag(t *testing.T) {
	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	var s Size
	u := flagtypes.NewUnion(&s, Size{Auto: true}, sizeForms, "", "auto")
	fs.Var(u, "size", "image size")
	f := fs.Lookup("size")
	if f.DefValue != "auto" {
		t.Fatalf("DefValue = %q", f.DefValue)
	}
	f.NoOptDefVal = "auto"
	if err := fs.Parse([]string{"--size=10"}); err != nil || s.Bytes != 10 {
		t.Fatalf("%v %+v", err, s)
	}
	if err := fs.Parse([]string{"--size"}); err != nil || !s.Auto {
		t.Fatalf("NoOptDefVal: %v %+v", err, s)
	}
	err := fs.Parse([]string{"--size=1k"})
	if err == nil || !strings.Contains(err.Error(), `invalid argument "1k" for "--size" flag: must be one of auto, bytes`) {
		t.Fatalf("err = %v", err)
	}
	want := "      --size auto|bytes[=auto]   image size (default auto)\n"
	if got := fs.FlagUsages(); got != want {
		t.Fatalf("help:\n%q\nwant\n%q", got, want)
	}
}

func TestSkipIsAComparableConstant(t *testing.T) {
	var err error = flagtypes.Skip
	if err != flagtypes.Skip || err.Error() != "flagtypes: not this form" {
		t.Fatalf("Skip = %v", err)
	}
}
