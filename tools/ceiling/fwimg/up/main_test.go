package main

import (
	"io"
	"testing"
)

func exec(args ...string) {
	c := RootCmd()
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	c.SetArgs(args)
	_ = c.Execute()
}

// TestAllocs logs the exact heap allocations (testing.AllocsPerRun, which does
// not depend on the machine's load) of building the tree and of each measured
// path. The same file is in fwimg/ham.
func TestAllocs(t *testing.T) {
	rows := []struct {
		name string
		f    func()
	}{
		{"build", func() { _ = RootCmd() }},
		{"--version", func() { exec("--version") }},
		{"--help", func() { exec("--help") }},
		{"info x", func() { exec("info", "x") }},
	}
	for _, r := range rows {
		n := testing.AllocsPerRun(200, r.f)
		if n == 0 {
			t.Errorf("%s: no allocation counted", r.name)
		}
		t.Logf("ALLOCS %-10s %4.0f", r.name, n)
	}
}
