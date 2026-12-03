package pflag

import "testing"

// An empty intSlice default is a zero value: help prints no "(default [])",
// as for string slices (upstream flag.go lists *intSliceValue with them).
func TestIntSliceZeroDefaultHidden(t *testing.T) {
	for _, def := range [][]int{nil, {}} {
		fs := quiet()
		fs.IntSlice("is0", def, "ints")
		if got, want := fs.FlagUsages(), "      --is0 ints   ints\n"; got != want {
			t.Errorf("default %#v: usage %q, want %q", def, got, want)
		}
	}
	fs := quiet()
	fs.IntSlice("is1", []int{1, 2}, "ints")
	if got, want := fs.FlagUsages(), "      --is1 ints   ints (default [1,2])\n"; got != want {
		t.Errorf("usage %q, want %q", got, want)
	}
}
