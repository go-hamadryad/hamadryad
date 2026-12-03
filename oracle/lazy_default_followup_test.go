package oracle

import (
	"fmt"
	"io"
	"sync"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	ucobra "github.com/spf13/cobra"
)

// Review of #32: upstream's throw-away Finds, made with the __complete command
// as a child, leave SuggestionsMinimumDistance at 2 on a leaf root that is given
// a non-flag argument; the fast path must leave it so too.
func TestLazyDefaultCommandsLeafRootSuggestionsDistance(t *testing.T) {
	for _, args := range [][]string{nil, {"foo"}, {"-x", "foo"}, {"help"}, {"--", "foo"}, {"--version"}, {"-v"}} {
		for _, disable := range []bool{false, true} {
			for _, argsFn := range []bool{false, true} {
				u := &ucobra.Command{Use: "p", Version: "1", Run: func(*ucobra.Command, []string) {}}
				h := &hcobra.Command{Use: "p", Version: "1", Run: func(*hcobra.Command, []string) {}}
				u.DisableSuggestions, h.DisableSuggestions = disable, disable
				if argsFn {
					u.Args, h.Args = ucobra.ArbitraryArgs, hcobra.ArbitraryArgs
				}
				u.Flags().BoolP("x", "x", false, "")
				h.Flags().BoolP("x", "x", false, "")
				u.SetOut(io.Discard)
				u.SetErr(io.Discard)
				h.SetOut(io.Discard)
				h.SetErr(io.Discard)
				u.SetArgs(args)
				h.SetArgs(args)
				ue, he := u.Execute(), h.Execute()
				us := fmt.Sprint(ue, u.SuggestionsMinimumDistance, u.SuggestionsFor("fo"), u.Flags().NFlag())
				hs := fmt.Sprint(he, h.SuggestionsMinimumDistance, h.SuggestionsFor("fo"), h.Flags().NFlag())
				if us != hs {
					t.Errorf("args=%v disable=%v argsFn=%v:\nupstream  %s\nhamadryad %s", args, disable, argsFn, us, hs)
				}
			}
		}
	}
}

// A group id that is not defined panics after upstream's throw-away Finds have
// merged the root's persistent flags; the caller who recovers sees them.
func TestLazyDefaultCommandsUndefinedGroupPanic(t *testing.T) {
	for i, args := range [][]string{nil, {"a"}, {"--pf"}, {"a"}, {"--pf"}} {
		u := &ucobra.Command{Use: "p"}
		u.PersistentFlags().Bool("pf", false, "")
		ua := &ucobra.Command{Use: "a", GroupID: "nope", Run: func(*ucobra.Command, []string) {}}
		h := &hcobra.Command{Use: "p"}
		h.PersistentFlags().Bool("pf", false, "")
		ha := &hcobra.Command{Use: "a", GroupID: "nope", Run: func(*hcobra.Command, []string) {}}
		if i >= 3 { // the undefined group is one level down
			ua.GroupID, ha.GroupID = "", ""
			ua.AddCommand(&ucobra.Command{Use: "b", GroupID: "nope", Run: func(*ucobra.Command, []string) {}})
			ha.AddCommand(&hcobra.Command{Use: "b", GroupID: "nope", Run: func(*hcobra.Command, []string) {}})
		}
		u.AddCommand(ua)
		h.AddCommand(ha)
		see := func(run func(), has func() bool) (s string) {
			defer func() { s = fmt.Sprint(recover(), has()) }()
			run()
			return "no panic"
		}
		u.SetArgs(args)
		h.SetArgs(args)
		us := see(func() { _ = u.Execute() }, func() bool { return u.Flags().Lookup("pf") != nil })
		hs := see(func() { _ = h.Execute() }, func() bool { return h.Flags().Lookup("pf") != nil })
		if us != hs {
			t.Errorf("args=%v: upstream %q, hamadryad %q", args, us, hs)
		}
	}
}

// An undefined group id of the default help or completion command panics after
// upstream's throw-away Finds have merged persistent flags (review of #32, F2).
func TestLazyDefaultCommandsUndefinedDefaultCommandGroupPanic(t *testing.T) {
	for _, which := range []string{"help", "completion"} {
		for _, args := range [][]string{{"x"}, {"--pf", "v", "x"}} {
			u := &ucobra.Command{Use: "p"}
			u.PersistentFlags().String("pf", "", "")
			ux := &ucobra.Command{Use: "x", Run: func(*ucobra.Command, []string) {}}
			u.AddCommand(ux)
			h := &hcobra.Command{Use: "p"}
			h.PersistentFlags().String("pf", "", "")
			hx := &hcobra.Command{Use: "x", Run: func(*hcobra.Command, []string) {}}
			h.AddCommand(hx)
			if which == "help" {
				u.SetHelpCommandGroupID("nope")
				h.SetHelpCommandGroupID("nope")
			} else {
				u.SetCompletionCommandGroupID("nope")
				h.SetCompletionCommandGroupID("nope")
			}
			see := func(run func(), found func() string) (s string) {
				defer func() { s = fmt.Sprint(recover(), found()) }()
				run()
				return "no panic"
			}
			u.SetArgs(args)
			h.SetArgs(args)
			us := see(func() { _ = u.Execute() }, func() string {
				return fmt.Sprint(u.Flags().Lookup("pf") != nil, ux.Flags().Lookup("pf") != nil)
			})
			hs := see(func() { _ = h.Execute() }, func() string {
				return fmt.Sprint(h.Flags().Lookup("pf") != nil, hx.Flags().Lookup("pf") != nil)
			})
			if us != hs {
				t.Errorf("%s args=%v: upstream %q, hamadryad %q", which, args, us, hs)
			}
		}
	}
}

// The fast path must hold its gain: disabling it raises these counts.
func TestLazyDefaultCommandsHoldTheGain(t *testing.T) {
	cases := []struct {
		name string
		run  func()
		max  float64
	}{
		{"stamp --hook", func() { d5StampRunOurs("--hook") }, 0},
		{"fwimg --version", func() { d5RunOurs(true, "--version") }, 0},
	}
	for i := range cases {
		cases[i].max = testing.AllocsPerRun(50, cases[i].run)
	}
	want := map[string]float64{"stamp --hook": heldStamp, "fwimg --version": heldVersion}
	for _, c := range cases {
		if c.max > want[c.name] {
			t.Errorf("%s: %v allocations, want at most %v (the fast path is off?)", c.name, c.max, want[c.name])
		}
	}
}

// The copy adds a child while the original executes: the fresh list of the
// fast path keeps the copy off the array Execute writes (upstream: no race, its
// RemoveCommand only reads the shared array). Run with -race.
func TestLazyDefaultCommandsCopyAddDuringExecute(t *testing.T) {
	for round := 0; round < 50; round++ {
		root := d5RootOurs(true)
		root.AddCommand(d5SubOurs("third", 1)) // spare capacity in the shared array
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		root.SetArgs([]string{"--version"})
		cp := *root
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); _ = root.Execute() }()
		go func() { defer wg.Done(); cp.AddCommand(d5SubOurs("theirs", 1)) }()
		wg.Wait()
	}
}
