//go:build unix

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cancelAfterReady runs the shell script, cancels the context once the script
// has printed "ready" on stderr, and returns how long runCommand took to return
// after the cancel. The marker path is $1 of the script.
func cancelAfterReady(t *testing.T, script, marker string) time.Duration {
	t.Helper()
	errOut, err := os.CreateTemp(t.TempDir(), "err")
	if err != nil {
		t.Fatal(err)
	}
	defer errOut.Close()
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runCommand(ctx, "sh", t.TempDir(), out, errOut, "-c", script, "sh", marker)
	}()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if b, _ := os.ReadFile(errOut.Name()); strings.Contains(string(b), "ready") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the child never became ready")
		}
	}
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a cancelled command must fail")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("runCommand did not return after the cancel")
	}
	return time.Since(start)
}

// The group is asked to stop with SIGTERM before anything is killed: a child
// that traps it gets to write its marker and exit, well inside the grace.
func TestCancelSendsSIGTERMFirst(t *testing.T) {
	old := killGrace
	killGrace = 20 * time.Second
	defer func() { killGrace = old }()
	marker := filepath.Join(t.TempDir(), "marker")
	took := cancelAfterReady(t, "trap 'echo term > \"$1\"; exit 0' TERM; echo ready >&2; while :; do sleep 0.05; done", marker)
	if b, err := os.ReadFile(marker); err != nil || strings.TrimSpace(string(b)) != "term" {
		t.Fatalf("the child never saw SIGTERM before it ended: %q, %v", b, err)
	}
	if took >= killGrace/2 {
		t.Fatalf("a child that handled SIGTERM took %v: it waited for the SIGKILL", took)
	}
}

// A child that ignores SIGTERM is killed after the grace period, not before and
// not much later.
func TestCancelEscalatesToSIGKILL(t *testing.T) {
	old := killGrace
	killGrace = 500 * time.Millisecond
	defer func() { killGrace = old }()
	marker := filepath.Join(t.TempDir(), "marker")
	took := cancelAfterReady(t, "trap '' TERM; echo ready >&2; while :; do sleep 0.05; done", marker)
	if took < killGrace {
		t.Fatalf("the child ignoring SIGTERM ended after %v, before the %v grace", took, killGrace)
	}
	if took > killGrace+10*time.Second {
		t.Fatalf("SIGKILL came %v after the cancel, long after the %v grace", took, killGrace)
	}
}
