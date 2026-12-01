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
