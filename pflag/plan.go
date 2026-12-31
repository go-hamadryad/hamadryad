package pflag

import "sync"

// Flag plans (hamadryad gen, compile-time tree slice S1).
//
// A flag plan is a capacity hint for one FlagSet: how long its flag list ends
// up. When the first flag defined in a set matches a registered plan, the list
// is allocated at its final length once, instead of growing about seven times.
//
// The plan supplies no value a program reads: every field of every Flag, every
// check and every panic message come from the program's own calls, so a stale,
// corrupt or foreign plan changes the allocation count and nothing else the
// program can read. The Flag structs stay one heap object each (a slab of Flag
// structs was measured and removed: it opened size classes the program never
// used otherwise and cost page faults, a wall-time regression).

// maxPlanCap bounds what a plan may reserve, so that a corrupt table cannot
// make a set allocate without limit.
const maxPlanCap = 1 << 12

// flagPlan describes one flag set of a command tree.
type flagPlan struct {
	Set   string // name of the FlagSet (cobra: the command's display name)
	First string // name of the first flag defined in the set
	Cap   int    // length of the set's flag list when the program has run
}

// planAt returns plan i of a table sorted by (set, first).
type planAt func(i int) (set, first string, caps int)

var plans struct {
	sync.RWMutex
	n  int
	at planAt
}

// RegisterPlans installs the plans the sets consult: n plans, sorted by (set,
// first), read through at. at is called while the sets are built and must not
// allocate or lock; a generated file passes a function that reads a static
// table, so that registering costs no allocation at start-up. n == 0 removes
// the plans. A table that is not sorted is ignored (a plan is only a hint).
//
// It is a method, with builtin types only, so that cobra reaches it through an
// interface assertion and still compiles, and works, against an upstream pflag
// that lacks it. The receiver is unused: the registry is process-wide.
func (*FlagSet) RegisterPlans(n int, at func(i int) (set, first string, caps int)) {
	installPlans(n, at)
}

func installPlans(n int, at planAt) {
	if at == nil || n <= 0 || !plansSorted(n, at) {
		n, at = 0, nil
	}
	plans.Lock()
	plans.n, plans.at = n, at
	plans.Unlock()
}

// plansSorted reports whether the n plans of at are sorted by (set, first).
func plansSorted(n int, at planAt) bool {
	ps, pf, _ := at(0)
	for i := 1; i < n; i++ {
		s, f, _ := at(i)
		if s < ps || (s == ps && f < pf) {
			return false
		}
		ps, pf = s, f
	}
	return true
}

// lookupPlan returns the plan of (set, first). It allocates nothing.
func lookupPlan(set, first string) (flagPlan, bool) {
	plans.RLock()
	defer plans.RUnlock()
	lo, hi := 0, plans.n
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		s, f, _ := plans.at(m)
		if s < set || (s == set && f < first) {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < plans.n {
		if s, f, caps := plans.at(lo); s == set && f == first {
			return flagPlan{Set: s, First: f, Cap: caps}, true
		}
	}
	return flagPlan{}, false
}

// usePlan is called when the first flag the set creates itself, named first
// (normalized), is about to be defined. Flags added from other sets before it
// (cobra merges the persistent flags in) stay where they are.
func (f *FlagSet) usePlan(first NormalizedName) {
	f.planTried = true
	p, ok := lookupPlan(f.name, string(first))
	// p.Cap < 1 is NOT redundant with need > 0 below: Cap - len wraps for
	// Cap = math.MinInt once the set holds a merged flag, and make panics.
	if !ok || p.Cap < 1 || p.Cap > maxPlanCap {
		return
	}
	if need := p.Cap - len(f.formal); need > 0 {
		// One make, not slices.Grow: Grow appends a temporary slice, which the
		// race detector's build really allocates once it outgrows the stack.
		formal := make([]entry, len(f.formal), len(f.formal)+need)
		copy(formal, f.formal)
		f.formal = formal
	}
}
