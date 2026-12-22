package main

import (
	"io"
	"testing"
)

// TestAllocs logs the exact heap allocations of each measured path of the
// hand-written variant, the same rows as fwimg/up and fwimg/ham ("build" has no
// counterpart: there is no tree to build).
func TestAllocs(t *testing.T) {
	rows := []struct {
		name string
		args []string
	}{
		{"--version", []string{"--version"}},
		{"--help", []string{"--help"}},
		{"info x", []string{"info", "x"}},
	}
	for _, r := range rows {
		n := testing.AllocsPerRun(200, func() { _ = run(r.args, io.Discard) })
		t.Logf("ALLOCS %-10s %4.0f", r.name, n)
	}
}

// TestSubcommandHelpRefused pins the documented limit of this variant: the
// help of a subcommand is an error, never a silent success.
func TestSubcommandHelpRefused(t *testing.T) {
	for _, a := range [][]string{{"info", "x", "--help"}, {"verify", "-h", "x"}} {
		if err := run(a, io.Discard); err == nil {
			t.Errorf("run(%v): want an error", a)
		}
	}
}

func TestHelpTextIsTheFlagTable(t *testing.T) {
	// every long flag of the table is documented in the embedded help
	for _, d := range rootDefs {
		if !contains(rootHelp, "--"+d.name) {
			t.Errorf("--%s missing from help.txt", d.name)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
