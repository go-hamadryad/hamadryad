package oracle

// Direct API probes for behaviour that Execute cannot show: the usage function
// error comes back from Usage(), RemoveCommand recomputes the column widths,
// and DebugFlags writes through SetOut.

import (
	"fmt"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

func TestCobraUsageFuncError(t *testing.T) {
	var l strings.Builder
	u := ubuild(customTree("usagefuncerr")(), &l)
	o := obuild(customTree("usagefuncerr")(), &l)
	ue, oe := u.Usage(), o.Usage()
	if fmt.Sprint(ue) != fmt.Sprint(oe) || ue == nil {
		t.Errorf("Usage error: upstream %v, ours %v", ue, oe)
	}
	// The sub commands inherit the usage function through their parents.
	uc, _, _ := u.Find([]string{"run"})
	oc, _, _ := o.Find([]string{"run"})
	if fmt.Sprint(uc.Usage()) != fmt.Sprint(oc.Usage()) || uc.Usage() == nil {
		t.Errorf("inherited Usage error: upstream %v, ours %v", uc.Usage(), oc.Usage())
	}
}

// The default usage function returns the template error after printing it to
// the error stream (UsageString would exit the process, so Usage is called).
func TestCobraBadUsageTemplate(t *testing.T) {
	var l strings.Builder
	u := ubuild(customTree("badusagetmpl")(), &l)
	o := obuild(customTree("badusagetmpl")(), &l)
	var ue, oe strings.Builder
	u.SetErr(&ue)
	o.SetErr(&oe)
	uerr, oerr := u.Usage(), o.Usage()
	if uerr == nil || fmt.Sprint(uerr) != fmt.Sprint(oerr) || ue.String() != oe.String() || ue.Len() == 0 {
		t.Errorf("bad usage template: upstream %v %q, ours %v %q", uerr, ue.String(), oerr, oe.String())
	}
}

func TestCobraAddCommandToItself(t *testing.T) {
	var l strings.Builder
	u := ubuild(&cspec{use: "x"}, &l)
	o := obuild(&cspec{use: "x"}, &l)
	pick := func(f func()) (msg string) {
		defer func() { msg = fmt.Sprint(recover()) }()
		f()
		return "no panic"
	}
	um := pick(func() { u.AddCommand(u) })
	om := pick(func() { o.AddCommand(o) })
	if um != om || um == "no panic" {
		t.Errorf("AddCommand(self): upstream %q, ours %q", um, om)
	}
}

// Flag looks a name up on a command that has not merged its persistent flags
// yet, so the climb to the parents is what finds it.
func TestCobraFlagLookupOnFreshCommands(t *testing.T) {
	var walk func(u *upstream.Command, o *ours.Command, sc string)
	walk = func(u *upstream.Command, o *ours.Command, sc string) {
		for _, n := range probeFlagNames {
			uf, of := u.Flag(n), o.Flag(n)
			if (uf == nil) != (of == nil) || (uf != nil && uf.Name != of.Name) {
				t.Errorf("%s: %s Flag(%q): upstream %v, ours %v", sc, u.CommandPath(), n, uf != nil, of != nil)
			}
		}
		uc, oc := u.Commands(), o.Commands()
		for i := range uc {
			walk(uc[i], oc[i], sc)
		}
	}
	var l strings.Builder
	for _, sc := range cscenarios {
		if strings.Contains(sc.name, "-bad") || strings.Contains(sc.name, "panic") {
			continue
		}
		walk(ubuild(sc.tree(), &l), obuild(sc.tree(), &l), sc.name)
	}
}

func TestCobraRemoveCommandKeepsWidths(t *testing.T) {
	var l strings.Builder
	u := ubuild(customTree()(), &l)
	o := obuild(customTree()(), &l)
	uk, _, _ := u.Find([]string{"topic"})
	ok, _, _ := o.Find([]string{"topic"})
	u.RemoveCommand(uk)
	o.RemoveCommand(ok)
	if got, want := o.UsageString(), u.UsageString(); got != want {
		t.Errorf("after RemoveCommand(topic):\n--- upstream\n%s\n--- ours\n%s", want, got)
	}
	// The widths themselves: the last command in insertion order is short.
	uc, oc := u.Commands()[0], o.Commands()[0]
	if got, want := fmt.Sprint(oc.UsagePadding(), oc.CommandPathPadding(), oc.NamePadding()), fmt.Sprint(uc.UsagePadding(), uc.CommandPathPadding(), uc.NamePadding()); got != want {
		t.Errorf("paddings after RemoveCommand(topic): upstream %s, ours %s", want, got)
	}
}

func TestCobraRemoveCommand(t *testing.T) {
	var l strings.Builder
	u := ubuild(customTree()(), &l)
	o := obuild(customTree()(), &l)
	uk, _, _ := u.Find([]string{"topic"})
	ok, _, _ := o.Find([]string{"topic"})
	ur, _, _ := u.Find([]string{"deeply-nested-command-with-a-long-name"})
	or, _, _ := o.Find([]string{"deeply-nested-command-with-a-long-name"})
	stranger := ubuild(&cspec{use: "stranger-with-a-long-name"}, &l)
	ostranger := obuild(&cspec{use: "stranger-with-a-long-name"}, &l)
	before := u.UsageString() + "|" + o.UsageString()
	u.RemoveCommand(stranger, uk, ur)
	o.RemoveCommand(ostranger, ok, or)
	if got, want := o.UsageString(), u.UsageString(); got != want {
		t.Errorf("after RemoveCommand:\n--- upstream\n%s\n--- ours\n%s", want, got)
	}
	if u.UsageString()+"|"+o.UsageString() == before {
		t.Error("RemoveCommand changed nothing")
	}
	if len(u.Commands()) != len(o.Commands()) {
		t.Errorf("commands: %d vs %d", len(u.Commands()), len(o.Commands()))
	}
	u.RemoveCommand()
	o.RemoveCommand()
	u.ResetCommands()
	o.ResetCommands()
	if got, want := o.UsageString(), u.UsageString(); got != want {
		t.Errorf("after ResetCommands:\n--- upstream\n%s\n--- ours\n%s", want, got)
	}
}

func TestCobraDebugFlags(t *testing.T) {
	var l strings.Builder
	u := ubuild(traverseTree(), &l)
	o := obuild(traverseTree(), &l)
	var ub, ob, ue, oe strings.Builder
	u.SetOut(&ub)
	o.SetOut(&ob)
	u.DebugFlags()
	o.DebugFlags()
	if ub.String() != ob.String() || ub.Len() == 0 {
		t.Errorf("DebugFlags out differs\n--- upstream\n%s\n--- ours\n%s", ub.String(), ob.String())
	}
	// After a run the persistent flags are merged into the local flag sets,
	// which DebugFlags marks [LP], and a bad flag fills flagErrorBuf.
	for _, av := range [][]string{{"mid", "leaf", "-c", "2"}, {"mid", "--nosuch"}, {"plain"}} {
		u2 := ubuild(traverseTree(), &l)
		o2 := obuild(traverseTree(), &l)
		var scratch strings.Builder
		u2.SetOut(&scratch)
		o2.SetOut(&scratch)
		u2.SetErr(&ue)
		o2.SetErr(&oe)
		u2.SetArgs(av)
		o2.SetArgs(av)
		_ = u2.Execute()
		_ = o2.Execute()
		ue.Reset()
		oe.Reset()
		ub.Reset()
		ob.Reset()
		u2.SetOut(&ub)
		o2.SetOut(&ob)
		u2.DebugFlags()
		o2.DebugFlags()
		if ub.String() != ob.String() || ub.Len() == 0 {
			t.Errorf("DebugFlags after %v differs\n--- upstream\n%s\n--- ours\n%s", av, ub.String(), ob.String())
		}
	}
}
