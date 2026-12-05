package flagtypes_test

import (
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
)

// A refusal must be an error, never a crash: a guard that is deleted would
// otherwise turn red only by a crash, which asserts nothing. guarded turns a
// crash into an assertion failure that names the call.
func guarded(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s did not return an error but crashed: %v", what, r)
		}
	}()
	f()
}

var refusalChoices = []flagtypes.Choice[int]{
	{Value: 1, Names: []string{"ext4"}},
	{Value: 2, Names: []string{"xfs", "x"}},
}

func TestRefusalsReturnErrors(t *testing.T) {
	for _, fold := range []flagtypes.Mode{0, flagtypes.FoldCase} {
		var v int
		e := flagtypes.NewEnum(&v, 1, refusalChoices, "", fold)
		for _, arg := range []string{"nope", "", "ex", "EX", "ext", "ext44", "EXT44", "xf", "xfss"} {
			guarded(t, "Enum.Set("+arg+")", func() {
				if err := e.Set(arg); err == nil {
					t.Errorf("fold=%d Enum.Set(%q) accepted", fold, arg)
				}
			})
			if v != 1 {
				t.Errorf("fold=%d Enum.Set(%q) changed the value to %d", fold, arg, v)
			}
		}
		var s []int
		sl := flagtypes.NewEnumSlice(&s, nil, refusalChoices, "", fold)
		for _, arg := range []string{"nope", "", "xfs,nope", "ext4,", "ex", "ext44", "EXT44"} {
			guarded(t, "EnumSlice.Set("+arg+")", func() {
				if err := sl.Set(arg); err == nil {
					t.Errorf("fold=%d EnumSlice.Set(%q) accepted", fold, arg)
				}
			})
			guarded(t, "EnumSlice.Append("+arg+")", func() {
				if err := sl.Append(arg); err == nil {
					t.Errorf("fold=%d EnumSlice.Append(%q) accepted", fold, arg)
				}
			})
			guarded(t, "EnumSlice.Replace("+arg+")", func() {
				if err := sl.Replace([]string{"xfs", arg}); err == nil {
					t.Errorf("fold=%d EnumSlice.Replace(%q) accepted", fold, arg)
				}
			})
			if len(s) != 0 {
				t.Errorf("fold=%d a refusal changed the list to %v", fold, s)
			}
		}
	}
}

// Form is nil until a form has accepted an argument.
func TestUnionFormBeforeAnySet(t *testing.T) {
	var p int
	u := flagtypes.NewUnion(&p, 0, "0", []flagtypes.Form[int]{
		{Name: "n", Parse: func(string) (int, error) { return 1, nil }},
	}, "")
	guarded(t, "Union.Form before Set", func() {
		if f := u.Form(); f != nil {
			t.Errorf("Form() = %v before any Set", f)
		}
	})
	if err := u.Set("x"); err != nil {
		t.Fatal(err)
	}
	if f := u.Form(); f == nil || f.Name != "n" {
		t.Errorf("Form() after Set = %v", f)
	}
}

// The fast paths cost nothing, and that is an observable property: assert it.
func TestEnumSliceFastPathsDoNotAllocate(t *testing.T) {
	var s []int
	sl := flagtypes.NewEnumSlice(&s, nil, refusalChoices, "", 0)
	if got := sl.String(); got != "[]" {
		t.Fatalf("empty String() = %q", got)
	}
	if n := testing.AllocsPerRun(100, func() { _ = sl.String() }); n != 0 {
		t.Errorf("String() of an empty list allocates %.0f", n)
	}
	var v int
	e := flagtypes.NewEnum(&v, 1, refusalChoices, "", 0)
	base := testing.AllocsPerRun(100, func() { _, _ = e.Complete("") })
	got := testing.AllocsPerRun(100, func() { _, _ = sl.Complete("") })
	if got != base {
		t.Errorf("EnumSlice.Complete(\"\") allocates %.0f, Enum.Complete(\"\") %.0f", got, base)
	}
}
