package cobra

import (
	"io"
	"sync"
	"testing"
)

// Issue #22: a copy of the completion command taken by value while another
// goroutine makes the first read of its children read the fields that read was
// writing. The first read now writes no Command, as upstream's reads, which
// found the shells already added. Run with -race.
func TestCopyDuringFirstReadDoesNotRace(t *testing.T) {
	for round := 0; round < 20; round++ {
		root := &Command{Use: "root", Run: func(*Command, []string) {}}
		root.AddCommand(&Command{Use: "mid", Run: func(*Command, []string) {}})
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		root.SetArgs([]string{"mid"})
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		comp := completionOf(root)
		if comp.lazy == nil || comp.lazy.built.Load() {
			t.Fatal("no unbuilt lazy completion command")
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		// The first read of the children and of the shells' paddings. Not Find:
		// it initialises the flag sets on a read, as upstream's does, which
		// races with a copy in upstream too.
		go func() {
			defer wg.Done()
			<-start
			kids := comp.Commands()
			if len(kids) != 4 || !comp.HasAvailableSubCommands() {
				t.Errorf("%d shells, want 4", len(kids))
				return
			}
			for _, k := range kids {
				_ = k.UsagePadding() + k.CommandPathPadding() + k.NamePadding()
			}
		}()
		go func() { // the copy, taken during that read
			defer wg.Done()
			<-start
			cp := *comp
			if n := len(cp.Commands()); n != 4 {
				t.Errorf("the copy has %d shells, want 4", n)
			}
		}()
		close(start)
		wg.Wait()
	}
}

// Once built, reading the shells of a lazy command (owner or copy) hands out
// the shared list: no allocation per read, as upstream's read of its list.
func TestLazyKidsReadDoesNotAllocate(t *testing.T) {
	root := &Command{Use: "root", Run: func(*Command, []string) {}}
	root.AddCommand(&Command{Use: "mid", Run: func(*Command, []string) {}})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"mid"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	comp := completionOf(root)
	cp := *comp
	if len(comp.kids()) != 4 || len(cp.Commands()) != 4 {
		t.Fatal("want 4 shells")
	}
	if n := testing.AllocsPerRun(100, func() { _ = comp.kids(); _ = cp.Commands() }); n != 0 {
		t.Errorf("%v allocations per read, want 0", n)
	}
}

// The shells' paddings are those upstream's AddCommand left on the completion
// command, before and after the owner is written to (which gives it its own
// children and lengths).
func TestLazyShellsPaddingMatchesEagerAdd(t *testing.T) {
	root := &Command{Use: "root", Run: func(*Command, []string) {}}
	root.AddCommand(&Command{Use: "mid", Run: func(*Command, []string) {}})
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"mid"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	comp := completionOf(root)
	ps, _, err := comp.Find([]string{"powershell"})
	if err != nil {
		t.Fatal(err)
	}
	// "powershell" is the longest Use and name; "root completion powershell"
	// the longest path.
	want := [3]int{minUsagePadding, len("root completion powershell"), minNamePadding}
	got := [3]int{ps.UsagePadding(), ps.CommandPathPadding(), ps.NamePadding()}
	if got != want {
		t.Fatalf("lazy paddings %v, want %v", got, want)
	}
	if len(comp.commands) != 0 {
		t.Fatal("the first read wrote the completion command's children")
	}
	for i, k := range comp.lazy.shells {
		if k.Use != completionShellUses[i] {
			t.Fatalf("shell %d has Use %q, the lengths were taken from %q", i, k.Use, completionShellUses[i])
		}
	}

	comp.AddCommand(&Command{Use: "extra-long-shell-name", Run: func(*Command, []string) {}})
	if comp.lazy != nil || len(comp.Commands()) != 5 {
		t.Fatalf("after AddCommand: lazy=%v kids=%d", comp.lazy != nil, len(comp.Commands()))
	}
	want = [3]int{minUsagePadding, len("root completion extra-long-shell-name"), len("extra-long-shell-name")}
	got = [3]int{ps.UsagePadding(), ps.CommandPathPadding(), ps.NamePadding()}
	if got != want {
		t.Fatalf("detached paddings %v, want %v", got, want)
	}
}
