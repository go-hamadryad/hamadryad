package oracle

import (
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
	"github.com/spf13/cobra"
	"github.com/thediveo/enumflag/v2"
)

// table is one random table, in both spellings.
type table struct {
	ours []flagtypes.Choice[int]
	ids  enumflag.EnumIdentifiers[int]
	help enumflag.Help[int]
	all  []string
}

const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789-_"

func randName(r *rand.Rand, seen map[string]bool) string {
	for {
		n := 1 + r.IntN(8)
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[r.IntN(len(alphabet))]
		}
		if s := string(b); !seen[s] {
			seen[s] = true
			return s
		}
	}
}

// randTable has 1-20 choices of unique lowercase ASCII names, 0-3 aliases
// each; values are 1..n (the zero value stays unmapped).
func randTable(r *rand.Rand) table {
	t := table{ids: enumflag.EnumIdentifiers[int]{}, help: enumflag.Help[int]{}}
	seen := map[string]bool{}
	n := 1 + r.IntN(20)
	for v := 1; v <= n; v++ {
		names := make([]string, 1+r.IntN(4))
		for i := range names {
			names[i] = randName(r, seen)
		}
		h := ""
		if r.IntN(2) == 0 {
			h = "help " + strconv.Itoa(v)
			t.help[v] = h
		}
		t.ours = append(t.ours, flagtypes.Choice[int]{Value: v, Names: names, Help: h})
		t.ids[v] = names
		t.all = append(t.all, names...)
	}
	return t
}

func mutate(r *rand.Rand, name string) string {
	switch r.IntN(12) {
	case 0:
		return strings.ToUpper(name)
	case 1:
		return strings.ToUpper(name[:1]) + name[1:]
	case 2:
		return name[:len(name)-1]
	case 3:
		return name + "x"
	case 4:
		return ""
	case 5:
		return name + "," + name
	case 6:
		return " " + name
	case 7:
		return strings.Replace(name, "k", "\u212a", 1) // KELVIN SIGN
	case 8:
		return strings.Replace(name, "i", "\u0130", 1) // I WITH DOT ABOVE
	case 9:
		return name + "é"
	}
	return name
}

func randArg(r *rand.Rand, t table, list bool) string {
	n := 1
	if list {
		n = 1 + r.IntN(4)
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = mutate(r, t.all[r.IntN(len(t.all))])
	}
	return strings.Join(parts, ",")
}

func nonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return true
		}
	}
	return false
}

// TestDifferentialScalar: enumflag v2.2.1 is the oracle for Enum. The ONLY
// divergence allowed is the documented one: under FoldCase, an argument with a
// non-ASCII letter that enumflag's Unicode ToLower folds onto an ASCII name
// (U+212A to "k", U+0130 to "i") is refused by us and accepted by enumflag.
func TestDifferentialScalar(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	expected := 0
	for round := 0; round < 400; round++ {
		tb := randTable(r)
		for _, fold := range []bool{false, true} {
			mode, sens := flagtypes.Mode(0), enumflag.EnumCaseSensitive
			if fold {
				mode, sens = flagtypes.FoldCase, enumflag.EnumCaseInsensitive
			}
			var ov, ev int
			ours := flagtypes.NewEnum(&ov, 1, tb.ours, "", mode)
			ev = 1 // enumflag takes the current value as the default
			theirs := enumflag.New(&ev, "t", tb.ids, sens)
			if ours.String() != theirs.String() {
				t.Fatalf("default String: %q vs %q", ours.String(), theirs.String())
			}
			for i := 0; i < 60; i++ {
				arg := randArg(r, tb, false)
				beforeO, beforeE := ov, ev
				oe, ee := ours.Set(arg), theirs.Set(arg)
				switch {
				case (oe == nil) == (ee == nil):
				case oe != nil && ee == nil && fold && nonASCII(arg):
					expected++ // the documented U+212A class
					ev = beforeE
				default:
					t.Fatalf("fold=%v arg %q: ours %v, enumflag %v", fold, arg, oe, ee)
				}
				if oe != nil {
					if ov != beforeO {
						t.Fatalf("our value changed on refusal")
					}
					continue
				}
				if ov != ev || ours.String() != theirs.String() {
					t.Fatalf("arg %q: value %d/%q vs %d/%q", arg, ov, ours.String(), ev, theirs.String())
				}
			}
		}
	}
	if expected == 0 {
		t.Fatal("the expected-difference class never occurred: the test cannot see it")
	}
	t.Logf("expected divergences (non-ASCII fold, enumflag accepts): %d", expected)
}

// The expected difference, pinned: U+212A is KELVIN SIGN, which Unicode
// lowercases to 'k'. enumflag accepts it for the name "k"; we refuse.
func TestExpectedDifferenceKelvin(t *testing.T) {
	ids := enumflag.EnumIdentifiers[int]{1: {"k"}}
	var ev, ov int
	theirs := enumflag.New(&ev, "t", ids, enumflag.EnumCaseInsensitive)
	ours := flagtypes.NewEnum(&ov, 0, []flagtypes.Choice[int]{{Value: 1, Names: []string{"k"}}}, "", flagtypes.FoldCase)
	if err := theirs.Set("\u212a"); err != nil || ev != 1 {
		t.Fatalf("enumflag v2.2.1 no longer folds U+212A: %v %d", err, ev)
	}
	if err := ours.Set("\u212a"); err == nil || ov != 0 {
		t.Fatalf("ours accepted U+212A: %v %d", err, ov)
	}
	// Plain ASCII upper case is the same on both sides.
	if err := ours.Set("K"); err != nil || ov != 1 {
		t.Fatalf("ours refused K: %v", err)
	}
}

// TestDifferentialSlice: enumflag's slice (replace on the first Set, merge with
// de-duplication after) is the oracle for EnumSlice, duplicates included.
func TestDifferentialSlice(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for round := 0; round < 400; round++ {
		tb := randTable(r)
		for _, fold := range []bool{false, true} {
			mode, sens := flagtypes.Mode(0), enumflag.EnumCaseSensitive
			if fold {
				mode, sens = flagtypes.FoldCase, enumflag.EnumCaseInsensitive
			}
			var ov, ev []int
			ours := flagtypes.NewEnumSlice(&ov, []int{1}, tb.ours, "", mode)
			ev = []int{1}
			theirs := enumflag.NewSlice(&ev, "t", tb.ids, sens)
			if ours.String() != theirs.String() {
				t.Fatalf("default String: %q vs %q", ours.String(), theirs.String())
			}
			for i := 0; i < 12; i++ {
				arg := randArg(r, tb, true)
				oe, ee := ours.Set(arg), theirs.Set(arg)
				switch {
				case (oe == nil) == (ee == nil):
				case oe != nil && ee == nil && fold && nonASCII(arg):
					// The documented class. enumflag's state diverges from
					// ours from here on: end this pair.
					i = 12
					continue
				default:
					t.Fatalf("fold=%v arg %q: ours %v, enumflag %v", fold, arg, oe, ee)
				}
				if !equalInts(ov, ev) || ours.String() != theirs.String() {
					t.Fatalf("arg %q: %v/%q vs %v/%q", arg, ov, ours.String(), ev, theirs.String())
				}
			}
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestEnumflagDuplicatesPinned pins what the oracle does with duplicates, the
// behaviour EnumSlice copies (value_slice.go:53-66).
func TestEnumflagDuplicatesPinned(t *testing.T) {
	ids := enumflag.EnumIdentifiers[int]{1: {"a"}, 2: {"b"}}
	var ev, ov []int
	theirs := enumflag.NewSlice(&ev, "t", ids, enumflag.EnumCaseSensitive)
	ours := flagtypes.NewEnumSlice(&ov, nil, []flagtypes.Choice[int]{{Value: 1, Names: []string{"a"}}, {Value: 2, Names: []string{"b"}}}, "", 0)
	for _, arg := range []string{"a,a,b", "b,b,a"} {
		if theirs.Set(arg) != nil || ours.Set(arg) != nil {
			t.Fatal("refused")
		}
	}
	if !equalInts(ev, []int{1, 1, 2}) || !equalInts(ov, ev) {
		t.Fatalf("first Set keeps duplicates, later Sets drop them: enumflag %v ours %v", ev, ov)
	}
}

// completionSet runs `__complete` through upstream cobra and returns the
// candidates as a set plus the directive line.
func completionSet(t *testing.T, cmd *cobra.Command, args ...string) ([]string, string) {
	t.Helper()
	var b strings.Builder
	cmd.SetOut(&b)
	cmd.SetErr(&b)
	cmd.SetArgs(append([]string{"__complete"}, args...))
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	var cands []string
	directive := ""
	for _, l := range lines {
		if strings.HasPrefix(l, ":") {
			directive = l
			break
		}
		cands = append(cands, l)
	}
	sort.Strings(cands)
	return cands, directive
}

// Completion candidates as SETS (enumflag's order is random), through the
// real `__complete` of upstream cobra v1.10.2, scalar and slice.
func TestDifferentialCompletion(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for round := 0; round < 60; round++ {
		tb := randTable(r)
		var ov, ev int
		var os, es []int
		oc := &cobra.Command{Use: "d", Run: func(*cobra.Command, []string) {}}
		ec := &cobra.Command{Use: "d", Run: func(*cobra.Command, []string) {}}
		ours := flagtypes.NewEnum(&ov, 1, tb.ours, "", 0)
		theirs := enumflag.New(&ev, "t", tb.ids, enumflag.EnumCaseSensitive)
		oursS := flagtypes.NewEnumSlice(&os, nil, tb.ours, "", 0)
		theirsS := enumflag.NewSlice(&es, "t", tb.ids, enumflag.EnumCaseSensitive)
		oc.Flags().Var(ours, "f", "")
		ec.Flags().Var(theirs, "f", "")
		oc.Flags().Var(oursS, "g", "")
		ec.Flags().Var(theirsS, "g", "")
		if err := oc.RegisterFlagCompletionFunc("f", flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](ours)); err != nil {
			t.Fatal(err)
		}
		if err := oc.RegisterFlagCompletionFunc("g", flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](oursS)); err != nil {
			t.Fatal(err)
		}
		if err := theirs.RegisterCompletion(ec, "f", tb.help); err != nil {
			t.Fatal(err)
		}
		if err := theirsS.RegisterCompletion(ec, "g", tb.help); err != nil {
			t.Fatal(err)
		}
		given := tb.all[r.IntN(len(tb.all))]
		for _, q := range [][]string{{"--f", ""}, {"--g", ""}, {"--g", given + ","}, {"--g", given + ",x"}} {
			oa, od := completionSet(t, oc, q...)
			ea, ed := completionSet(t, ec, q...)
			if strings.Join(oa, "\n") != strings.Join(ea, "\n") || od != ed {
				t.Fatalf("%v:\nours     %q %s\nenumflag %q %s", q, oa, od, ea, ed)
			}
		}
	}
}
