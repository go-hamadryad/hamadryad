package oracle

import (
	"bytes"
	"fmt"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	ucobra "github.com/spf13/cobra"
)

// A: remove every shell of the default completion command.
func TestReview18RemoveAllShells(t *testing.T) {
	u := func() string {
		root := &ucobra.Command{Use: "root", Run: func(*ucobra.Command, []string) {}}
		root.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		comp, _, _ := root.Find([]string{"completion"})
		comp.RemoveCommand(comp.Commands()...)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"completion", "--help"})
		_ = root.Execute()
		return fmt.Sprintf("has=%v avail=%v\n%s", comp.HasSubCommands(), comp.HasAvailableSubCommands(), out.String())
	}()
	h := func() string {
		root := &hcobra.Command{Use: "root", Run: func(*hcobra.Command, []string) {}}
		root.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		comp, _, _ := root.Find([]string{"completion"})
		comp.RemoveCommand(comp.Commands()...)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"completion", "--help"})
		_ = root.Execute()
		return fmt.Sprintf("has=%v avail=%v\n%s", comp.HasSubCommands(), comp.HasAvailableSubCommands(), out.String())
	}()
	if u != h {
		t.Errorf("upstream:\n%s\nhamadryad:\n%s", u, h)
	}
}

// B: a child with an undefined group added under the default completion command.
func TestReview18GroupCheckUnderCompletion(t *testing.T) {
	u := func() (p any) {
		defer func() { p = recover() }()
		root := &ucobra.Command{Use: "root", Run: func(*ucobra.Command, []string) {}}
		root.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		comp, _, _ := root.Find([]string{"completion"})
		comp.AddCommand(&ucobra.Command{Use: "x", GroupID: "nope", Run: func(*ucobra.Command, []string) {}})
		root.SetArgs([]string{"sub"})
		_ = root.Execute()
		return nil
	}()
	h := func() (p any) {
		defer func() { p = recover() }()
		root := &hcobra.Command{Use: "root", Run: func(*hcobra.Command, []string) {}}
		root.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
		root.InitDefaultCompletionCmd()
		comp, _, _ := root.Find([]string{"completion"})
		comp.AddCommand(&hcobra.Command{Use: "x", GroupID: "nope", Run: func(*hcobra.Command, []string) {}})
		root.SetArgs([]string{"sub"})
		_ = root.Execute()
		return nil
	}()
	if fmt.Sprint(u) != fmt.Sprint(h) {
		t.Errorf("upstream panic %v, hamadryad panic %v", u, h)
	}
}

// C: a copy of the completion command taken before the first read.
func TestReview18CopyBeforeFirstRead(t *testing.T) {
	uroot := &ucobra.Command{Use: "root"}
	uroot.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
	uroot.InitDefaultCompletionCmd()
	ucomp, _, _ := uroot.Find([]string{"completion"})
	ucopy := *ucomp
	hroot := &hcobra.Command{Use: "root"}
	hroot.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
	hroot.InitDefaultCompletionCmd()
	hcomp, _, _ := hroot.Find([]string{"completion"})
	hcopy := *hcomp //nolint:govet // what user code may do
	if a, b := len(ucopy.Commands()), len(hcopy.Commands()); a != b {
		t.Errorf("copy children: upstream %d, hamadryad %d", a, b)
	}
}

// D: root renamed between init and first read of the shells.
func TestReview18RootRenamedBeforeRead(t *testing.T) {
	uroot := &ucobra.Command{Use: "root"}
	uroot.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
	uroot.InitDefaultCompletionCmd()
	uroot.Use = "a-much-longer-root"
	ucomp, _, _ := uroot.Find([]string{"completion"})
	hroot := &hcobra.Command{Use: "root"}
	hroot.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
	hroot.InitDefaultCompletionCmd()
	hroot.Use = "a-much-longer-root"
	hcomp, _, _ := hroot.Find([]string{"completion"})
	if a, b := ucomp.Commands()[0].CommandPathPadding(), hcomp.Commands()[0].CommandPathPadding(); a != b {
		t.Errorf("CommandPathPadding: upstream %d, hamadryad %d", a, b)
	}
}
