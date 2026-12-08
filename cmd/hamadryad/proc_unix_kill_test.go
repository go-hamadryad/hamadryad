//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// A tree that ignores SIGTERM is killed after the grace period, not before and
// not much later, and the GRANDCHILD dies with it. The grandchild holds the
// output pipes, and os/exec's WaitDelay only kills the direct child, so without
// the SIGKILL to the group the grandchild would live on and Wait would linger
// for pipeGrace: both are asserted.
func TestCancelEscalatesToSIGKILL(t *testing.T) {
	oldGrace, oldPipe := killGrace, pipeGrace
	killGrace, pipeGrace = 500*time.Millisecond, 3*time.Second
	defer func() { killGrace, pipeGrace = oldGrace, oldPipe }()
	pidfile := filepath.Join(t.TempDir(), "pid")
	script := `trap '' TERM
sh -c 'echo $$ > "$1.tmp"; mv "$1.tmp" "$1"; exec sleep 300' sh "$1" &
while [ ! -s "$1" ]; do sleep 0.02; done
echo ready >&2
while :; do sleep 0.05; done`
	took := cancelAfterReady(t, script, pidfile)
	b, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	if took < killGrace {
		t.Fatalf("the tree ignoring SIGTERM ended after %v, before the %v grace", took, killGrace)
	}
	if took > killGrace+time.Second {
		t.Fatalf("the cancel took %v: SIGKILL did not follow the %v grace", took, killGrace)
	}
	// The grandchild is reparented and reaped by init: allow it a moment.
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the grandchild %d ignoring SIGTERM outlived the cancel", pid)
		}
	}
}
