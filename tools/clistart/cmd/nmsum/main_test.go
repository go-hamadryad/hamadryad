package main

import "testing"

func TestPkgOfNeverPanics(t *testing.T) {
	for _, sym := range []string{"", "_rt0_amd64", "a/b", "a/b.c", ".x", "*[]"} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("pkgOf(%q) panicked: %v", sym, r)
				}
			}()
			_ = pkgOf(sym)
		}()
	}
}

func TestPkgOf(t *testing.T) {
	for sym, want := range map[string]string{
		"github.com/spf13/cobra.(*Command).Execute": "github.com/spf13/cobra",
		"text/template.(*state).walk":               "text/template",
		"type:*net.IPNet":                           "net",
		"runtime.mallocgc":                          "runtime",
		"_rt0_amd64":                                "(other)",
	} {
		if got := pkgOf(sym); got != want {
			t.Errorf("pkgOf(%q) = %q, want %q", sym, got, want)
		}
	}
}

func TestSumKeepsTotal(t *testing.T) {
	by, total := sum([]byte("  401000       100 T runtime.a\n  402000        50 T net.b\n  bad line\n"))
	if total != 150 || by["runtime"] != 100 || by["net"] != 50 {
		t.Fatalf("got %v total %d", by, total)
	}
}
