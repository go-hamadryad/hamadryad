package oracle

import (
	"bytes"
	"fmt"
	"sync"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	ucobra "github.com/spf13/cobra"
)

func names[T interface{ Name() string }](cs []T) string {
	s := ""
	for _, c := range cs {
		s += c.Name() + " "
	}
	return s
}

func uTree() (*ucobra.Command, *ucobra.Command) {
	r := &ucobra.Command{Use: "root"}
	r.AddCommand(&ucobra.Command{Use: "sub", Run: func(*ucobra.Command, []string) {}})
	r.InitDefaultCompletionCmd()
	c, _, _ := r.Find([]string{"completion"})
	return r, c
}

func hTree() (*hcobra.Command, *hcobra.Command) {
	r := &hcobra.Command{Use: "root"}
	r.AddCommand(&hcobra.Command{Use: "sub", Run: func(*hcobra.Command, []string) {}})
	r.InitDefaultCompletionCmd()
	c, _, _ := r.Find([]string{"completion"})
	return r, c
}

// Copy taken AFTER the first read, once the owner's list no longer starts with bash.
func TestReview21CopyAfterOwnerRemovedBash(t *testing.T) {
	_, uc := uTree()
	uc.RemoveCommand(uc.Commands()[0]) // bash
	ucp := *uc
	_, hc := hTree()
	hc.RemoveCommand(hc.Commands()[0])
	hcp := *hc
	if a, b := names(ucp.Commands()), names(hcp.Commands()); a != b {
		t.Errorf("upstream %q, hamadryad %q", a, b)
	}
}

func TestReview21CopyAfterOwnerAddedAaa(t *testing.T) {
	_, uc := uTree()
	uc.AddCommand(&ucobra.Command{Use: "aaa", Run: func(*ucobra.Command, []string) {}})
	_ = uc.Commands() // sorts: aaa first
	ucp := *uc
	_, hc := hTree()
	hc.AddCommand(&hcobra.Command{Use: "aaa", Run: func(*hcobra.Command, []string) {}})
	_ = hc.Commands()
	hcp := *hc
	if a, b := names(ucp.Commands()), names(hcp.Commands()); a != b {
		t.Errorf("upstream %q, hamadryad %q", a, b)
	}
}

// A copy taken before the first read: is Commands() sorted on the SECOND call?
func TestReview21CopySortedTwice(t *testing.T) {
	_, uc := uTree()
	ucp := *uc
	_, hc := hTree()
	hcp := *hc
	_, _ = ucp.Commands(), hcp.Commands()
	if a, b := names(ucp.Commands()), names(hcp.Commands()); a != b {
		t.Errorf("second Commands(): upstream %q, hamadryad %q", a, b)
	}
	var uo, ho bytes.Buffer
	ucp.SetOut(&uo)
	hcp.SetOut(&ho)
	_ = ucp.Help()
	_ = hcp.Help()
	if uo.String() != ho.String() {
		t.Errorf("copy help:\nupstream:\n%s\nhamadryad:\n%s", uo.String(), ho.String())
	}
}

// Copy before first read; owner ResetCommands; then the copy reads.
func TestReview21ResetOwnerThenCopyReads(t *testing.T) {
	_, uc := uTree()
	ucp := *uc
	uc.ResetCommands()
	_, hc := hTree()
	hcp := *hc
	hc.ResetCommands()
	a := fmt.Sprintf("%q %q", names(ucp.Commands()), names(uc.Commands()))
	b := fmt.Sprintf("%q %q", names(hcp.Commands()), names(hc.Commands()))
	if a != b {
		t.Errorf("copy/owner: upstream %s, hamadryad %s", a, b)
	}
}

// RemoveCommand of a shell on the copy only.
func TestReview21RemoveOnCopyOnly(t *testing.T) {
	_, uc := uTree()
	ucp := *uc
	ucp.RemoveCommand(uc.Commands()[3])
	_, hc := hTree()
	hcp := *hc
	hcp.RemoveCommand(hc.Commands()[3])
	a := fmt.Sprintf("%q %q has=%v", names(ucp.Commands()), names(uc.Commands()), uc.Commands()[3].HasParent())
	b := fmt.Sprintf("%q %q has=%v", names(hcp.Commands()), names(hc.Commands()), hc.Commands()[3].HasParent())
	if a != b {
		t.Errorf("upstream %s, hamadryad %s", a, b)
	}
}

// Concurrent reads of the original and of a copy, first read included (-race).
func TestReview21ConcurrentOriginalAndCopy(t *testing.T) {
	_, hc := hTree()
	hcp := *hc
	cp2 := hcp // copy of a copy
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); _ = hc.HasSubCommands(); _ = hc.HasAvailableSubCommands() }()
		go func() { defer wg.Done(); _ = hcp.HasSubCommands(); _ = hcp.HasAvailableSubCommands() }()
		go func() {
			defer wg.Done()
			_ = cp2.HasHelpSubCommands()
			_ = cp2.HasSubCommands()
			_ = cp2.SuggestionsFor("bas")
		}()
	}
	wg.Wait()
	if n := len(hc.Commands()); n != 4 {
		t.Errorf("owner has %d", n)
	}
}
