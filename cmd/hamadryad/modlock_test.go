package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// testWait bounds every wait of these tests: a gen that stops early or a lock
// that never frees must fail the test, not hang it.
const testWait = 20 * time.Second

// skipIfFcntlLocks skips a test that takes a lock twice in one process: on
// Solaris, illumos and AIX the lock is an fcntl record lock, which belongs to
// the PROCESS (a second take in the same process succeeds, and closing any
// descriptor of the file drops it), so such a test cannot see a holder.
func skipIfFcntlLocks(t *testing.T) {
	t.Helper()
	switch runtime.GOOS {
	case "solaris", "illumos", "aix":
		t.Skip("fcntl locks are per process: a second take in this process is not refused")
	}
}

// module makes a module root with a go.mod and one package at its root.
func module(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/tool\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package tool\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Two gens on two packages of ONE module share go.mod and go.sum, and each
// snapshots them to put them back if its own update fails. The per-package lock
// does not exclude them from one another: B can snapshot the module before A's
// update edits go.mod, then fail and restore that older snapshot over A's
// finished edit. The module lock serializes them.
// A free module lock is returned as a lock, with no error and no waiting line.
// It comes first in the file: a guard that fails to return it would crash the
// tests below with a nil dereference before any of them could say why.
func TestAFreeModLockIsTakenAtOnceAndSilently(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	var out bytes.Buffer
	l, err := acquireModLock(context.Background(), &out, t.TempDir(), t.TempDir())
	if err != nil || l == nil {
		t.Fatalf("a free module lock must be taken: %v %v", l, err)
	}
	l.Release()
	if out.Len() != 0 {
		t.Fatalf("a free lock must not say it waits: %q", out.String())
	}
}

func TestGenOnTwoPackagesOfOneModuleDoesNotLoseTheOthersGoMod(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := t.TempDir()
	const orig = "module example.com/tool\n\ngo 1.24\n"
	const edited = "module example.com/tool\n\ngo 1.24\n\nrequire example.com/a v1.0.0\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	mk := func(name string) string {
		d := filepath.Join(root, name)
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		src := "package " + name + "\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra\"\n"
		if err := os.WriteFile(filepath.Join(d, "main.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return d
	}
	a, b := mk("a"), mk("b")

	aIn, bIn := make(chan struct{}), make(chan struct{})
	aDone := make(chan struct{})
	old := runGo
	defer func() { runGo = old }()
	runGo = func(_ context.Context, dir string, _, _ *os.File, _ ...string) error {
		switch dir {
		case a:
			close(aIn)
			select { // B gets the chance to snapshot and run while A is in its update
			case <-bIn:
			case <-time.After(500 * time.Millisecond):
			}
			defer close(aDone)
			return os.WriteFile(filepath.Join(root, "go.mod"), []byte(edited), 0o644)
		case b:
			close(bIn)
			select {
			case <-aDone:
			case <-time.After(testWait):
			}
			return errors.New("boom") // B fails and restores its snapshot
		}
		return errors.New("unexpected dir " + dir)
	}

	// A panic in a goroutine would abort the whole run: turn it into an error.
	safely := func(dir string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("generate panicked: %v", r)
			}
		}()
		return generate(dir, nil, nil)
	}
	errA := make(chan error, 1)
	go func() { errA <- safely(a) }()
	select {
	case <-aIn:
	case err := <-errA: // a stopped before its update: fail, do not wait for ever
		t.Fatalf("a returned before its update ran: %v", err)
	case <-time.After(testWait):
		t.Fatal("a never reached its update")
	}
	errB := make(chan error, 1)
	go func() { errB <- safely(b) }()
	select {
	case err := <-errA:
		if err != nil {
			t.Fatalf("a: %v", err)
		}
	case <-time.After(testWait):
		t.Fatal("a did not finish")
	}
	select {
	case err := <-errB:
		if err == nil {
			t.Fatal("b: want the failure")
		}
	case <-time.After(testWait):
		t.Fatal("b did not finish")
	}
	got, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	if string(got) != edited {
		t.Fatalf("a's go.mod edit was erased by b's restore:\n%s", got)
	}
}

func TestModLockWaitsForTheHolderAndGivesUpWithItsContext(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := t.TempDir()
	pkg := t.TempDir()
	first, err := acquireModLock(context.Background(), &bytes.Buffer{}, pkg, root)
	if err != nil || first == nil {
		t.Fatalf("a free module lock must be taken: %v %v", first, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := acquireModLock(ctx, &bytes.Buffer{}, pkg, root); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a held module lock must wait, then give up with the context: %v", err)
	}
	got := make(chan error, 1)
	go func() {
		l, err := acquireModLock(context.Background(), &bytes.Buffer{}, pkg, root)
		if err == nil {
			err = l.Release()
		}
		got <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-got:
		if err != nil {
			t.Fatalf("the waiter must take the lock once it is released: %v", err)
		}
	case <-time.After(testWait):
		t.Fatal("the waiter never took the lock once it was released")
	}
}

// A waiting gen says so, once, naming the lock; the wait still ends with its
// context.
func TestModLockSaysOnceThatItIsWaiting(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := t.TempDir()
	pkg := t.TempDir()
	holder, err := acquireModLock(context.Background(), &bytes.Buffer{}, pkg, root)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = acquireModLock(ctx, &out, pkg, root) // several polls fit in 300 ms
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the wait must end with the context: %v", err)
	}
	msg := out.String()
	if n := strings.Count(msg, "waiting for another gen on this module"); n != 1 {
		t.Fatalf("want the waiting line once, got %d:\n%s", n, msg)
	}
	if !strings.Contains(msg, modLockSuffix) || !strings.Contains(msg, "lsof or fuser") {
		t.Fatalf("the line must name the lock file and the way to find the holder:\n%s", msg)
	}
	if strings.Count(msg, "\n") != 1 {
		t.Fatalf("want one line:\n%s", msg)
	}
}

// The module lock is not given to the update: an orphan the update leaves behind
// must not keep other packages' gens waiting.
func TestGenDoesNotHandTheModuleLockToTheUpdate(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := module(t)
	oldGo := runGo
	defer func() { runGo = oldGo }()
	var held []*os.File
	runGo = func(ctx context.Context, _ string, _, _ *os.File, _ ...string) error {
		held, _ = ctx.Value(holdKey{}).([]*os.File)
		return nil
	}
	if err := generate(root, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(held) == 0 {
		t.Fatal("the package lock must still be handed to the update")
	}
	// Without the module lock in held, a package lock alone is what the child got:
	// on the flock platforms that is the directory (and the cache file); the module
	// lock would be one more. The module root here is the package directory, so
	// the count is the package lock's own.
	l, err := acquireGenLock(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	if len(held) > len(l.files()) {
		t.Fatalf("the update was handed %d files, the package lock is %d: the module lock leaked", len(held), len(l.files()))
	}
}

func TestGenRefusesWhenItCannotGetTheModuleLockBeforeItsContextEnds(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := module(t)
	// The package is a subdirectory, so that the module root is not the package
	// directory the package lock holds.
	pkg := filepath.Join(root, "p")
	if err := os.Mkdir(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "main.go"), []byte("package p\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	holder, err := acquireModLock(context.Background(), &bytes.Buffer{}, t.TempDir(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	ran := false
	oldGo, oldCtx := runGo, interruptContext
	defer func() { runGo, interruptContext = oldGo, oldCtx }()
	runGo = func(context.Context, string, *os.File, *os.File, ...string) error { ran = true; return nil }
	interruptContext = func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 100*time.Millisecond)
	}
	func() {
		defer func() { // a guard that let nil through would panic after running
			if r := recover(); r != nil {
				t.Errorf("generate went on without the module lock and panicked: %v", r)
			}
		}()
		err = generate(pkg, nil, nil)
	}()
	if err == nil || !errors.Is(err, context.DeadlineExceeded) || ran {
		t.Fatalf("a gen that never got the module lock must stop, not run: err %v ran %v", err, ran)
	}
	if _, serr := os.Stat(filepath.Join(pkg, "zz_hamadryad_prebuilt_test.go")); serr == nil {
		t.Fatal("a test file was written without the module lock")
	}
}

func TestModLockFailuresAreReturned(t *testing.T) {
	isolateCache(t)
	// Bounded: a failure wrongly waited on as a holder must fail, not hang.
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	pkg := t.TempDir()
	if _, err := acquireModLock(ctx, &bytes.Buffer{}, pkg, filepath.Join(t.TempDir(), "missing")); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Error("a module root that does not exist has no identity: want the error")
	}
	root := t.TempDir()

	oldOpen := osOpenFile
	osOpenFile = func(string, int, os.FileMode) (*os.File, error) { return nil, errors.New("no open") }
	_, err := acquireModLock(ctx, &bytes.Buffer{}, pkg, root)
	osOpenFile = oldOpen
	if err == nil || err.Error() != "no open" {
		t.Errorf("an open failure must be returned as it is: %v", err)
	}

	oldLock := modLockFile
	modLockFile = func(*os.File) error { return errors.New("no lock") }
	start := time.Now()
	short, cancel := context.WithTimeout(ctx, time.Second) // a wait would end here, wrongly
	defer cancel()
	_, err = acquireModLock(short, &bytes.Buffer{}, pkg, root)
	modLockFile = oldLock
	if err == nil || !strings.Contains(err.Error(), "no lock") || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a lock failure other than a holder must be returned, not waited on: %v", err)
	}
	if time.Since(start) > 40*time.Millisecond {
		t.Errorf("a lock failure other than a holder was waited on for %v", time.Since(start))
	}
}
