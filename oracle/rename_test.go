package oracle

import (
	"fmt"
	"io"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

// renameSet is the part of a FlagSet the rename scripts use; S is the FlagSet
// pointer itself, N its NormalizedName and F its Flag.
type renameSet[N ~string, F any, S any] interface {
	StringP(name, shorthand, value, usage string) *string
	SetNormalizeFunc(func(S, string) N)
	AddFlag(*F)
	AddFlagSet(S)
	Lookup(string) *F
	ShorthandLookup(string) *F
	VisitAll(func(*F))
	Visit(func(*F))
	Parse([]string) error
	Changed(string) bool
	Set(name, value string) error
	MarkHidden(string) error
	HasAvailableFlags() bool
	NFlag() int
	SetOutput(io.Writer)
	FlagUsages() string
}

// renameScript drives flag sets through every way a flag's Name can part from
// the name a set registered it with, and returns what a caller sees.
func renameScript[N ~string, F any, S renameSet[N, F, S]](n int, newSet func(string) S, name func(*F) *string, usage func(*F) string) string {
	var log strings.Builder
	dash := func(_ S, s string) N { return N(strings.ReplaceAll(s, "_", "-")) }
	see := func(what string, f *F) {
		if f == nil {
			fmt.Fprintf(&log, "%s: nil\n", what)
			return
		}
		fmt.Fprintf(&log, "%s: %s (%s)\n", what, *name(f), usage(f))
	}
	define := func(s S, flag string) {
		defer func() { fmt.Fprintf(&log, "define %s: %v\n", flag, recover()) }()
		s.StringP(flag, "", "", "late")
	}
	state := func(what string, s S) {
		fmt.Fprintf(&log, "%s: %d set, available %v\n", what, s.NFlag(), s.HasAvailableFlags())
		s.VisitAll(func(f *F) { see(" all", f) })
		s.Visit(func(f *F) { see(" set", f) })
		log.WriteString(s.FlagUsages())
	}
	fill := func(set string) S {
		s := newSet(set)
		s.SetOutput(io.Discard)
		for i := range n {
			s.StringP(fmt.Sprintf("log_%03d", i), "", "", fmt.Sprint("flag ", i))
		}
		return s
	}

	// another set renames the flags they share
	a, b := fill("a"), newSet("b")
	b.SetOutput(io.Discard)
	b.SetNormalizeFunc(dash)
	b.AddFlagSet(a)
	for _, s := range []S{a, b} {
		see("shared log_001", s.Lookup("log_001"))
		see("shared log-001", s.Lookup("log-001"))
	}
	fmt.Fprintln(&log, "a parse:", a.Parse([]string{"--log_002=x"}), a.Changed("log_002"), b.Changed("log_002"))
	fmt.Fprintln(&log, "a parse:", a.Parse([]string{"--log-002=x"}))
	fmt.Fprintln(&log, "b set:", b.Set("log_000", "y"))
	define(a, "log_003")
	define(a, "log-003")
	define(b, "log_003")
	state("a", a)
	state("b", b)
	a.SetNormalizeFunc(dash)
	state("a normalized", a)

	// the caller writes Name
	w := fill("w")
	*name(w.Lookup("log_001")) = "other"
	see("written log_001", w.Lookup("log_001"))
	see("written other", w.Lookup("other"))
	fmt.Fprintln(&log, "w set:", w.Set("log_001", "x"))
	state("w", w)
	w.SetNormalizeFunc(dash)
	state("w normalized", w)

	// a renamed flag takes the name of one that had it
	for _, order := range [][2]string{{"a_b", "a-b"}, {"a-b", "a_b"}} {
		c := fill("c")
		c.StringP(order[0], "x", "", "first")
		c.StringP(order[1], "y", "", "second")
		fmt.Fprintln(&log, "c set:", c.Set("a_b", "1"))
		c.SetNormalizeFunc(dash)
		see("collision", c.Lookup("a_b"))
		see("collision x", c.ShorthandLookup("x"))
		see("collision y", c.ShorthandLookup("y"))
		state("c", c)
		c.SetNormalizeFunc(func(_ S, s string) N { return N(strings.ReplaceAll(s, "-", ".")) })
		state("c again", c)
	}

	// a set knows one flag by two names, which then become one
	d, e := fill("d"), newSet("e")
	e.SetOutput(io.Discard)
	e.AddFlagSet(d)
	e.SetNormalizeFunc(dash)
	d.AddFlagSet(e)
	state("two names", d)
	fmt.Fprintln(&log, "d set:", d.Set("log_001", "x"))
	d.SetNormalizeFunc(dash)
	state("one name", d)

	// the name a flag gave up is free again
	d.SetNormalizeFunc(func(_ S, s string) N { return N(s) })
	see("given up", d.Lookup("log_002"))
	define(d, "log_002")
	see("taken again", d.Lookup("log_002"))
	state("d", d)

	// only the flag that lost its name is visible
	h := newSet("h")
	h.StringP("a_b", "", "", "first")
	h.StringP("a-b", "", "", "second")
	fmt.Fprintln(&log, "hide:", h.MarkHidden("a_b"))
	h.SetNormalizeFunc(dash)
	state("h", h)

	// a set flag loses its name to another, comes back under a new one and is
	// renamed there: it stays set under the name it was set by
	k := newSet("k")
	for _, s := range []string{"b", "m", "w"} {
		k.StringP(s, "", "", "was "+s)
	}
	f := k.Lookup("b")
	fmt.Fprintln(&log, "k set:", k.Set("b", "1"), k.Set("m", "1"))
	rename := func(from, to string) func(S, string) N {
		return func(_ S, s string) N {
			if s == from {
				return N(to)
			}
			return N(s)
		}
	}
	k.SetNormalizeFunc(rename("w", "b"))
	*name(f) = "y"
	k.AddFlag(f)
	k.SetNormalizeFunc(rename("y", "z"))
	state("k", k)
	return log.String()
}

// TestRenamedFlags covers flags whose Name is no longer the one a set knows
// them by, on both sides of the size where a set gets an index.
func TestRenamedFlags(t *testing.T) {
	for _, n := range []int{4, 8, 9, 20, 62, 63, 64, 65, 100} {
		want := renameScript(n,
			func(s string) *upstream.FlagSet { return upstream.NewFlagSet(s, upstream.ContinueOnError) },
			func(f *upstream.Flag) *string { return &f.Name },
			func(f *upstream.Flag) string { return f.Usage })
		got := renameScript(n,
			func(s string) *ours.FlagSet { return ours.NewFlagSet(s, ours.ContinueOnError) },
			func(f *ours.Flag) *string { return &f.Name },
			func(f *ours.Flag) string { return f.Usage })
		if got == want {
			continue
		}
		g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
		for i := range min(len(g), len(w)) {
			if g[i] != w[i] {
				t.Errorf("%d flags, line %d after %q:\n ours     %s\n upstream %s", n, i, w[max(i-1, 0)], g[i], w[i])
				break
			}
		}
	}
}
