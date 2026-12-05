package flagtypes_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
	"github.com/go-hamadryad/hamadryad/pflag"
)

func newSlice(def []FS, mode flagtypes.Mode) (*[]FS, *flagtypes.EnumSlice[FS]) {
	v := new([]FS)
	return v, flagtypes.NewEnumSlice(v, def, filesystems, "", mode)
}

func TestEnumSliceReplaceThenMerge(t *testing.T) {
	v, s := newSlice([]FS{FSVFAT}, 0)
	if !reflect.DeepEqual(*v, []FS{FSVFAT}) || s.String() != "[vfat]" {
		t.Fatalf("default: %v %q", *v, s.String())
	}
	// First Set replaces the default and KEEPS duplicates (enumflag
	// value_slice.go:53-57).
	if err := s.Set("xfs,ext4,xfs"); err != nil {
		t.Fatal(err)
	}
	if want := []FS{FSXFS, FSExt4, FSXFS}; !reflect.DeepEqual(*v, want) {
		t.Fatalf("first Set = %v, want %v", *v, want)
	}
	// Later Sets merge: present values are dropped, also inside the Set.
	if err := s.Set("ext4,vfat,fat32"); err != nil {
		t.Fatal(err)
	}
	if want := []FS{FSXFS, FSExt4, FSXFS, FSVFAT}; !reflect.DeepEqual(*v, want) {
		t.Fatalf("merge = %v, want %v", *v, want)
	}
	if !reflect.DeepEqual(s.Get(), *v) {
		t.Fatal("Get differs")
	}
}

func TestEnumSliceAtomicRefusal(t *testing.T) {
	v, s := newSlice([]FS{FSVFAT}, 0)
	err := s.Set("xfs,ntfs")
	if err == nil || !reflect.DeepEqual(*v, []FS{FSVFAT}) {
		t.Fatalf("err=%v v=%v", err, *v)
	}
	// The refusal did not end the "first Set replaces" state.
	if err := s.Set("xfs"); err != nil || !reflect.DeepEqual(*v, []FS{FSXFS}) {
		t.Fatalf("Set after refusal: %v %v", err, *v)
	}
	before := append([]FS(nil), *v...)
	if err := s.Set("ext4,"); err == nil || !reflect.DeepEqual(*v, before) {
		t.Fatalf("trailing comma: %v %v", err, *v)
	}
	if err := s.Set(""); err == nil {
		t.Fatal("empty argument accepted")
	}
}

func TestEnumSliceErrorText(t *testing.T) {
	_, s := newSlice(nil, 0)
	err := s.Set("ext4,ntfs")
	if got, want := err.Error(), `"ntfs" must be one of ext4, xfs, vfat/fat32`; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	var ce *flagtypes.ChoiceError
	if !errors.As(err, &ce) || ce.Arg != "ntfs" || !ce.Element {
		t.Fatalf("ChoiceError = %+v", ce)
	}
	// Control characters are escaped, not echoed.
	err = s.Set("\x1b[31m")
	if strings.Contains(err.Error(), "\x1b") {
		t.Fatalf("raw escape in %q", err)
	}
}

func TestEnumSliceFold(t *testing.T) {
	v, s := newSlice(nil, flagtypes.FoldCase)
	if err := s.Set("XFS,Fat32"); err != nil || !reflect.DeepEqual(*v, []FS{FSXFS, FSVFAT}) {
		t.Fatalf("%v %v", err, *v)
	}
	v2, s2 := newSlice(nil, 0)
	if err := s2.Set("XFS"); err == nil || len(*v2) != 0 {
		t.Fatalf("case-sensitive accepted: %v %v", err, *v2)
	}
}

func TestEnumSliceString(t *testing.T) {
	v, s := newSlice(nil, 0)
	if s.String() != "[]" {
		t.Fatalf("empty = %q", s.String())
	}
	*v = []FS{FSXFS, FSVFAT, 42}
	if s.String() != "[xfs,vfat,<unknown>]" {
		t.Fatalf("String = %q", s.String())
	}
	if got := s.GetSlice(); !reflect.DeepEqual(got, []string{"xfs", "vfat", "<unknown>"}) {
		t.Fatalf("GetSlice = %v", got)
	}
	if s.Type() != "ext4|xfs|vfat[,...]" {
		t.Fatalf("Type = %q", s.Type())
	}
	if got := flagtypes.NewEnumSlice(v, nil, filesystems, "fs", 0).Type(); got != "fs" {
		t.Fatalf("Type = %q", got)
	}
	if n := len(s.Choices()); n != 3 {
		t.Fatalf("Choices = %d", n)
	}
}

func TestEnumSliceAppendReplace(t *testing.T) {
	v, s := newSlice([]FS{FSVFAT}, 0)
	if err := s.Append("xfs"); err != nil || !reflect.DeepEqual(*v, []FS{FSVFAT, FSXFS}) {
		t.Fatalf("Append: %v %v", err, *v)
	}
	if err := s.Append("fat32"); err != nil || len(*v) != 2 {
		t.Fatalf("Append of a present value: %v %v", err, *v)
	}
	if err := s.Append("ntfs"); err == nil || len(*v) != 2 {
		t.Fatalf("Append of a bad name: %v %v", err, *v)
	}
	var ce *flagtypes.ChoiceError
	if err := s.Append("a,b"); !errors.As(err, &ce) || ce.Arg != "a,b" {
		t.Fatalf("Append with a comma: %v", err)
	}
	// Append does not end the "first Set replaces the default" state.
	if err := s.Set("ext4"); err != nil || !reflect.DeepEqual(*v, []FS{FSExt4}) {
		t.Fatalf("Set after Append: %v %v", err, *v)
	}
	if err := s.Replace([]string{"xfs", "ext4", "xfs"}); err != nil || !reflect.DeepEqual(*v, []FS{FSXFS, FSExt4, FSXFS}) {
		t.Fatalf("Replace: %v %v", err, *v)
	}
	before := append([]FS(nil), *v...)
	if err := s.Replace([]string{"xfs", "ntfs"}); err == nil || !reflect.DeepEqual(*v, before) {
		t.Fatalf("Replace is not atomic: %v %v", err, *v)
	}
	if err := s.Replace(nil); err != nil || len(*v) != 0 {
		t.Fatalf("Replace(nil): %v %v", err, *v)
	}
	_, f := newSlice(nil, flagtypes.FoldCase)
	if err := f.Append("XFS"); err != nil {
		t.Fatalf("Append fold: %v", err)
	}
	if err := f.Replace([]string{"EXT4"}); err != nil {
		t.Fatalf("Replace fold: %v", err)
	}
}

func TestEnumSliceValidate(t *testing.T) {
	var v []FS
	good := flagtypes.NewEnumSlice(&v, []FS{FSXFS}, filesystems, "", 0)
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := flagtypes.NewEnumSlice(&v, nil, []flagtypes.Choice[FS]{{Value: FSXFS, Names: []string{"a,b"}}}, "", 0)
	if err := bad.Validate(); err == nil || err.Error() != `flagtypes: name "a,b" holds a comma` {
		t.Fatalf("comma: %v", err)
	}
	if err := flagtypes.NewEnumSlice(&v, nil, nil, "", 0).Validate(); err == nil {
		t.Fatal("empty table accepted")
	}
	out := flagtypes.NewEnumSlice(&v, []FS{FSXFS, 42}, filesystems, "", 0)
	if err := out.Validate(); err == nil || err.Error() != "flagtypes: the value is outside the table" {
		t.Fatalf("outside: %v", err)
	}
}

func TestEnumSliceNilPointerPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("no panic")
		}
	}()
	flagtypes.NewEnumSlice[FS](nil, nil, filesystems, "", 0)
}

func TestEnumSliceComplete(t *testing.T) {
	_, s := newSlice(nil, 0)
	got, noSpace := s.Complete("")
	want := []string{"ext4\tLinux ext4", "xfs", "vfat\tFAT32, for the ESP", "fat32\tFAT32, for the ESP"}
	if !reflect.DeepEqual(got, want) || !noSpace {
		t.Fatalf("no comma: %q %v", got, noSpace)
	}
	got, noSpace = s.Complete("ext4,x")
	want = []string{"ext4,xfs", "ext4,vfat\tFAT32, for the ESP", "ext4,fat32\tFAT32, for the ESP"}
	if !reflect.DeepEqual(got, want) || !noSpace {
		t.Fatalf("one given: %q %v", got, noSpace)
	}
	got, _ = s.Complete("xfs,ext4,")
	want = []string{"xfs,ext4,vfat\tFAT32, for the ESP", "xfs,ext4,fat32\tFAT32, for the ESP"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("two given: %q", got)
	}
	got, _ = s.Complete(",")
	if len(got) != 4 || got[1] != ",xfs" {
		t.Fatalf("leading comma: %q", got)
	}
}

// pflag.SliceValue is satisfied, and a flagtypes slice goes through Var.
func TestEnumSliceThroughPflag(t *testing.T) {
	var _ pflag.SliceValue = (*flagtypes.EnumSlice[FS])(nil)
	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	v, s := newSlice([]FS{FSExt4}, 0)
	fs.Var(s, "fs", "filesystems")
	if got := fs.Lookup("fs").DefValue; got != "[ext4]" {
		t.Fatalf("DefValue = %q", got)
	}
	if err := fs.Parse([]string{"--fs=xfs,vfat", "--fs", "fat32,ext4"}); err != nil {
		t.Fatal(err)
	}
	if want := []FS{FSXFS, FSVFAT, FSExt4}; !reflect.DeepEqual(*v, want) {
		t.Fatalf("v = %v", *v)
	}
	err := fs.Parse([]string{"--fs=nope"})
	if err == nil || !strings.Contains(err.Error(), `invalid argument "nope" for "--fs" flag: "nope" must be one of`) {
		t.Fatalf("err = %v", err)
	}
	if got := fs.Lookup("fs").Value.(pflag.SliceValue).GetSlice(); !reflect.DeepEqual(got, []string{"xfs", "vfat", "ext4"}) {
		t.Fatalf("GetSlice = %v", got)
	}
}
