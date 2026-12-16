package oracle

// Flag plans (compile-time tree, slices S1 and S2): the plans generated from a
// tree must change the allocation count and nothing a program can observe.
// Every case runs the same argv on the same tree with and without the plans and
// compares stdout, stderr, the error and what the tree reports afterwards.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
)

type planRun struct{ out, err, result, flags string }

// planRunOnce builds a tree with newRoot, optionally mutates it, runs args
// (and again after a second mutation) and returns everything observable.
func planRunOnce(newRoot func() *ours.Command, mutate func(*ours.Command), args ...string) (r planRun) {
	defer func() {
		if p := recover(); p != nil {
			r.result += fmt.Sprintf("panic: %v", p)
		}
	}()
	root := newRoot()
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	if mutate != nil {
		mutate(root)
	}
	root.SetArgs(args)
	err := root.Execute()
	r.result = fmt.Sprint(err)
	if mutate != nil { // a tree mutated after it has run
		mutate(root)
		root.SetArgs(args)
		r.result += "/" + fmt.Sprint(root.Execute())
	}
	var fl strings.Builder
	for _, c := range append([]*ours.Command{root}, root.Commands()...) {
		fmt.Fprintf(&fl, "[%s] %s\n%s\n%s\n", c.CommandPath(), c.LocalFlags().FlagUsages(), c.PersistentFlags().FlagUsages(), c.InheritedFlags().FlagUsages())
	}
	r.out, r.err, r.flags = out.String(), errb.String(), fl.String()
	return r
}

func TestPlansChangeNothingObservable(t *testing.T) {
	newRoot := func() *ours.Command { return d5RootOurs(true) }
	p, err := ours.GeneratePrebuilt(newRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Plans) == 0 {
		t.Fatal("no plans generated")
	}
	var mutations = map[string]func(*ours.Command){
		"none": nil,
		"flag added to the root, after the plan is full": func(c *ours.Command) {
			if c.Flags().Lookup("late") == nil {
				c.Flags().Bool("late", false, "late flag")
			}
		},
		"flags added to a subcommand": func(c *ours.Command) {
			for _, s := range c.Commands() {
				if s.Name() == "info" && s.Flags().Lookup("late") == nil {
					s.Flags().String("late", "x", "late flag")
				}
			}
		},
		"persistent flag added": func(c *ours.Command) {
			if c.PersistentFlags().Lookup("pers") == nil {
				c.PersistentFlags().Int("pers", 3, "persistent")
			}
		},
		"Use changed": func(c *ours.Command) { c.Use = "renamed [flags]" },
		"a foreign flag set merged in": func(c *ours.Command) {
			if c.Flags().Lookup("version") != nil && c.Flags().Lookup("x-merged") == nil {
				c.Flags().AddFlagSet(c.PersistentFlags())
				c.Flags().Bool("x-merged", false, "m")
			}
		},
		"flags reset": func(c *ours.Command) { c.ResetFlags(); c.Flags().Bool("version", false, "v") },
		"redefinition panics": func(c *ours.Command) {
			if c.Flags().Lookup("dup") == nil {
				c.Flags().Bool("dup", false, "d")
			}
			c.Flags().Bool("dup", false, "d")
		},
	}
	argvs := [][]string{
		nil, {"--help"}, {"--version"}, {"info", "x"}, {"info", "--help"}, {"verify", "--help"},
		{"verify", "--nope"}, {"--nope"}, {"-z"}, {"help", "info"}, {"completion", "bash"},
		{"completion", "zsh", "--no-descriptions"}, {"__complete", ""}, {"__complete", "info", ""},
		{"__complete", "--"}, {"--output"}, {"--late"}, {"info", "--late", "y", "x"},
	}
	for mname, mutate := range mutations {
		for _, args := range argvs {
			ours.RegisterPrebuilt(nil)
			want := planRunOnce(newRoot, mutate, args...)
			ours.RegisterPrebuilt(p)
			got := planRunOnce(newRoot, mutate, args...)
			ours.RegisterPrebuilt(nil)
			if got != want {
				t.Errorf("mutation %q, args %q: output differs with the plans:\n%+v\nwant\n%+v", mname, args, got, want)
			}
		}
	}
}

// A plan of one program carried by another one: sets that share a name and a
// first flag but differ later.
func TestPlansOfAnotherTreeAreHarmless(t *testing.T) {
	stamp, err := ours.GeneratePrebuilt(d5StampOurs)
	if err != nil {
		t.Fatal(err)
	}
	newRoot := func() *ours.Command { return d5RootOurs(true) }
	for _, args := range [][]string{{"--help"}, {"--version"}, {"info", "x"}} {
		ours.RegisterPrebuilt(nil)
		want := planRunOnce(newRoot, nil, args...)
		ours.RegisterPrebuilt(stamp)
		got := planRunOnce(newRoot, nil, args...)
		ours.RegisterPrebuilt(nil)
		if got != want {
			t.Errorf("args %q differ under another tree's plans", args)
		}
	}
}

// TestPlansAllocations pins the allocation counts of the design5 trees with and
// without plans. The "without" column must equal TestDesign5Allocs's.
func TestPlansAllocations(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector changes the allocations the runtime counts")
	}
	fw := func() *ours.Command { return d5RootOurs(true) }
	rows := []struct {
		name                                string
		tree                                func() *ours.Command
		run                                 func()
		without, tablesOnly, plansOnly, wth float64
	}{
		{"build(sub)", fw, func() { _ = d5RootOurs(true) }, 105, 105, 92, 92},
		{"--version(sub)", fw, func() { d5RunOurs(true, "--version") }, 127, 127, 114, 114},
		{"--help(sub)", fw, func() { d5RunOurs(true, "--help") }, 505, 192, 492, 179},
		{"info x(sub)", fw, func() { d5RunOurs(true, "info", "x") }, 131, 131, 118, 118},
		{"stamp build", d5StampOurs, func() { _ = d5StampOurs() }, 23, 23, 20, 20},
		{"stamp --pretool", d5StampOurs, func() { d5StampRunOurs("--pretool") }, 46, 46, 43, 43},
	}
	for _, r := range rows {
		p, err := ours.GeneratePrebuilt(r.tree)
		if err != nil {
			t.Fatal(err)
		}
		ours.RegisterPrebuilt(nil)
		without := testing.AllocsPerRun(100, r.run)
		ours.RegisterPrebuilt(&ours.Prebuilt{Format: ours.PrebuiltFormat, Commands: p.Commands}) // hamadryad v0.7.0 tables
		tablesOnly := testing.AllocsPerRun(100, r.run)
		ours.RegisterPrebuilt(&ours.Prebuilt{Format: ours.PrebuiltFormat, Plans: p.Plans})
		plansOnly := testing.AllocsPerRun(100, r.run)
		ours.RegisterPrebuilt(p)
		with := testing.AllocsPerRun(100, r.run)
		ours.RegisterPrebuilt(nil)
		t.Logf("PLAN %-16s without=%4.0f tables-only=%4.0f plans-only=%4.0f tables+plans=%4.0f", r.name, without, tablesOnly, plansOnly, with)
		if without != r.without || tablesOnly != r.tablesOnly || plansOnly != r.plansOnly || with != r.wth {
			t.Errorf("%s: allocations %.0f / %.0f / %.0f / %.0f, pinned %.0f / %.0f / %.0f / %.0f", r.name, without, tablesOnly, plansOnly, with, r.without, r.tablesOnly, r.plansOnly, r.wth)
		}
	}
}

// FuzzCorruptedPlans edits a correct set of plans at random (rename, wrong
// sizes, dropped entries, entries moved to another set) and requires every
// run to equal the run without plans.
func FuzzCorruptedPlans(f *testing.F) {
	f.Add([]byte{}, uint8(0))
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8}, uint8(1))
	f.Add([]byte{255, 0, 255, 0, 128, 64, 32, 16, 8, 4}, uint8(2))
	newRoot := func() *ours.Command { return d5RootOurs(true) }
	good, err := ours.GeneratePrebuilt(newRoot)
	if err != nil {
		f.Fatal(err)
	}
	argvs := [][]string{{"--help"}, {"--version"}, {"info", "x"}, {"verify", "--help"}, {"completion", "bash"}, {"--bogus"}}
	f.Fuzz(func(t *testing.T, edits []byte, which uint8) {
		plans := append([]ours.FlagPlan(nil), good.Plans...)
		for i, e := range edits {
			if len(plans) == 0 {
				break
			}
			k := (i + int(which)) % len(plans)
			switch e % 7 {
			case 0:
				plans[k].Cap += int(e)
			case 1:
				plans[k].Cap = int(e) - 128
			case 2:
				plans[k].Cap = int(e) * 100000
			case 3:
				plans[k].Set = plans[(k+1)%len(plans)].Set
			case 4:
				plans[k].First += "x"
			case 5:
				plans = append(plans[:k], plans[k+1:]...)
			case 6:
				plans[k], plans[0] = plans[0], plans[k]
			}
		}
		for _, args := range argvs {
			ours.RegisterPrebuilt(nil)
			want := planRunOnce(newRoot, nil, args...)
			ours.RegisterPrebuilt(&ours.Prebuilt{Format: ours.PrebuiltFormat, Plans: plans})
			got := planRunOnce(newRoot, nil, args...)
			ours.RegisterPrebuilt(nil)
			if got != want {
				t.Fatalf("args %q: output differs under edited plans %+v", args, plans)
			}
		}
	})
}
