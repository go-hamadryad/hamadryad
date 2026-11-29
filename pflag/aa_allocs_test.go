package pflag

import "testing"

func wantAllocs(t *testing.T, what string, want float64, fn func()) {
	t.Helper()
	if got := testing.AllocsPerRun(100, fn); got != want {
		t.Errorf("%s: %v allocations, want %v", what, got, want)
	}
}

func TestAllocsEmptyPaths(t *testing.T) {
	fs := quiet()
	visit := func(*Flag) {}
	wantAllocs(t, "VisitAll on an empty set", 0, func() { fs.VisitAll(visit) })
	wantAllocs(t, "Visit on an empty set", 0, func() { fs.Visit(visit) })
	wantAllocs(t, "Parse(nil)", 0, func() { _ = fs.Parse(nil) })
	wantAllocs(t, "Parse(empty)", 0, func() { _ = fs.Parse([]string{}) })
	wantAllocs(t, "sliceFromString of []", 0, func() { _, _ = sliceFromString("[]") })
	if !fs.Parsed() || fs.Args() == nil || len(fs.Args()) != 0 {
		t.Errorf("Parse(nil) left parsed=%v args=%#v", fs.Parsed(), fs.Args())
	}
}
