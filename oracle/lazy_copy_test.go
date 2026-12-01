package oracle

import (
	"fmt"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	ucobra "github.com/spf13/cobra"
)

// A copy of the completion command taken before the first read, then written
// to: what its children are, in order, must be what upstream's copy holds.
func TestLazyCopyThenWrite(t *testing.T) {
	names := func(n int, name func(int) string) string {
		s := ""
		for i := 0; i < n; i++ {
			s += name(i) + ","
		}
		return s
	}
	u := func() string {
		root := &ucobra.Command{Use: "root"}
		root.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		comp, _, _ := root.Find([]string{"completion"})
		cp := *comp
		cp.AddCommand(&ucobra.Command{Use: "extra", Run: func(*ucobra.Command, []string) {}})
		kids := cp.Commands()
		out := names(len(kids), func(i int) string { return kids[i].Name() })
		cp.RemoveCommand(kids[0])
		kids = cp.Commands()
		return fmt.Sprintf("%s|%s|has=%v", out, names(len(kids), func(i int) string { return kids[i].Name() }), cp.HasSubCommands())
	}()
	h := func() string {
		root := &hcobra.Command{Use: "root"}
		root.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		comp, _, _ := root.Find([]string{"completion"})
		cp := *comp //nolint:govet // what user code may do
		cp.AddCommand(&hcobra.Command{Use: "extra", Run: func(*hcobra.Command, []string) {}})
		kids := cp.Commands()
		out := names(len(kids), func(i int) string { return kids[i].Name() })
		cp.RemoveCommand(kids[0])
		kids = cp.Commands()
		return fmt.Sprintf("%s|%s|has=%v", out, names(len(kids), func(i int) string { return kids[i].Name() }), cp.HasSubCommands())
	}()
	if u != h {
		t.Errorf("upstream %s, hamadryad %s", u, h)
	}
}
