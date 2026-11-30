package main

import (
	"os"
	"testing"
)

func TestRunStopsAtFirstFailureAndPassesWhenAllPass(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	ok := step{".", []string{"version"}}
	bad := step{".", []string{"nosuchsubcommand"}}
	if got := run([]step{ok, ok}, null, null); got != 0 {
		t.Errorf("all passing steps: exit %d, want 0", got)
	}
	if got := run([]step{ok, bad, ok}, null, null); got != 1 {
		t.Errorf("a failing step: exit %d, want 1", got)
	}
	if got := run([]step{bad}, null, null); got != 1 {
		t.Errorf("only a failing step: exit %d, want 1", got)
	}
	if got := run(nil, null, null); got != 0 {
		t.Errorf("no steps: exit %d, want 0", got)
	}
}
