package pflag

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
)

// setPlans installs p (sorted by (Set, First), or ignored) through the
// registry's public entry.
func setPlans(p []flagPlan) {
	installPlans(len(p), func(i int) (string, string, int) { return p[i].Set, p[i].First, p[i].Cap })
}

func has(set, first string) bool { _, ok := lookupPlan(set, first); return ok }

// withPlans installs p for the test and removes it afterwards.
func withPlans(t testing.TB, p []flagPlan) {
	t.Helper()
	setPlans(p)
	t.Cleanup(func() { setPlans(nil) })
}

// define makes n flags f0..f(n-1) in set name; every third has a shorthand.
func define(name string, n int) *FlagSet {
	fs := NewFlagSet(name, ContinueOnError)
	for i := 0; i < n; i++ {
		var b bool
		short := ""
		if i%3 == 0 {
			short = string(rune('a' + i%26))
		}
		fs.BoolVarP(&b, fmt.Sprintf("f%d", i), short, false, "u")
	}
	return fs
}

// dump renders everything a program can observe about a set.
func dump(fs *FlagSet) string {
	var b strings.Builder
	fs.SortFlags = false
	fs.VisitAll(func(f *Flag) {
		fmt.Fprintf(&b, "%q %q %q %q %q %v|", f.Name, f.Shorthand, f.Usage, f.DefValue, f.NoOptDefVal, f.Hidden)
	})
	fs.SortFlags = true
	fs.VisitAll(func(f *Flag) { fmt.Fprintf(&b, "%s,", f.Name) })
	b.WriteString(fs.FlagUsages())
	return b.String()
}

func TestPlanCutsAllocations(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector changes the allocations the runtime counts")
	}
	const n = 20
	before := testing.AllocsPerRun(50, func() { _ = define("p", n) })
	withPlans(t, []flagPlan{{Set: "p", First: "f0", Cap: n}})
	after := testing.AllocsPerRun(50, func() { _ = define("p", n) })
	t.Logf("%d flags: %.0f allocations without a plan, %.0f with", n, before, after)
	// Exact: the plan replaces 6 growths of the flag list (1, 2, 4, 8, 16, 32)
	// by one allocation; the rest is the test's own values and names.
	// Exact without -race; under -race the count moves, so the test skips there.
	if before-after != 5 {
		t.Fatalf("allocations %.0f without a plan, %.0f with; want a difference of 5", before, after)
	}
}

func TestPlanChangesNothingObservable(t *testing.T) {
	want := dump(define("p", 20))
	for _, plan := range []flagPlan{
		{Set: "p", First: "f0", Cap: 20}, // exact
		{Set: "p", First: "f0", Cap: 5},  // too small: the list grows
		{Set: "p", First: "f0", Cap: 90}, // too large
		{Set: "p", First: "f0", Cap: 1},
		{Set: "p", First: "f0", Cap: -3}, // corrupt: ignored
		{Set: "p", First: "f0", Cap: maxPlanCap + 1},
		{Set: "p", First: "f0"}, // empty
	} {
		withPlans(t, []flagPlan{plan})
		if got := dump(define("p", 20)); got != want {
			t.Errorf("plan %+v changed the set:\n%s\nwant\n%s", plan, got, want)
		}
	}
}

func TestPlanForAnotherSetOrFirstFlagIsNotUsed(t *testing.T) {
	withPlans(t, []flagPlan{{Set: "other", First: "f0", Cap: 20}, {Set: "p", First: "zzz", Cap: 20}})
	fs := define("p", 3)
	if cap(fs.formal) >= 20 {
		t.Fatalf("a foreign plan reserved %d slots", cap(fs.formal))
	}
}

func TestPlanFlagsAreDistinctAndMutable(t *testing.T) {
	withPlans(t, []flagPlan{{Set: "p", First: "f0", Cap: 4}})
	fs := define("p", 4)
	seen := map[*Flag]bool{}
	fs.SortFlags = false
	fs.VisitAll(func(f *Flag) {
		if seen[f] {
			t.Errorf("flag %s appears twice", f.Name)
		}
		seen[f] = true
		f.Usage = "changed " + f.Name
		f.Hidden = true
	})
	for _, name := range []string{"f0", "f3"} {
		if f := fs.Lookup(name); f.Usage != "changed "+name || !f.Hidden {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("%d flags", len(seen))
	}
}

func TestPlanDoesNotChangePanics(t *testing.T) {
	panicOf := func(f func()) (msg string) {
		defer func() { msg = fmt.Sprint(recover()) }()
		f()
		return ""
	}
	run := func() []string {
		var out []string
		fs := NewFlagSet("p", ContinueOnError)
		fs.SetOutput(&strings.Builder{})
		fs.Bool("f0", false, "u")
		out = append(out, panicOf(func() { fs.Bool("f0", false, "u") }))
		fs.BoolP("g", "x", false, "u")
		out = append(out, panicOf(func() { fs.BoolP("h", "x", false, "u") }))
		out = append(out, panicOf(func() { fs.BoolP("i", "xy", false, "u") }))
		return out
	}
	want := run()
	withPlans(t, []flagPlan{{Set: "p", First: "f0", Cap: 4}})
	got := run()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("panics differ:\n%q\nwant\n%q", got, want)
	}
}

func TestPlanForAForeignFlagAndNormalizedNames(t *testing.T) {
	withPlans(t, []flagPlan{{Set: "p", First: "a-b", Cap: 3}})
	fs := NewFlagSet("p", ContinueOnError)
	fs.SetNormalizeFunc(func(_ *FlagSet, n string) NormalizedName { return NormalizedName(strings.ReplaceAll(n, "_", "-")) })
	fs.Bool("a_b", false, "u") // normalized to the planned name
	other := NewFlagSet("q", ContinueOnError)
	other.Bool("zz", false, "u")
	fs.AddFlagSet(other)
	fs.Bool("c", false, "u")
	if len(fs.formal) != 3 || cap(fs.formal) < 3 {
		t.Fatalf("flags %d/%d", len(fs.formal), cap(fs.formal))
	}
}

func TestRegisterPlansIgnoresAnUnsortedList(t *testing.T) {
	withPlans(t, []flagPlan{{Set: "b", First: "x", Cap: 1}, {Set: "a", First: "x", Cap: 1}})
	if has("a", "x") {
		t.Fatal("an unsorted table was used")
	}
	// Here a binary search alone would still find ("a","x") at the head: only the
	// sortedness check can refuse the table.
	withPlans(t, []flagPlan{{Set: "a", First: "x", Cap: 1}, {Set: "c", First: "x", Cap: 1}, {Set: "b", First: "x", Cap: 1}})
	if has("a", "x") || has("b", "x") || has("c", "x") {
		t.Fatal("an unsorted table was used")
	}
	setPlans([]flagPlan{{Set: "a", First: "x", Cap: 1}, {Set: "a", First: "y", Cap: 3}, {Set: "b", First: "x", Cap: 4}})
	for _, k := range [][2]string{{"a", "x"}, {"a", "y"}, {"b", "x"}} {
		if !has(k[0], k[1]) {
			t.Errorf("%v not found", k)
		}
	}
	if has("a", "z") || has("c", "x") || has("", "") {
		t.Fatal("found a plan that is not there")
	}
}

// A static table reached through the method: registering allocates nothing, a
// nil reader or an empty or unsorted table removes the plans.
var staticPlans = [...]flagPlan{{Set: "a", First: "x", Cap: 3}, {Set: "b", First: "y", Cap: 4}}

func staticAt(i int) (string, string, int) {
	e := &staticPlans[i]
	return e.Set, e.First, e.Cap
}

func TestFlagSetRegisterPlansMethod(t *testing.T) {
	fs := NewFlagSet("m", ContinueOnError)
	t.Cleanup(func() { fs.RegisterPlans(0, nil) })
	if n := testing.AllocsPerRun(100, func() { fs.RegisterPlans(len(staticPlans), staticAt) }); n != 0 {
		t.Fatalf("registering a static table allocated %.0f times", n)
	}
	if p, ok := lookupPlan("b", "y"); !ok || p != (flagPlan{Set: "b", First: "y", Cap: 4}) {
		t.Fatalf("plan %+v %v", p, ok)
	}
	fs.RegisterPlans(len(staticPlans), nil) // no reader
	if has("a", "x") {
		t.Fatal("a nil reader installed plans")
	}
	fs.RegisterPlans(len(staticPlans), staticAt)
	fs.RegisterPlans(-1, staticAt) // negative count
	if has("a", "x") {
		t.Fatal("a negative count kept plans")
	}
	fs.RegisterPlans(2, func(i int) (string, string, int) { return []string{"b", "a"}[i], "x", 1 }) // unsorted
	if has("a", "x") {
		t.Fatal("an unsorted table was used")
	}
	fs.RegisterPlans(len(staticPlans), staticAt)
	fs.RegisterPlans(0, staticAt)
	if has("a", "x") {
		t.Fatal("plans were not removed")
	}
}

func TestLookupPlanAllocatesNothing(t *testing.T) {
	withPlans(t, []flagPlan{{Set: "a", First: "x", Cap: 1}})
	if n := testing.AllocsPerRun(100, func() { _, _ = lookupPlan("a", "x") }); n != 0 {
		t.Fatalf("%.0f allocations", n)
	}
}

// The normalize func of a set runs once per defined flag, with or without a plan.
func TestNormalizeFuncRunsOncePerFlag(t *testing.T) {
	for _, plan := range []bool{false, true} {
		if plan {
			withPlans(t, []flagPlan{{Set: "n", First: "a", Cap: 3}})
		}
		calls := map[string]int{}
		fs := NewFlagSet("n", ContinueOnError)
		fs.SetNormalizeFunc(func(_ *FlagSet, n string) NormalizedName { calls[n]++; return NormalizedName(n) })
		for _, n := range []string{"a", "b", "c"} {
			fs.Bool(n, false, "u")
		}
		for _, n := range []string{"a", "b", "c"} {
			if calls[n] != 1 {
				t.Errorf("plan=%v: normalize ran %d times for %q, want 1", plan, calls[n], n)
			}
		}
	}
}

// FuzzPlanNeverChangesTheSet applies an arbitrary plan to an arbitrary
// definition sequence and requires the set to be the one built without a plan.
func FuzzPlanNeverChangesTheSet(f *testing.F) {
	f.Add("p", "f0", 3, 3, uint8(3), "abc")
	f.Add("p", "f0", 100, 2, uint8(9), "")
	f.Add("", "", -1, -1, uint8(0), "x")
	f.Add("p", "f1", 1<<30, 1<<30, uint8(5), "ab")
	f.Add("p", "f0", 2, 1, uint8(40), "abcdefghij")
	f.Fuzz(func(t *testing.T, set, first string, _, cp int, n uint8, shorts string) {
		build := func() (s string) {
			defer func() {
				if r := recover(); r != nil {
					s += fmt.Sprint("panic:", r)
				}
			}()
			fs := NewFlagSet("p", ContinueOnError)
			fs.SetOutput(&strings.Builder{})
			defer func() { s = dump(fs) + s }()
			if n >= 128 { // a flag merged in from another set, as cobra does
				fs.AddFlag(&Flag{Name: "merged", Value: new(boolValue)})
			}
			for i := 0; i < int(n%128)%48; i++ {
				short := ""
				if i < len(shorts) && shorts[i] < 0x80 {
					short = shorts[i : i+1]
				}
				fs.BoolP(fmt.Sprintf("f%d", i%40), short, false, "u")
			}
			return ""
		}
		want := build()
		setPlans(nil)
		withPlans(t, []flagPlan{{Set: set, First: first, Cap: cp}})
		if got := build(); got != want {
			t.Fatalf("plan {%q %q %d} changed the set:\n%s\nwant\n%s", set, first, cp, got, want)
		}
	})
}

func TestPlanAfterMergedForeignFlags(t *testing.T) {
	withPlans(t, []flagPlan{{Set: "p", First: "own", Cap: 4}})
	base := NewFlagSet("base", ContinueOnError)
	base.Bool("m1", false, "u")
	base.Bool("m2", false, "u")
	fs := NewFlagSet("p", ContinueOnError)
	fs.AddFlagSet(base) // merged in before the set's own flags, as cobra does
	fs.Bool("own", false, "u")
	fs.Bool("own2", false, "u")
	if len(fs.formal) != 4 || cap(fs.formal) != 4 {
		t.Fatalf("flags %d/%d, want 4/4", len(fs.formal), cap(fs.formal))
	}
}

// A plan just over the bound must reserve nothing: the output alone cannot show
// that (a 512 MiB reservation prints the same usage text).
func TestPlanCapIsBounded(t *testing.T) {
	for _, c := range []int{maxPlanCap + 1, 1 << 26, int(^uint(0) >> 1)} {
		withPlans(t, []flagPlan{{Set: "p", First: "f0", Cap: c}})
		fs := define("p", 3)
		if cap(fs.formal) > maxPlanCap {
			t.Fatalf("plan Cap %d reserved %d slots (bound %d)", c, cap(fs.formal), maxPlanCap)
		}
	}
	withPlans(t, []flagPlan{{Set: "p", First: "f0", Cap: maxPlanCap}})
	if fs := define("p", 3); cap(fs.formal) < maxPlanCap {
		t.Fatalf("a plan at the bound reserved only %d slots", cap(fs.formal))
	}
}

type orderValue struct{ log *[]string }

func (v orderValue) String() string   { *v.log = append(*v.log, "String"); return "x" }
func (v orderValue) Set(string) error { return nil }
func (v orderValue) Type() string     { return "order" }

// Upstream calls Value.String() before the normalize func; so must the plan path.
func TestVarPCallsStringBeforeNormalize(t *testing.T) {
	for _, plan := range []bool{false, true} {
		if plan {
			withPlans(t, []flagPlan{{Set: "o", First: "k", Cap: 2}})
		}
		var log []string
		fs := NewFlagSet("o", ContinueOnError)
		fs.SetNormalizeFunc(func(_ *FlagSet, n string) NormalizedName {
			log = append(log, "normalize")
			return NormalizedName(n)
		})
		fs.Var(orderValue{&log}, "k", "u")
		if got := strings.Join(log, ","); got != "String,normalize" {
			t.Errorf("plan=%v: order %q, want String,normalize", plan, got)
		}
	}
}

// Registering plans while sets are being defined must be race-free (run with -race).
func TestPlansRegisterConcurrently(t *testing.T) {
	t.Cleanup(func() { setPlans(nil) })
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				setPlans([]flagPlan{{Set: "p", First: "f0", Cap: 20}})
				setPlans(nil)
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				if fs := define("p", 5); len(fs.formal) != 5 {
					t.Errorf("%d flags", len(fs.formal))
					return
				}
			}
		}()
	}
	wg.Wait()
}

// A corrupt negative Cap on a set that already holds a (merged) flag: the
// subtraction Cap - len must not wrap into a huge positive growth (the plan is
// exported through RegisterPlans and promises to change only allocations).
func TestPlanNegativeCapAfterMergedFlag(t *testing.T) {
	for _, c := range []int{math.MinInt, math.MinInt + 1, -1, 0} {
		withPlans(t, []flagPlan{{Set: "p", First: "f0", Cap: c}})
		fs := NewFlagSet("p", ContinueOnError)
		fs.AddFlag(&Flag{Name: "merged", Value: new(boolValue)}) // merged in, as cobra does
		fs.Bool("f0", false, "u")
		fs.Bool("f1", false, "u")
		if len(fs.formal) != 3 {
			t.Fatalf("Cap %d: %d flags", c, len(fs.formal))
		}
	}
}
