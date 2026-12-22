package main

import (
	"io"
	"testing"
)

// TestSubcommandHelpRefused pins the documented limit of this variant: the
// help of a subcommand is an error, never a silent success.
func TestSubcommandHelpRefused(t *testing.T) {
	for _, a := range [][]string{{"why", "--help"}, {"why", "-h"}, {"why", "--help=true"}} {
		if err := run(a, io.Discard); err == nil {
			t.Errorf("run(%v): want an error", a)
		}
	}
	if err := run([]string{"why", "--help=false"}, io.Discard); err != nil {
		t.Errorf("why --help=false: %v", err)
	}
}

// TestAllocs logs the exact heap allocations of each measured path of the
// hand-written variant, the same rows as stamp/up and stamp/ham.
func TestAllocs(t *testing.T) {
	rows := []struct {
		name string
		args []string
	}{
		{"--pretool", []string{"--pretool"}},
		{"--hook", []string{"--hook"}},
		{"--help", []string{"--help"}},
	}
	for _, r := range rows {
		n := testing.AllocsPerRun(200, func() { _ = run(r.args, io.Discard) })
		t.Logf("ALLOCS %-10s %4.0f", r.name, n)
	}
}
