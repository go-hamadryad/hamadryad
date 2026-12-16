package cobra

import (
	"testing"

	flag "github.com/go-hamadryad/hamadryad/pflag"
)

// Against a pflag whose FlagSet lacks RegisterPlans (upstream's), registering
// tables installs no plan: a flag set allocates as without tables, whereas with
// this module's pflag the plan removes allocations.
func TestRegisterPrebuiltWithoutPlanSupportInstallsNoPlan(t *testing.T) {
	build := func() {
		fs := flag.NewFlagSet("planprobe", flag.ContinueOnError)
		for _, n := range []string{"a", "b", "c", "d"} {
			fs.Bool(n, false, "u")
		}
	}
	tables := &Prebuilt{Format: PrebuiltFormat, Plans: []FlagPlan{{Set: "planprobe", First: "a", Cap: 4}}}
	t.Cleanup(func() { RegisterPrebuilt(nil) })

	RegisterPrebuilt(nil)
	without := testing.AllocsPerRun(50, build)
	RegisterPrebuilt(tables)
	with := testing.AllocsPerRun(50, build)
	if with >= without {
		t.Fatalf("with this pflag the plan must save allocations: %.0f with, %.0f without", with, without)
	}

	RegisterPrebuilt(nil) // clears the plan through the real pflag
	old := planTarget
	planTarget = func() any { return struct{}{} } // no RegisterPlans method
	t.Cleanup(func() { planTarget = old })
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("registering tables against a pflag without plan support panicked: %v", r)
			}
		}()
		RegisterPrebuilt(tables)
	}()
	if got := testing.AllocsPerRun(50, build); got != without {
		t.Fatalf("a pflag without plan support took a plan: %.0f allocations, want %.0f", got, without)
	}
}

// planAt is read by pflag under its own lock while a table may be replaced: out
// of range, negative and absent tables answer "no plan" and never panic; removing
// the tables empties the table too.
func TestPlanAtIsBoundedAndRegisterNilEmptiesTheTable(t *testing.T) {
	t.Cleanup(func() { RegisterPrebuilt(nil) })
	// guarded fails by assertion, not by a crash the mutation sweep would count as luck.
	guarded := func(what string, fn func()) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("%s panicked: %v", what, r)
			}
		}()
		fn()
	}
	at := func(i int) (s, f string, c int) {
		guarded("planAt", func() { s, f, c = planAt(i) })
		return
	}
	guarded("RegisterPrebuilt(nil)", func() { RegisterPrebuilt(nil) })
	if s, f, c := at(0); s != "" || f != "" || c != 0 {
		t.Fatalf("no table: planAt(0) = %q %q %d", s, f, c)
	}
	RegisterPrebuilt(&Prebuilt{Format: PrebuiltFormat, Plans: []FlagPlan{{Set: "a", First: "x", Cap: 3}}})
	if s, f, c := at(0); s != "a" || f != "x" || c != 3 {
		t.Fatalf("planAt(0) = %q %q %d", s, f, c)
	}
	for _, i := range []int{-1, 1, 1 << 30} {
		if s, f, c := at(i); s != "" || f != "" || c != 0 {
			t.Fatalf("planAt(%d) = %q %q %d, want no plan", i, s, f, c)
		}
	}
	guarded("RegisterPrebuilt(nil)", func() { RegisterPrebuilt(nil) })
	if planTable.Load() != nil {
		t.Fatal("RegisterPrebuilt(nil) left the plan table in place")
	}
	if s, _, _ := planAt(0); s != "" {
		t.Fatalf("planAt(0) after removal = %q", s)
	}
}

// Two sets with the same name and first flag (two commands of one display name,
// or a set built twice) merge into one plan that fits either: the larger size.
func TestFinishPlansMergesDuplicateKeysToTheLargerSize(t *testing.T) {
	in := []FlagPlan{
		{Set: "b", First: "x", Cap: 9},
		{Set: "a", First: "y", Cap: 2},
		{Set: "a", First: "x", Cap: 6},
		{Set: "b", First: "x", Cap: 4},
		{Set: "a", First: "x", Cap: 8},
	}
	want := []FlagPlan{
		{Set: "a", First: "x", Cap: 8},
		{Set: "a", First: "y", Cap: 2},
		{Set: "b", First: "x", Cap: 9},
	}
	got := finishPlans(in)
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}

// A set with nothing of its own gets no plan: an empty set, and a set made only
// of the persistent flags of its parent, which it holds by pointer.
func TestAppendPlanSkipsSetsWithNothingOfTheirOwn(t *testing.T) {
	parent := &Command{Use: "p"}
	parent.PersistentFlags().Bool("pf", false, "u")
	child := &Command{Use: "c"}
	parent.AddCommand(child)

	empty := flag.NewFlagSet("c", flag.ContinueOnError)
	if got := appendPlan(nil, child, empty); len(got) != 0 {
		t.Fatalf("an empty set got plans %+v", got)
	}

	inherited := flag.NewFlagSet("c", flag.ContinueOnError)
	inherited.AddFlagSet(parent.PersistentFlags())
	if got := appendPlan(nil, child, inherited); len(got) != 0 {
		t.Fatalf("a set of inherited flags only got plans %+v", got)
	}

	inherited.Bool("own", false, "u")
	got := appendPlan(nil, child, inherited)
	if len(got) != 1 || got[0] != (FlagPlan{Set: "c", First: "own", Cap: 2}) {
		t.Fatalf("plans %+v", got)
	}
}
