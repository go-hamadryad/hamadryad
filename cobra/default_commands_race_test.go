package cobra

import (
	"io"
	"sync"
	"testing"
)

// S4 (#28, #30): after a start-up that took the fast path for the default
// commands, concurrent first reads of the root's children, of the lazy
// completion command's shells, and by-value copies of both write no Command.
// Run with -race.
func TestDefaultCommandsFirstReadsAndCopiesDoNotRace(t *testing.T) {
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
		// Commands() sorts the list in place on its first call, upstream's too (a
		// race there in upstream also), so the root's is sorted once before.
		_ = root.Commands()

		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				for _, k := range root.Commands() {
					_ = k.Name()
				}
				_ = comp.Commands()
				_ = root.HasAvailableSubCommands()
			}()
			go func() {
				defer wg.Done()
				<-start
				cp := *root
				if n := len(cp.Commands()); n != 3 {
					t.Errorf("the copy of the root has %d children, want 3", n)
				}
				cc := *comp
				if n := len(cc.Commands()); n != 4 {
					t.Errorf("the copy of the completion command has %d shells, want 4", n)
				}
			}()
		}
		close(start)
		wg.Wait()
	}
}
