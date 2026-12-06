//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHelperTree is not a test: re-executed by TestRunCommandCancelKillsTheTree
// it is the child (it starts a grandchild and records its pid) or the
// grandchild (it sleeps).
func TestHelperTree(t *testing.T) {
	switch os.Getenv("HAMADRYAD_HELPER") {
	case "child":
		g := exec.Command(os.Args[0], "-test.run=^TestHelperTree$")
		g.Env = append(os.Environ(), "HAMADRYAD_HELPER=grandchild")
		if err := g.Start(); err != nil {
			os.Exit(2)
		}
		tmp := os.Getenv("HAMADRYAD_PIDFILE") + ".tmp"
		os.WriteFile(tmp, []byte(strconv.Itoa(g.Process.Pid)), 0o644)
		os.Rename(tmp, os.Getenv("HAMADRYAD_PIDFILE"))
		g.Wait()
	case "grandchild":
		time.Sleep(time.Minute)
	}
}

// waitPid waits for the helper child to publish its grandchild's pid.
func waitPid(t *testing.T, pidfile string) int {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(pidfile); err == nil {
			pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatal("the grandchild never started")
		}
	}
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still there: %v", pid, err)
		}
	}
}

// A SIGHUP (closed terminal, dropped ssh) or SIGQUIT reaches gen only: the
// child is in a group of its own. gen must treat them like SIGINT.
func TestInterruptContextCatchesHangupAndQuit(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGINT, syscall.SIGTERM} {
		ctx, stop := interruptContext()
		if err := syscall.Kill(os.Getpid(), sig); err != nil {
			stop()
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			stop()
			t.Fatalf("signal %v did not cancel the context", sig)
		}
		stop()
	}
}

// End to end: a hangup during the update kills the child's whole tree and the
// directory is restored, as for an interrupt.
func TestGenHangupKillsTheTreeAndRestores(t *testing.T) {
	d := staleDir(t)
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("HAMADRYAD_HELPER", "child")
	t.Setenv("HAMADRYAD_PIDFILE", pidfile)
	old := runGo
	defer func() { runGo = old }()
	runGo = func(c context.Context, dir string, _, _ *os.File, _ ...string) error {
		os.WriteFile(filepath.Join(dir, "go.mod"), []byte("edited"), 0o644)
		go func() {
			waitPid(t, pidfile)
			syscall.Kill(os.Getpid(), syscall.SIGHUP)
		}()
		return runCommand(c, os.Args[0], dir, nil, nil, "-test.run=^TestHelperTree$")
	}
	err := generate(d, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("%v", err)
	}
	waitGone(t, waitPid(t, pidfile))
	b, _ := os.ReadFile(filepath.Join(d, "zz_hamadryad_prebuilt.go"))
	m, _ := os.ReadFile(filepath.Join(d, "go.mod"))
	if string(b) != genStale || string(m) != genModText || exists(filepath.Join(d, "zz_hamadryad_prebuilt.go.previous")) || lockHeld(filepath.Join(d, lockName)) {
		t.Fatalf("not restored: %q %q", b, m)
	}
}

const lockName = "zz_hamadryad_prebuilt.go" + lockSuffix

// The child gets the lock file, so the lock survives its holder: gen released
// (or killed) while a process the update started is still running does not
// free the directory for a second gen.
func TestRunCommandChildHoldsTheLock(t *testing.T) {
	switch runtime.GOOS {
	case "solaris", "illumos", "aix":
		t.Skip("fcntl record locks are per process and are not inherited")
	}
	path := filepath.Join(t.TempDir(), "x"+lockSuffix)
	l, err := lockDir(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.CreateTemp(t.TempDir(), "pid")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	ctx := context.WithValue(context.Background(), holdKey{}, l.f)
	// The shell exits at once; the background sleep keeps descriptor 3.
	if err := runCommand(ctx, "sh", t.TempDir(), out, nil, "-c", "sleep 60 >/dev/null 2>&1 & echo $!"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out.Name())
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatalf("pid %q: %v", b, err)
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	if err := l.Release(); err != nil { // gen is done (or dead): the child still holds it
		t.Fatal(err)
	}
	if !lockHeld(path) {
		t.Fatal("the lock was freed while the child's survivor still runs")
	}
	syscall.Kill(pid, syscall.SIGKILL)
	waitGone(t, pid)
	for deadline := time.Now().Add(5 * time.Second); lockHeld(path); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the lock outlived its last holder")
		}
	}
}

// Output goes through a pipe, not the file itself, so a background group is
// never stopped by SIGTTOU on a terminal under `stty tostop`.
func TestRunCommandRelaysOutput(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errOut, err := os.CreateTemp(t.TempDir(), "err")
	if err != nil {
		t.Fatal(err)
	}
	defer errOut.Close()
	if err := runCommand(context.Background(), "sh", t.TempDir(), out, errOut, "-c", "echo to-out; echo to-err >&2"); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(out.Name())
	b, _ := os.ReadFile(errOut.Name())
	if string(a) != "to-out\n" || string(b) != "to-err\n" {
		t.Fatalf("out %q err %q", a, b)
	}
}

// Once the child is reaped its pid may name another process or group: Cancel
// must then send nothing and say the process is done, not try the kill (which
// would answer ESRCH here and could hit a stranger elsewhere).
func TestCancelAfterReapSendsNothing(t *testing.T) {
	c := exec.CommandContext(context.Background(), "true")
	ownGroup(c)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if err := c.Cancel(); !errors.Is(err, os.ErrProcessDone) {
		t.Fatalf("Cancel after Wait = %v, want os.ErrProcessDone", err)
	}
}

func TestRunCommandCancelKillsTheTree(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("HAMADRYAD_HELPER", "child")
	t.Setenv("HAMADRYAD_PIDFILE", pidfile)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runCommand(ctx, os.Args[0], t.TempDir(), nil, nil, "-test.run=^TestHelperTree$")
	}()
	pid := waitPid(t, pidfile)
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("the grandchild is not running before the cancel: %v", err)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled command must fail")
	}
	waitGone(t, pid)
}
