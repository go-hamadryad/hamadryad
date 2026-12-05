package flagtypes_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
	"github.com/go-hamadryad/hamadryad/pflag"
)

type FS int

const (
	FSNone FS = iota // zero: unmapped
	FSExt4
	FSXFS
	FSVFAT
)

var filesystems = []flagtypes.Choice[FS]{
	{Value: FSExt4, Names: []string{"ext4"}, Help: "Linux ext4"},
	{Value: FSXFS, Names: []string{"xfs"}},
	{Value: FSVFAT, Names: []string{"vfat", "fat32"}, Help: "FAT32, for the ESP"},
}

func TestEnumSet(t *testing.T) {
	cases := []struct {
		name string
		mode flagtypes.Mode
		arg  string
		want FS
		ok   bool
	}{
		{"canonical", 0, "xfs", FSXFS, true},
		{"alias", 0, "fat32", FSVFAT, true},
		{"first alias name", 0, "vfat", FSVFAT, true},
		{"case sensitive", 0, "XFS", FSExt4, false},
		{"fold", flagtypes.FoldCase, "XfS", FSXFS, true},
		{"fold alias", flagtypes.FoldCase, "FAT32", FSVFAT, true},
		{"fold shorter", flagtypes.FoldCase, "xf", FSExt4, false},
		{"fold longer", flagtypes.FoldCase, "xfss", FSExt4, false},
		{"fold same length other letter", flagtypes.FoldCase, "xfz", FSExt4, false},
		{"fold keeps non-letters", flagtypes.FoldCase, "FAT3[", FSExt4, false},
		{"empty", 0, "", FSExt4, false},
		{"prefix", 0, "ext", FSExt4, false},
		{"suffix", 0, "ext4 ", FSExt4, false},
		{"unknown", 0, "btrfs", FSExt4, false},
	}
	for _, c := range cases {
		var v FS
		e := flagtypes.NewEnum(&v, FSExt4, filesystems, "", c.mode)
		err := e.Set(c.arg)
		if (err == nil) != c.ok {
			t.Errorf("%s: Set(%q) err=%v, want ok=%v", c.name, c.arg, err, c.ok)
		}
		if v != c.want || e.Get() != c.want {
			t.Errorf("%s: value %v, want %v", c.name, v, c.want)
		}
	}
}

// FoldCase folds ASCII only: U+212A (KELVIN SIGN) and U+0130 do not match "k"
// and "i" (enumflag's Unicode ToLower lets them; see the oracle module).
func TestEnumFoldIsASCIIOnly(t *testing.T) {
	table := []flagtypes.Choice[FS]{{Value: FSExt4, Names: []string{"k", "i"}}}
	var v FS
	e := flagtypes.NewEnum(&v, FSXFS, table, "", flagtypes.FoldCase)
	for _, arg := range []string{"K", "İ", "KK"} {
		if err := e.Set(arg); err == nil || v != FSXFS {
			t.Errorf("Set(%q) accepted (v=%v)", arg, v)
		}
	}
	if err := e.Set("K"); err != nil || v != FSExt4 {
		t.Errorf("Set(K): %v %v", err, v)
	}
}

func TestEnumConstructorSetsDefault(t *testing.T) {
	v := FSXFS
	e := flagtypes.NewEnum(&v, FSVFAT, filesystems, "", 0)
	if v != FSVFAT || e.String() != "vfat" {
		t.Fatalf("v=%v String=%q", v, e.String())
	}
}

func TestEnumNilPointerPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("no panic")
		}
	}()
	flagtypes.NewEnum[FS](nil, FSExt4, filesystems, "", 0)
}

func TestEnumErrorText(t *testing.T) {
	var v FS
	e := flagtypes.NewEnum(&v, FSExt4, filesystems, "", 0)
	err := e.Set("btrfs")
	if got, want := err.Error(), "must be one of ext4, xfs, vfat/fat32"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	var ce *flagtypes.ChoiceError
	if !errors.As(err, &ce) || ce.Arg != "btrfs" || ce.Element || len(ce.Allowed) != 3 {
		t.Fatalf("ChoiceError = %+v", ce)
	}
	if !reflect.DeepEqual(ce.Allowed[2], []string{"vfat", "fat32"}) {
		t.Fatalf("Allowed = %v", ce.Allowed)
	}
	empty := flagtypes.NewEnum(&v, FSNone, nil, "", 0)
	if got := empty.Set("x").Error(); got != "no value is allowed" {
		t.Fatalf("empty table error %q", got)
	}
}

func TestEnumString(t *testing.T) {
	var v FS
	e := flagtypes.NewEnum(&v, FSXFS, filesystems, "", 0)
	if e.String() != "xfs" {
		t.Fatalf("String = %q", e.String())
	}
	v = FSVFAT // alias value prints canonical
	if e.String() != "vfat" {
		t.Fatalf("String = %q", e.String())
	}
	v = 42
	if e.String() != "<unknown>" {
		t.Fatalf("unmapped = %q", e.String())
	}
	v = FSNone
	if e.String() != "<unknown>" {
		t.Fatalf("zero without NoDefault = %q", e.String())
	}
	nd := flagtypes.NewEnum(&v, FSNone, filesystems, "", flagtypes.NoDefault)
	if nd.String() != "" {
		t.Fatalf("zero under NoDefault = %q", nd.String())
	}
	v = 42
	if nd.String() != "<unknown>" {
		t.Fatalf("nonzero unmapped under NoDefault = %q", nd.String())
	}
	// A mapped zero keeps its name, as enumflag does.
	zero := []flagtypes.Choice[FS]{{Value: FSNone, Names: []string{"none"}}}
	v = FSNone
	if z := flagtypes.NewEnum(&v, FSNone, zero, "", flagtypes.NoDefault); z.String() != "none" {
		t.Fatalf("mapped zero = %q", z.String())
	}
}

func TestEnumType(t *testing.T) {
	var v FS
	if got := flagtypes.NewEnum(&v, FSExt4, filesystems, "", 0).Type(); got != "ext4|xfs|vfat" {
		t.Fatalf("Type = %q", got)
	}
	if got := flagtypes.NewEnum(&v, FSExt4, filesystems, "fs", 0).Type(); got != "fs" {
		t.Fatalf("Type = %q", got)
	}
	nameless := []flagtypes.Choice[FS]{{Value: FSXFS}, {Value: FSExt4, Names: []string{"a"}}, {Value: FSVFAT, Names: []string{"b"}}}
	if got := flagtypes.NewEnum(&v, FSExt4, nameless, "", 0).Type(); got != "a|b" {
		t.Fatalf("Type with a nameless choice = %q", got)
	}
	if n := len(flagtypes.NewEnum(&v, FSExt4, filesystems, "", 0).Choices()); n != 3 {
		t.Fatalf("Choices = %d", n)
	}
}

func TestEnumValidate(t *testing.T) {
	ch := func(v FS, names ...string) flagtypes.Choice[FS] { return flagtypes.Choice[FS]{Value: v, Names: names} }
	cases := []struct {
		name    string
		table   []flagtypes.Choice[FS]
		def     FS
		mode    flagtypes.Mode
		wantErr string // "" = valid
	}{
		{"good", filesystems, FSExt4, 0, ""},
		{"empty table", nil, FSExt4, 0, "empty table"},
		{"no name", []flagtypes.Choice[FS]{ch(FSExt4, "a"), ch(FSXFS)}, FSExt4, 0, "choice 1 has no name"},
		{"empty name", []flagtypes.Choice[FS]{ch(FSExt4, "a", "")}, FSExt4, 0, "choice 0 has an empty name"},
		{"same value", []flagtypes.Choice[FS]{ch(FSExt4, "a"), ch(FSExt4, "b")}, FSExt4, 0, "choices 0 and 1 have the same value"},
		{"repeated name", []flagtypes.Choice[FS]{ch(FSExt4, "a"), ch(FSXFS, "a")}, FSExt4, 0, `name "a" is repeated`},
		{"repeated alias in one choice", []flagtypes.Choice[FS]{ch(FSExt4, "a", "b", "b")}, FSExt4, 0, `name "b" is repeated`},
		{"repeated alias later choice", []flagtypes.Choice[FS]{ch(FSExt4, "a"), ch(FSXFS, "b", "a")}, FSExt4, 0, `name "a" is repeated`},
		{"folded repeat", []flagtypes.Choice[FS]{ch(FSExt4, "a"), ch(FSXFS, "A")}, FSExt4, flagtypes.FoldCase, `name "A" is repeated`},
		{"case-distinct without fold", []flagtypes.Choice[FS]{ch(FSExt4, "a"), ch(FSXFS, "A")}, FSExt4, 0, ""},
		{"default outside", filesystems, FSNone, 0, "the value is outside the table"},
		{"zero default under NoDefault", filesystems, FSNone, flagtypes.NoDefault, ""},
		{"nonzero default outside under NoDefault", filesystems, 42, flagtypes.NoDefault, "the value is outside the table"},
	}
	for _, c := range cases {
		var v FS
		err := flagtypes.NewEnum(&v, c.def, c.table, "", c.mode).Validate()
		if c.wantErr == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if err == nil || err.Error() != "flagtypes: "+c.wantErr {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.wantErr)
		}
	}
	// A comma in a name is only a defect for the slice.
	var v FS
	comma := []flagtypes.Choice[FS]{ch(FSExt4, "a,b")}
	if err := flagtypes.NewEnum(&v, FSExt4, comma, "", 0).Validate(); err != nil {
		t.Errorf("scalar comma: %v", err)
	}
}

func TestEnumComplete(t *testing.T) {
	var v FS
	e := flagtypes.NewEnum(&v, FSExt4, filesystems, "", 0)
	got, noSpace := e.Complete("anything")
	want := []string{"ext4\tLinux ext4", "xfs", "vfat\tFAT32, for the ESP", "fat32\tFAT32, for the ESP"}
	if !reflect.DeepEqual(got, want) || noSpace {
		t.Fatalf("Complete = %q, %v", got, noSpace)
	}
}

// Through our pflag: a flagtypes value goes through Var, NoOptDefVal reaches
// Set, DefValue comes from String, help shows the set as the varname.
func TestEnumThroughPflag(t *testing.T) {
	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	var v FS
	e := flagtypes.NewEnum(&v, FSExt4, filesystems, "", 0)
	fs.VarP(e, "filesystem", "t", "filesystem to create")
	f := fs.Lookup("filesystem")
	if f.DefValue != "ext4" {
		t.Fatalf("DefValue = %q", f.DefValue)
	}
	f.NoOptDefVal = "xfs"
	if err := fs.Parse([]string{"--filesystem"}); err != nil || v != FSXFS {
		t.Fatalf("NoOptDefVal: err=%v v=%v", err, v)
	}
	if err := fs.Parse([]string{"-t=fat32"}); err != nil || v != FSVFAT {
		t.Fatalf("alias: err=%v v=%v", err, v)
	}
	err := fs.Parse([]string{"-t=btrfs"})
	if err == nil || !strings.Contains(err.Error(), `invalid argument "btrfs" for "-t, --filesystem" flag: must be one of ext4, xfs, vfat/fat32`) {
		t.Fatalf("error = %v", err)
	}
	var ce *flagtypes.ChoiceError
	if !errors.As(err, &ce) {
		t.Fatalf("errors.As through pflag's Unwrap failed: %v", err)
	}
	if v != FSVFAT {
		t.Fatalf("refused argument changed the value: %v", v)
	}
	want := "  -t, --filesystem ext4|xfs|vfat[=xfs]   filesystem to create (default ext4)\n"
	if got := fs.FlagUsages(); got != want {
		t.Fatalf("help:\n%q\nwant\n%q", got, want)
	}
}
