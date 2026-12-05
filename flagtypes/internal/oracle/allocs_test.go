package oracle

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/flagtypes"
	"github.com/spf13/cobra"
	"github.com/thediveo/enumflag/v2"
)

// Registration allocations: constructor + VarP + completion registration on a
// fresh upstream cobra command, minus the same command without the flag. Exact
// counts (testing.AllocsPerRun), not times. Every table is built ONCE outside
// the measured function, as a package-level var would be, except the
// "call-site" row for enumflag, whose map literal is built inside it.

func tableOf(n int) table { return randTable(rand.New(rand.NewPCG(uint64(n), 7))).sized(n) }

// sized trims or pads a random table to exactly n single-name choices.
func (t table) sized(n int) table {
	out := table{ids: enumflag.EnumIdentifiers[int]{}, help: enumflag.Help[int]{}}
	for v := 1; v <= n; v++ {
		name := "name" + string(rune('a'+v%26)) + string(rune('a'+v/26))
		out.ours = append(out.ours, flagtypes.Choice[int]{Value: v, Names: []string{name}, Help: "help"})
		out.ids[v] = []string{name}
		out.help[v] = "help"
		out.all = append(out.all, name)
	}
	return out
}

func baseline() float64 {
	return testing.AllocsPerRun(200, func() {
		cmd := &cobra.Command{Use: "d"}
		_ = cmd.Flags()
	})
}

func TestRegistrationAllocs(t *testing.T) {
	base := baseline()
	t.Logf("baseline (command + flag set, no flag): %.0f", base)
	for _, n := range []int{3, 20} {
		tb := tableOf(n)
		var v int
		var s []int
		ft := testing.AllocsPerRun(200, func() {
			cmd := &cobra.Command{Use: "d"}
			e := flagtypes.NewEnum(&v, 1, tb.ours, "", 0)
			cmd.Flags().Var(e, "f", "usage")
			_ = cmd.RegisterFlagCompletionFunc("f", flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](e))
		}) - base
		fts := testing.AllocsPerRun(200, func() {
			cmd := &cobra.Command{Use: "d"}
			e := flagtypes.NewEnumSlice(&s, nil, tb.ours, "", 0)
			cmd.Flags().Var(e, "f", "usage")
			_ = cmd.RegisterFlagCompletionFunc("f", flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](e))
		}) - base
		pkgMap := tb.ids // built once, as a package-level var is
		efPkg := testing.AllocsPerRun(200, func() {
			cmd := &cobra.Command{Use: "d"}
			e := enumflag.New(&v, "t", pkgMap, enumflag.EnumCaseSensitive)
			cmd.Flags().Var(e, "f", "usage")
			_ = e.RegisterCompletion(cmd, "f", tb.help)
		}) - base
		efPkgS := testing.AllocsPerRun(200, func() {
			cmd := &cobra.Command{Use: "d"}
			e := enumflag.NewSlice(&s, "t", pkgMap, enumflag.EnumCaseSensitive)
			cmd.Flags().Var(e, "f", "usage")
			_ = e.RegisterCompletion(cmd, "f", tb.help)
		}) - base
		efSite := testing.AllocsPerRun(200, func() {
			ids := enumflag.EnumIdentifiers[int]{}
			for i := range tb.ours {
				ids[tb.ours[i].Value] = tb.ours[i].Names
			}
			cmd := &cobra.Command{Use: "d"}
			e := enumflag.New(&v, "t", ids, enumflag.EnumCaseSensitive)
			cmd.Flags().Var(e, "f", "usage")
			_ = e.RegisterCompletion(cmd, "f", tb.help)
		}) - base
		t.Logf("n=%-2d  flagtypes enum %.0f, slice %.0f | enumflag enum (pkg map) %.0f, slice %.0f, enum (map at call site) %.0f",
			n, ft, fts, efPkg, efPkgS, efSite)
		if ft > efPkg {
			t.Errorf("n=%d: flagtypes allocates more than enumflag at registration: %.0f > %.0f", n, ft, efPkg)
		}
		if fts > efPkgS {
			t.Errorf("n=%d: flagtypes slice allocates more than enumflag at registration: %.0f > %.0f", n, fts, efPkgS)
		}
	}
}

// Set: enum scalar allocates nothing on a hit or a refusal-free path.
func TestSetAllocs(t *testing.T) {
	tb := tableOf(20)
	var v int
	e := flagtypes.NewEnum(&v, 1, tb.ours, "", flagtypes.FoldCase)
	// Mixed case, so that folding really runs on every call.
	hit := strings.ToUpper(tb.all[7][:1]) + tb.all[7][1:]
	if hit == tb.all[7] {
		t.Fatalf("%q has no letter to upper-case", hit)
	}
	if err := e.Set(hit); err != nil || v != 8 {
		t.Fatalf("Set(%q): %v", hit, err)
	}
	got := testing.AllocsPerRun(500, func() { _ = e.Set(hit) })
	ef := enumflag.New(&v, "t", tb.ids, enumflag.EnumCaseInsensitive)
	theirs := testing.AllocsPerRun(500, func() { _ = ef.Set(hit) })
	t.Logf("Set hit (fold, 20 choices): flagtypes %.0f, enumflag %.0f", got, theirs)
	if got != 0 {
		t.Errorf("Enum.Set allocates %.0f on a hit", got)
	}
}
