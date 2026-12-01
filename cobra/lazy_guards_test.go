package cobra

import "testing"

func lazyCompletion(t *testing.T) *Command {
	t.Helper()
	root, _ := lazyRoot()
	root.InitDefaultCompletionCmd()
	comp := completionOf(root)
	if comp == nil || comp.lazy == nil || comp.lazy.built.Load() {
		t.Fatal("no unbuilt lazy completion command")
	}
	return comp
}

// Asking whether a lazy command has children answers true without building
// them: that is the whole point of the laziness.
func TestHasSubCommandsDoesNotBuildTheShells(t *testing.T) {
	comp := lazyCompletion(t)
	if !comp.HasSubCommands() {
		t.Fatal("HasSubCommands false on an unbuilt lazy command")
	}
	if comp.lazy.built.Load() || len(comp.commands) != 0 {
		t.Errorf("HasSubCommands built the shells: built=%v kids=%d", comp.lazy.built.Load(), len(comp.commands))
	}
}

// A copy taken after the first read already holds the four shells in its own
// slice: reading it must not add them a second time.
func TestCopyAfterFirstReadHasFourShells(t *testing.T) {
	comp := lazyCompletion(t)
	if n := len(comp.Commands()); n != 4 {
		t.Fatalf("%d shells on the original, want 4", n)
	}
	cp := *comp //nolint:govet // what user code may do
	if n := len(cp.Commands()); n != 4 {
		t.Errorf("%d shells on a copy taken after the read, want 4", n)
	}
}

// Removing every shell leaves the completion command without children, and
// they do not come back on the next read.
func TestRemovingAllShellsLeavesNone(t *testing.T) {
	comp := lazyCompletion(t)
	comp.RemoveCommand(comp.Commands()...)
	if n := len(comp.Commands()); n != 0 {
		t.Errorf("%d children after removing every shell, want 0", n)
	}
	if comp.HasSubCommands() {
		t.Error("HasSubCommands true after removing every shell")
	}
}

// Writing to a copy taken before the first read detaches it: the copy keeps
// the shells and its own addition, the original is untouched.
func TestWritingToACopyDetachesIt(t *testing.T) {
	comp := lazyCompletion(t)
	cp := *comp //nolint:govet // what user code may do
	cp.AddCommand(&Command{Use: "extra", Run: func(*Command, []string) {}})
	if cp.lazy != nil {
		t.Error("the copy is still lazy after AddCommand")
	}
	if n := len(cp.Commands()); n != 5 {
		t.Errorf("%d children on the copy, want 5", n)
	}
	if n := len(comp.Commands()); n != 4 {
		t.Errorf("%d children on the original, want 4", n)
	}
}

// Renaming the root between init and the first read leaves the shells' path
// padding at what it was when the completion command was added.
func TestShellPathPaddingIgnoresALaterRename(t *testing.T) {
	root, _ := lazyRoot()
	root.InitDefaultCompletionCmd()
	root.Use = "a-much-longer-root"
	comp := completionOf(root)
	if got := comp.Commands()[0].CommandPathPadding(); got != 26 {
		t.Errorf("CommandPathPadding %d, want 26", got)
	}
}

func childNames(cs []*Command) string {
	s := ""
	for _, c := range cs {
		s += c.Name() + " "
	}
	return s
}

// A copy taken after the first read keeps its own list, whatever the owner
// did to its own since: no shell is added a second time.
func TestCopyAfterOwnerChangedItsListKeepsItsOwn(t *testing.T) {
	comp := lazyCompletion(t)
	comp.RemoveCommand(comp.Commands()[0]) // bash
	cp := *comp
	if got := childNames(cp.Commands()); got != "fish powershell zsh " {
		t.Errorf("copy after removing bash: %q", got)
	}
	comp2 := lazyCompletion(t)
	comp2.AddCommand(&Command{Use: "aaa", Run: func(*Command, []string) {}})
	_ = comp2.Commands()
	cp2 := *comp2
	if got := childNames(cp2.Commands()); got != "aaa bash fish powershell zsh " {
		t.Errorf("copy after adding aaa: %q", got)
	}
}

// A copy taken before the first read lists its children sorted on every call.
func TestEarlyCopySortedOnEveryCall(t *testing.T) {
	comp := lazyCompletion(t)
	cp := *comp
	for i := 0; i < 2; i++ {
		if got := childNames(cp.Commands()); got != "bash fish powershell zsh " {
			t.Errorf("call %d: %q", i, got)
		}
	}
}

// The owner's reset before the first read leaves it empty: a copy taken
// before still reads the four shells, and the owner does not get them back.
func TestResetOwnerThenEarlyCopyReads(t *testing.T) {
	comp := lazyCompletion(t)
	cp := *comp
	comp.ResetCommands()
	if got := childNames(cp.Commands()); got != "bash fish powershell zsh " {
		t.Errorf("copy: %q", got)
	}
	if n := len(comp.Commands()); n != 0 {
		t.Errorf("owner got %d children back after ResetCommands", n)
	}
	if cp.Commands()[0].Parent() != comp {
		t.Error("the shells' parent is not the owner")
	}
}

// A command without laziness returns exactly what was added to it.
func TestPlainCommandKidsAreItsOwn(t *testing.T) {
	root, sub := lazyRoot()
	if got := root.kids(); len(got) != 1 || got[0] != sub {
		t.Errorf("kids %v, want [sub]", got)
	}
	if root.lazy != nil {
		t.Error("a plain command is lazy")
	}
}
