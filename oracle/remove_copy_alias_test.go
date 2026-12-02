package oracle

import (
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	ucobra "github.com/spf13/cobra"
)

// After RemoveCommand, a by-value copy and the original each AddCommand: the
// original's children must be upstream's (found by the adversarial review of
// #24, which compared every sequence of up to four operations).
func TestRemoveThenCopyAppendKeepsOwnChild(t *testing.T) {
	u := func() string {
		p := &ucobra.Command{Use: "p"}
		a, b, c := &ucobra.Command{Use: "a"}, &ucobra.Command{Use: "b"}, &ucobra.Command{Use: "c"}
		p.AddCommand(a, b, c, &ucobra.Command{Use: "d"})
		p.RemoveCommand(p.Commands()[3])
		cp := *p
		p.AddCommand(&ucobra.Command{Use: "mine"})
		cp.AddCommand(&ucobra.Command{Use: "theirs"})
		return names(p.Commands()) + " / " + names(cp.Commands())
	}()
	h := func() string {
		p := &hcobra.Command{Use: "p"}
		a, b, c := &hcobra.Command{Use: "a"}, &hcobra.Command{Use: "b"}, &hcobra.Command{Use: "c"}
		p.AddCommand(a, b, c, &hcobra.Command{Use: "d"})
		p.RemoveCommand(p.Commands()[3])
		cp := *p
		p.AddCommand(&hcobra.Command{Use: "mine"})
		cp.AddCommand(&hcobra.Command{Use: "theirs"})
		return names(p.Commands()) + " / " + names(cp.Commands())
	}()
	if u != h {
		t.Errorf("original / copy: upstream %q, hamadryad %q", u, h)
	}
}

// A RemoveCommand that removes nothing still builds a new list upstream, so a
// copy taken before no longer shares the original's array (review of #26).
func TestNoOpRemoveUnsharesCopy(t *testing.T) {
	u := func() string {
		p := &ucobra.Command{Use: "p"}
		p.AddCommand(&ucobra.Command{Use: "a"}, &ucobra.Command{Use: "b"}, &ucobra.Command{Use: "c"},
			&ucobra.Command{Use: "d"}, &ucobra.Command{Use: "e"})
		cp := *p
		p.RemoveCommand(&ucobra.Command{Use: "not-a-child"})
		p.AddCommand(&ucobra.Command{Use: "mine"})
		cp.AddCommand(&ucobra.Command{Use: "theirs"})
		return names(p.Commands()) + " / " + names(cp.Commands())
	}()
	h := func() string {
		p := &hcobra.Command{Use: "p"}
		p.AddCommand(&hcobra.Command{Use: "a"}, &hcobra.Command{Use: "b"}, &hcobra.Command{Use: "c"},
			&hcobra.Command{Use: "d"}, &hcobra.Command{Use: "e"})
		cp := *p
		p.RemoveCommand(&hcobra.Command{Use: "not-a-child"})
		p.AddCommand(&hcobra.Command{Use: "mine"})
		cp.AddCommand(&hcobra.Command{Use: "theirs"})
		return names(p.Commands()) + " / " + names(cp.Commands())
	}()
	if u != h {
		t.Errorf("original / copy: upstream %q, hamadryad %q", u, h)
	}
}
