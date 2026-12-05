package flagtypes_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
)

// The seeds live in testdata/fuzz/<Target>/ (committed); these are the same
// classes, so `go test` without -fuzz also runs them from f.Add.
var fuzzSeeds = []string{
	"", "ext4", "EXT4", "Xfs", "fat32", "ext4,xfs", ",", "ext4,", ",xfs",
	"K", "İ", "kK", "\x00", "\xff\xfe", "ext4\x00", "日本語",
	"name:1", "uuid:" + testUUID, testUUID, "99999999999999999999",
	strings.Repeat("a", 4096), strings.Repeat("ext4,", 1000),
}

func FuzzEnumSet(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, arg string) {
		for _, mode := range []flagtypes.Mode{0, flagtypes.FoldCase} {
			var v FS
			e := flagtypes.NewEnum(&v, FSXFS, filesystems, "", mode)
			err := e.Set(arg)
			if err != nil {
				if v != FSXFS {
					t.Fatalf("value changed after an error: %v", v)
				}
				if len(err.Error()) > len(arg)+256 {
					t.Fatalf("error text too long: %d for %d", len(err.Error()), len(arg))
				}
				return
			}
			got := v
			var w FS
			e2 := flagtypes.NewEnum(&w, FSNone, filesystems, "", mode)
			if err := e2.Set(e.String()); err != nil || w != got {
				t.Fatalf("String %q does not round-trip: %v %v", e.String(), err, w)
			}
		}
	})
}

func FuzzEnumSliceSet(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, "xfs")
	}
	f.Fuzz(func(t *testing.T, arg, second string) {
		for _, mode := range []flagtypes.Mode{0, flagtypes.FoldCase} {
			var v []FS
			s := flagtypes.NewEnumSlice(&v, []FS{FSVFAT}, filesystems, "", mode)
			for i, a := range []string{arg, second} {
				before := append([]FS(nil), v...)
				err := s.Set(a)
				if err != nil {
					if !reflect.DeepEqual(v, before) {
						t.Fatalf("Set #%d: value changed after an error: %v -> %v", i, before, v)
					}
					continue
				}
				if len(v) == 0 {
					t.Fatalf("an accepted argument left an empty list")
				}
			}
			if s.Validate() != nil {
				t.Fatalf("Validate: %v", s.Validate())
			}
			// String round-trips through a first Set of its inner text.
			str := s.String()
			if len(v) == 0 {
				continue
			}
			var w []FS
			s2 := flagtypes.NewEnumSlice(&w, nil, filesystems, "", mode)
			if err := s2.Set(str[1 : len(str)-1]); err != nil || !reflect.DeepEqual(w, v) {
				t.Fatalf("String %q does not round-trip: %v %v vs %v", str, err, w, v)
			}
		}
	})
}

func FuzzUnionSet(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, arg string) {
		var p PartRef = PartIndex(7)
		u := flagtypes.NewUnion(&p, p, "7", partForms, "")
		err := u.Set(arg)
		if err != nil {
			if p != PartIndex(7) || u.Which() != -1 || u.String() != "7" {
				t.Fatalf("state changed after an error: %v %d %q", p, u.Which(), u.String())
			}
			return
		}
		if u.String() != arg {
			t.Fatalf("String %q != argument %q", u.String(), arg)
		}
		var q PartRef
		u2 := flagtypes.NewUnion[PartRef](&q, PartIndex(0), "0", partForms, "")
		if err := u2.Set(u.String()); err != nil || !reflect.DeepEqual(q, p) || u2.Which() != u.Which() {
			t.Fatalf("round trip of %q: %v %v vs %v", arg, err, q, p)
		}
		var s Size
		us := flagtypes.NewUnion(&s, Size{Auto: true}, "auto", sizeForms, "")
		if err := us.Set(arg); err == nil && us.String() != arg {
			t.Fatalf("size String %q != %q", us.String(), arg)
		}
	})
}

func FuzzComplete(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, arg string) {
		var v FS
		var l []FS
		var p PartRef
		for _, c := range []flagtypes.Completer{
			flagtypes.NewEnum(&v, FSExt4, filesystems, "", 0),
			flagtypes.NewEnumSlice(&l, nil, filesystems, "", 0),
			flagtypes.NewUnion[PartRef](&p, PartIndex(0), "0", partForms, ""),
		} {
			c.Complete(arg)
		}
	})
}
