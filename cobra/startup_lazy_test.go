package cobra

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func lazyRoot() (*Command, *Command) {
	root := &Command{Use: "root", Run: func(*Command, []string) {}}
	sub := &Command{Use: "sub", Run: func(*Command, []string) {}}
	root.AddCommand(sub)
	return root, sub
}

func completionOf(root *Command) *Command {
	for _, c := range root.commands {
		if c.Name() == compCmdName {
			return c
		}
	}
	return nil
}

// A start-up that does not ask for the shell scripts does not build them, and
// everything that does ask sees the same tree as before.
func TestCompletionShellsBuiltOnFirstRead(t *testing.T) {
	root, _ := lazyRoot()
	root.SetArgs([]string{"sub"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	comp := completionOf(root)
	if comp == nil {
		t.Fatal("no completion command")
	}
	if comp.lazy == nil || comp.lazy.built.Load() || len(comp.commands) != 0 {
		t.Fatalf("a plain run built the shells: lazy=%v kids=%d", comp.lazy != nil, len(comp.commands))
	}
	if !comp.HasSubCommands() {
		t.Error("HasSubCommands false before the first read")
	}
	var names []string
	for _, k := range comp.Commands() {
		names = append(names, k.Name())
	}
	if want := []string{"bash", "fish", "powershell", "zsh"}; !reflect.DeepEqual(names, want) {
		t.Errorf("shells %v, want %v", names, want)
	}
	// built in the lazy state, not written on the owner (#22)
	if !comp.lazy.built.Load() || len(comp.lazy.shells) != 4 || len(comp.commands) != 0 {
		t.Errorf("after Commands(): built=%v shells=%d owner kids=%d, want true 4 0",
			comp.lazy.built.Load(), len(comp.lazy.shells), len(comp.commands))
	}
	for _, k := range comp.Commands() {
		if k.Parent() != comp || k.Flags().Lookup(compCmdNoDescFlagName) == nil {
			t.Errorf("%s: parent or --%s wrong", k.Name(), compCmdNoDescFlagName)
		}
		if want := "root completion " + k.Name(); k.CommandPath() != want {
			t.Errorf("path %q, want %q", k.CommandPath(), want)
		}
	}
}

// Commands() of a sorted-then-lazy node returns the sorted list.
func TestCompletionShellsSortedWhenSortedFlagWasSet(t *testing.T) {
	root, _ := lazyRoot()
	root.SetArgs([]string{"sub"})
	_ = root.Execute()
	comp := completionOf(root)
	comp.commandsAreSorted = true // as if a read had sorted the (empty) list
	got := comp.Commands()
	for i := 1; i < len(got); i++ {
		if got[i-1].Name() > got[i].Name() {
			t.Fatalf("not sorted: %s before %s", got[i-1].Name(), got[i].Name())
		}
	}
}

func TestCompletionScriptStillRuns(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		root, _ := lazyRoot()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"completion", shell})
		if err := root.Execute(); err != nil {
			t.Fatalf("%s: %v", shell, err)
		}
		if !strings.Contains(out.String(), "root") || out.Len() < 200 {
			t.Errorf("%s: script of %d bytes", shell, out.Len())
		}
	}
	root, _ := lazyRoot()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"completion", "bash", "--help"})
	if err := root.Execute(); err != nil || !strings.Contains(out.String(), "--no-descriptions") {
		t.Errorf("completion bash --help: %v\n%s", err, out.String())
	}
}

// A tree walk reaches the shells of a root that has run, and so does a
// command added to the completion command afterwards, in order.
func TestCompletionLazyWalkAndAdd(t *testing.T) {
	root, _ := lazyRoot()
	root.SetArgs([]string{"sub"})
	_ = root.Execute()
	comp := completionOf(root)
	extra := &Command{Use: "aaa", Run: func(*Command, []string) {}}
	comp.AddCommand(extra)
	if n := len(comp.commands); n != 5 || comp.commands[0].Name() != "bash" || comp.commands[4] != extra {
		t.Errorf("AddCommand after lazy: %d kids", n)
	}
	root2, _ := lazyRoot()
	root2.SetArgs([]string{"sub"})
	_ = root2.Execute()
	count := 0
	var walk func(*Command)
	walk = func(c *Command) {
		count++
		for _, k := range c.Commands() {
			walk(k)
		}
	}
	walk(root2)
	if count != 8 { // root, sub, help, completion, and the four shells
		t.Errorf("walk visited %d commands, want 8", count)
	}
	if ls := completionOf(root2).lazy; ls == nil || !ls.built.Load() || len(ls.shells) != 4 {
		t.Error("walk did not build the shells")
	}
}

func TestCommandPathCacheFollowsChanges(t *testing.T) {
	root := &Command{Use: "root"}
	mid := &Command{Use: "mid"}
	leaf := &Command{Use: "leaf [args]"}
	root.AddCommand(mid)
	mid.AddCommand(leaf)
	if got := leaf.CommandPath(); got != "root mid leaf" {
		t.Fatalf("path %q", got)
	}
	if leaf.CommandPath() != "root mid leaf" {
		t.Fatal("second read differs")
	}
	mid.Use = "middle"
	if got := leaf.CommandPath(); got != "root middle leaf" {
		t.Errorf("after renaming the parent: %q", got)
	}
	leaf.Use = "tip"
	if got := leaf.CommandPath(); got != "root middle tip" {
		t.Errorf("after renaming the leaf: %q", got)
	}
	root.Use = "top"
	if got := leaf.CommandPath(); got != "top middle tip" {
		t.Errorf("after renaming the root: %q", got)
	}
	other := &Command{Use: "other"}
	root.AddCommand(other)
	mid.RemoveCommand(leaf)
	other.AddCommand(leaf)
	if got := leaf.CommandPath(); got != "top other tip" {
		t.Errorf("after moving: %q", got)
	}
	for _, c := range []*Command{root, mid, leaf, other} {
		if c.commandPathLen() != len(c.CommandPath()) {
			t.Errorf("%s: commandPathLen %d, CommandPath %d", c.Name(), c.commandPathLen(), len(c.CommandPath()))
		}
	}
}

func TestRemoveCommandOfAStranger(t *testing.T) {
	root, sub := lazyRoot()
	root.RemoveCommand(&Command{Use: "stranger"})
	if got := root.Commands(); len(got) != 1 || got[0] != sub || sub.Parent() != root {
		t.Errorf("a stranger's removal changed the list: %v", got)
	}
	empty := &Command{Use: "e"}
	empty.RemoveCommand(sub)
	if empty.commands == nil {
		t.Error("RemoveCommand left a nil list where it used to leave an empty one")
	}
	root.RemoveCommand(sub)
	if len(root.Commands()) != 0 || sub.Parent() != nil {
		t.Error("removal did not remove")
	}
}
