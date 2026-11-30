package oracle

// Direct API probes for behaviour that Execute cannot show: the usage function
// error comes back from Usage(), RemoveCommand recomputes the column widths,
// and DebugFlags writes through SetOut.

import (
	"fmt"
	"strings"
	"testing"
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
