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
