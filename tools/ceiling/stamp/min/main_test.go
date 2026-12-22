package main

import (
	"io"
	"testing"
)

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
