package oracle

// The *File generators create the file themselves: a path that cannot be
// created must give the same error, a good one the same bytes.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

func TestCobraGenerateFiles(t *testing.T) {
	type fileGen struct {
		name string
		u    func(*upstream.Command, string) error
		o    func(*ours.Command, string) error
	}
	gens := []fileGen{
		{"bash", func(c *upstream.Command, p string) error { return c.GenBashCompletionFile(p) },
			func(c *ours.Command, p string) error { return c.GenBashCompletionFile(p) }},
		{"bashv2", func(c *upstream.Command, p string) error { return c.GenBashCompletionFileV2(p, true) },
			func(c *ours.Command, p string) error { return c.GenBashCompletionFileV2(p, true) }},
		{"bashv2nodesc", func(c *upstream.Command, p string) error { return c.GenBashCompletionFileV2(p, false) },
			func(c *ours.Command, p string) error { return c.GenBashCompletionFileV2(p, false) }},
		{"fish", func(c *upstream.Command, p string) error { return c.GenFishCompletionFile(p, true) },
			func(c *ours.Command, p string) error { return c.GenFishCompletionFile(p, true) }},
		{"fishnodesc", func(c *upstream.Command, p string) error { return c.GenFishCompletionFile(p, false) },
			func(c *ours.Command, p string) error { return c.GenFishCompletionFile(p, false) }},
		{"zsh", func(c *upstream.Command, p string) error { return c.GenZshCompletionFile(p) },
			func(c *ours.Command, p string) error { return c.GenZshCompletionFile(p) }},
		{"zshnodesc", func(c *upstream.Command, p string) error { return c.GenZshCompletionFileNoDesc(p) },
			func(c *ours.Command, p string) error { return c.GenZshCompletionFileNoDesc(p) }},
		{"powershell", func(c *upstream.Command, p string) error { return c.GenPowerShellCompletionFile(p) },
			func(c *ours.Command, p string) error { return c.GenPowerShellCompletionFile(p) }},
		{"powershelldesc", func(c *upstream.Command, p string) error { return c.GenPowerShellCompletionFileWithDesc(p) },
			func(c *ours.Command, p string) error { return c.GenPowerShellCompletionFileWithDesc(p) }},
	}
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "out.sh"), filepath.Join(dir, "no", "such", "dir", "out.sh"), dir}
	wrote := 0
	for _, g := range gens {
		for _, p := range paths {
			_ = os.Remove(p)
			ue := g.u(ubuild(compTree()(), new(strings.Builder)), p)
			ub, _ := os.ReadFile(p)
			_ = os.Remove(p)
			oe := g.o(obuild(compTree()(), new(strings.Builder)), p)
			ob, _ := os.ReadFile(p)
			if fmt.Sprint(ue) != fmt.Sprint(oe) || string(ub) != string(ob) {
				t.Errorf("%s %s: upstream (%v, %d bytes), ours (%v, %d bytes)", g.name, p, ue, len(ub), oe, len(ob))
			}
			if ue == nil && len(ub) > 0 {
				wrote++
			}
			if p != paths[0] && ue == nil {
				t.Errorf("%s %s: an uncreatable path gave no error upstream", g.name, p)
			}
		}
	}
	if wrote != len(gens) {
		t.Errorf("only %d of %d generators wrote a file", wrote, len(gens))
	}
}
