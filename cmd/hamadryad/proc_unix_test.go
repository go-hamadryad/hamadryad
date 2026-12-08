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

// TestHelperIgnoredHangup is the child of TestIgnoredHangupStaysIgnored: it
// runs with SIGHUP ignored (as under nohup) and reports whether a hangup
// cancelled its context.
func TestHelperIgnoredHangup(t *testing.T) {
	if os.Getenv("HAMADRYAD_HELPER") != "nohup" {
		return
	}
	ctx, stop := interruptContext()
	defer stop()
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	select {
	case <-ctx.Done():
		os.WriteFile(os.Getenv("HAMADRYAD_PIDFILE"), []byte("NOHUP-CANCELLED"), 0o644)
	case <-time.After(500 * time.Millisecond):
		os.WriteFile(os.Getenv("HAMADRYAD_PIDFILE"), []byte("ok"), 0o644)
	}
}

// Under nohup SIGHUP is ignored at start-up; subscribing to it would un-ignore
// it and a hangup would cancel the run.
func TestIgnoredHangupStaysIgnored(t *testing.T) {
	res := filepath.Join(t.TempDir(), "res")
	c := exec.Command("sh", "-c", `trap "" HUP; exec "$0" -test.run='^TestHelperIgnoredHangup$'`, os.Args[0])
	c.Env = append(os.Environ(), "HAMADRYAD_HELPER=nohup", "HAMADRYAD_PIDFILE="+res)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if b, _ := os.ReadFile(res); string(b) != "ok" {
		t.Fatalf("child reported %q", b)
	}
}

// With no signal left to catch, nothing is subscribed: an empty Notify list
// means ALL signals, which would un-ignore every one the user shielded. (On
// Unix the Go runtime keeps only SIGHUP and SIGINT ignored, so this state is
// reached for real on platforms whose list is shorter; the seam shows it.)
func TestNothingSubscribedWhenNoSignalIsLeft(t *testing.T) {
	old := notifyContext
	defer func() { notifyContext = old }()
	called := false
	notifyContext = func(ctx context.Context, sigs ...os.Signal) (context.Context, context.CancelFunc) {
		called = true
		return context.WithCancel(ctx)
	}
	ctx, stop := contextFor(nil)
	defer stop()
	if called {
		t.Fatal("signal.NotifyContext was called with no signal")
	}
	if ctx.Err() != nil {
		t.Fatal("the context was born cancelled")
	}
	stop()
	if ctx.Err() == nil {
		t.Fatal("stop did not cancel the context")
	}
	if _, stop2 := contextFor([]os.Signal{os.Interrupt}); !called {
		t.Fatal("a signal to catch was not subscribed")
	} else {
		stop2()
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
	if string(b) != genStale || string(m) != genModText || exists(filepath.Join(d, "zz_hamadryad_prebuilt.go.previous")) || dirLockHeld(t, d) {
		t.Fatalf("not restored: %q %q", b, m)
	}
}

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
	ctx := context.WithValue(context.Background(), holdKey{}, l.files())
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

// A background process that keeps the output pipe open after the child exited
// 0 yields ErrWaitDelay from os/exec; the update itself succeeded and must not
// be reported as a failure (gen would revert good tables).
func TestRunCommandSurvivorHoldingOutputIsSuccess(t *testing.T) {
	old := pipeGrace
	pipeGrace = 200 * time.Millisecond
	defer func() { pipeGrace = old }()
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
	// The sleep inherits stdout and outlives the shell, which exits 0.
	if err := runCommand(context.Background(), "sh", t.TempDir(), out, errOut, "-c", "sleep 30 & echo $! >&2; echo done"); err != nil {
		t.Fatalf("a successful child was reported as failed: %v", err)
	}
	b, _ := os.ReadFile(errOut.Name())
	text := string(b)
	if pid, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])); err == nil {
		defer syscall.Kill(pid, syscall.SIGKILL)
	}
	if !strings.Contains(text, "warning") {
		t.Fatalf("no warning in %q", text)
	}
	if a, _ := os.ReadFile(out.Name()); string(a) != "done\n" {
		t.Fatalf("out %q", a)
	}
}

// A failing child stays a failure even when a survivor holds the pipe.
func TestRunCommandSurvivorDoesNotMaskFailure(t *testing.T) {
	old := pipeGrace
	pipeGrace = 200 * time.Millisecond
	defer func() { pipeGrace = old }()
	out, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err := runCommand(context.Background(), "sh", t.TempDir(), out, nil, "-c", "sleep 30 & exit 3"); err == nil {
		t.Fatal("exit 3 must fail")
	}
}

// A relay that cannot write loses the child's output: that is reported when the
// child succeeded, including when a survivor holds the other pipe open and
// os/exec gives up with ErrWaitDelay (which drops the copy error), and it never
// replaces the child's own failure.
func TestRunCommandRelayWriteErrorIsReported(t *testing.T) {
	old := pipeGrace
	pipeGrace = 200 * time.Millisecond
	defer func() { pipeGrace = old }()
	closed := func() *os.File {
		f, err := os.CreateTemp(t.TempDir(), "closed")
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		return f
	}
	live := func() *os.File {
		f, err := os.CreateTemp(t.TempDir(), "live")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	for name, script := range map[string]string{
		"plain":          "echo done",
		"survivor holds": "sleep 30 & echo $! >&2; echo done",
	} {
		t.Run(name, func(t *testing.T) {
			errOut := live()
			err := runCommand(context.Background(), "sh", t.TempDir(), closed(), errOut, "-c", script)
			if b, _ := os.ReadFile(errOut.Name()); name == "survivor holds" {
				if pid, perr := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])); perr == nil {
					defer syscall.Kill(pid, syscall.SIGKILL)
				}
				if !strings.Contains(string(b), "still holds its output open") {
					t.Errorf("the survivor warning was not printed beside the relay error: %q", b)
				}
			}
			if err == nil || !errors.Is(err, os.ErrClosed) {
				t.Fatalf("a lost stdout was not reported: %v", err)
			}
		})
	}
	t.Run("child failure wins", func(t *testing.T) {
		err := runCommand(context.Background(), "sh", t.TempDir(), closed(), nil, "-c", "echo done; exit 3")
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 3 {
			t.Fatalf("err = %v, want the child's exit status 3", err)
		}
	})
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
