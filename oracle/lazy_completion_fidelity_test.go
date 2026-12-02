package oracle

// Differential probes of the lazy completion shells against upstream, from the
// adversarial review of #24 (opus): resets, copies, sorting toggles, walks.

import (
	"bytes"
	"strings"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	hpflag "github.com/go-hamadryad/hamadryad/pflag"
	ucobra "github.com/spf13/cobra"
	upflag "github.com/spf13/pflag"
)

func lazyUTree(use string) (*ucobra.Command, *ucobra.Command) {
	r := &ucobra.Command{Use: use}
	r.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
	r.InitDefaultCompletionCmd()
	c, _, _ := r.Find([]string{"completion"})
	return r, c
}

func lazyHTree(use string) (*hcobra.Command, *hcobra.Command) {
	r := &hcobra.Command{Use: use}
	r.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
	r.InitDefaultCompletionCmd()
	c, _, _ := r.Find([]string{"completion"})
	return r, c
}

func lazyHelp(t *testing.T, name string, u *ucobra.Command, h *hcobra.Command) {
	t.Helper()
	var uo, ho bytes.Buffer
	u.SetOut(&uo)
	h.SetOut(&ho)
	_ = u.Help()
	_ = h.Help()
	if uo.String() != ho.String() {
		t.Errorf("%s help differs:\nupstream:\n%s\nhamadryad:\n%s", name, uo.String(), ho.String())
	}
}

// After the first read, ResetCommands then AddCommand of a help-topic child:
// upstream's ResetCommands keeps commandsMax* (left by the shells' AddCommand),
// so the child's CommandPathPadding is the shells' longest path.
func TestLazyCompletionResetAfterReadKeepsPathPadding(t *testing.T) {
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	_, _ = uc.Commands(), hc.Commands() // first read
	uc.ResetCommands()
	hc.ResetCommands()
	ux := &ucobra.Command{Use: "x", Short: "topic"}
	hx := &hcobra.Command{Use: "x", Short: "topic"}
	uc.AddCommand(ux)
	hc.AddCommand(hx)
	if a, b := ux.CommandPathPadding(), hx.CommandPathPadding(); a != b {
		t.Errorf("CommandPathPadding: upstream %d, hamadryad %d", a, b)
	}
	lazyHelp(t, "completion", uc, hc)
}

// Same, reset before any read of the children.
func TestLazyCompletionResetBeforeReadKeepsPathPadding(t *testing.T) {
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	uc.ResetCommands()
	hc.ResetCommands()
	ux := &ucobra.Command{Use: "x", Short: "topic"}
	hx := &hcobra.Command{Use: "x", Short: "topic"}
	uc.AddCommand(ux)
	hc.AddCommand(hx)
	if a, b := ux.CommandPathPadding(), hx.CommandPathPadding(); a != b {
		t.Errorf("CommandPathPadding: upstream %d, hamadryad %d", a, b)
	}
	lazyHelp(t, "completion", uc, hc)
}

// A copy taken by value, reset, then given a help-topic child.
func TestLazyCompletionCopyResetKeepsPathPadding(t *testing.T) {
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	_, _ = uc.Commands(), hc.Commands()
	ucp, hcp := *uc, *hc
	ucp.ResetCommands()
	hcp.ResetCommands()
	ux := &ucobra.Command{Use: "x", Short: "topic"}
	hx := &hcobra.Command{Use: "x", Short: "topic"}
	ucp.AddCommand(ux)
	hcp.AddCommand(hx)
	if a, b := ux.CommandPathPadding(), hx.CommandPathPadding(); a != b {
		t.Errorf("CommandPathPadding: upstream %d, hamadryad %d", a, b)
	}
}

// Sorting toggled around the first read; copy taken before.
func TestLazyCompletionSortingToggle(t *testing.T) {
	defer func(u, h bool) { ucobra.EnableCommandSorting, hcobra.EnableCommandSorting = u, h }(ucobra.EnableCommandSorting, hcobra.EnableCommandSorting)
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	ucp, hcp := *uc, *hc
	for i, s := range []bool{false, true, false} {
		ucobra.EnableCommandSorting, hcobra.EnableCommandSorting = s, s
		if a, b := names(uc.Commands()), names(hc.Commands()); a != b {
			t.Errorf("step %d owner: upstream %q, hamadryad %q", i, a, b)
		}
		if a, b := names(ucp.Commands()), names(hcp.Commands()); a != b {
			t.Errorf("step %d copy: upstream %q, hamadryad %q", i, a, b)
		}
	}
}

// DebugFlags walk order before any Commands().
func TestLazyCompletionDebugFlagsUnsorted(t *testing.T) {
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	var uo, ho bytes.Buffer
	uc.SetOut(&uo)
	hc.SetOut(&ho)
	uc.DebugFlags()
	hc.DebugFlags()
	if uo.String() != ho.String() {
		t.Errorf("DebugFlags:\nupstream:\n%s\nhamadryad:\n%s", uo.String(), ho.String())
	}
}

// Global normalization set on the root after init, before the first read.
func TestLazyCompletionNormAfterInit(t *testing.T) {
	ur, uc := lazyUTree("app")
	hr, hc := lazyHTree("app")
	un := func(f *upflag.FlagSet, n string) upflag.NormalizedName {
		return upflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
	}
	hn := func(f *hpflag.FlagSet, n string) hpflag.NormalizedName {
		return hpflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
	}
	ur.SetGlobalNormalizationFunc(un)
	hr.SetGlobalNormalizationFunc(hn)
	ub, hb := uc.Commands()[0], hc.Commands()[0]
	if a, b := ub.Flags().Lookup("no_descriptions") != nil, hb.Flags().Lookup("no_descriptions") != nil; a != b {
		t.Errorf("normalized lookup: upstream %v, hamadryad %v", a, b)
	}
}

// Copy taken before the first read; owner removes a shell; copy's view.
func TestLazyCompletionOwnerRemoveThenCopyHelp(t *testing.T) {
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	ucp, hcp := *uc, *hc
	uc.RemoveCommand(uc.Commands()[0])
	hc.RemoveCommand(hc.Commands()[0])
	if a, b := names(ucp.Commands()), names(hcp.Commands()); a != b {
		t.Errorf("copy: upstream %q, hamadryad %q", a, b)
	}
	lazyHelp(t, "copy", &ucp, &hcp)
	lazyHelp(t, "owner", uc, hc)
}

// __complete output for the shells, with sorting on and off, on fresh trees.
func TestLazyCompletionCompleteShells(t *testing.T) {
	defer func(u, h bool) { ucobra.EnableCommandSorting, hcobra.EnableCommandSorting = u, h }(ucobra.EnableCommandSorting, hcobra.EnableCommandSorting)
	for _, s := range []bool{true, false} {
		ucobra.EnableCommandSorting, hcobra.EnableCommandSorting = s, s
		ur := &ucobra.Command{Use: "app"}
		ur.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
		hr := &hcobra.Command{Use: "app"}
		hr.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
		var uo, ho bytes.Buffer
		ur.SetOut(&uo)
		hr.SetOut(&ho)
		ur.SetArgs([]string{"__complete", "completion", ""})
		hr.SetArgs([]string{"__complete", "completion", ""})
		_ = ur.Execute()
		_ = hr.Execute()
		if uo.String() != ho.String() {
			t.Errorf("sorting=%v:\nupstream:\n%s\nhamadryad:\n%s", s, uo.String(), ho.String())
		}
		uc, _, _ := ur.Traverse([]string{"completion", "zsh"})
		hc, _, _ := hr.Traverse([]string{"completion", "zsh"})
		if uc.CommandPath() != hc.CommandPath() {
			t.Errorf("Traverse: upstream %q, hamadryad %q", uc.CommandPath(), hc.CommandPath())
		}
	}
}

// Copy taken after the owner's sorted read; the copy adds then is helped.
func TestLazyCompletionCopyAfterSortedReadAdds(t *testing.T) {
	_, uc := lazyUTree("app")
	_, hc := lazyHTree("app")
	_, _ = uc.Commands(), hc.Commands()
	ucp, hcp := *uc, *hc
	ucp.AddCommand(&ucobra.Command{Use: "aaa-long-name", Short: "t"})
	hcp.AddCommand(&hcobra.Command{Use: "aaa-long-name", Short: "t"})
	if a, b := names(ucp.Commands()), names(hcp.Commands()); a != b {
		t.Errorf("copy: upstream %q, hamadryad %q", a, b)
	}
	if a, b := names(uc.Commands()), names(hc.Commands()); a != b {
		t.Errorf("owner: upstream %q, hamadryad %q", a, b)
	}
	lazyHelp(t, "copy", &ucp, &hcp)
	lazyHelp(t, "owner", uc, hc)
}

// Root renamed after init, before first read: shells' help.
func TestLazyCompletionRenameRootBeforeRead(t *testing.T) {
	ur, uc := lazyUTree("app")
	hr, hc := lazyHTree("app")
	ur.Use, hr.Use = "a-much-longer-name", "a-much-longer-name"
	ux := &ucobra.Command{Use: "x", Short: "topic"}
	hx := &hcobra.Command{Use: "x", Short: "topic"}
	uc.AddCommand(ux)
	hc.AddCommand(hx)
	lazyHelp(t, "completion", uc, hc)
}
