package cobra

import (
	"io"
	"sync"
	"testing"
)

// Reads of one tree from several goroutines (t.Parallel trees, a server that
// renders help) must not race: upstream's reads of the command path and of the
// children do not write, so neither may ours. Run with -race.
func TestConcurrentReadsOfOneTreeDoNotRace(t *testing.T) {
	root := &Command{Use: "root", Run: func(*Command, []string) {}}
	mid := &Command{Use: "mid", Run: func(*Command, []string) {}}
	leaf := &Command{Use: "leaf", Run: func(*Command, []string) {}}
	root.AddCommand(mid)
	mid.AddCommand(leaf)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"mid"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	comp := completionOf(root)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// the first reads build the lazy shells: all must see all four
			if n := len(comp.kids()); n != 4 {
				t.Errorf("%d shells, want 4", n)
			}
			for j := 0; j < 50; j++ {
				if leaf.CommandPath() != "root mid leaf" {
					t.Error("path")
				}
				if !comp.HasSubCommands() {
					t.Error("HasSubCommands")
				}
				if !comp.HasAvailableSubCommands() || comp.IsAdditionalHelpTopicCommand() {
					t.Error("shells")
				}
			}
		}()
	}
	wg.Wait()
}
