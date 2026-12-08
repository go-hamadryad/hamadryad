package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Two gens on two packages of ONE module share go.mod and go.sum, and each
// snapshots them to put them back if its own update fails. The per-package lock
// does not exclude them from one another: B can snapshot the module before A's
// update edits go.mod, then fail and restore that older snapshot over A's
// finished edit. The module lock serializes them.
func TestGenOnTwoPackagesOfOneModuleDoesNotLoseTheOthersGoMod(t *testing.T) {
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
			<-aDone
			return errors.New("boom") // B fails and restores its snapshot
		}
		return errors.New("unexpected dir " + dir)
	}

	errA := make(chan error, 1)
	go func() { errA <- generate(a, nil, nil) }()
	<-aIn
	errB := make(chan error, 1)
	go func() { errB <- generate(b, nil, nil) }()
	if err := <-errA; err != nil {
		t.Fatalf("a: %v", err)
	}
	if err := <-errB; err == nil {
		t.Fatal("b: want the failure")
	}
	got, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	if string(got) != edited {
		t.Fatalf("a's go.mod edit was erased by b's restore:\n%s", got)
	}
}

func TestModLockWaitsForTheHolderAndGivesUpWithItsContext(t *testing.T) {
	root := t.TempDir()
	first, err := acquireModLock(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := acquireModLock(ctx, root); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a held module lock must wait, then give up with the context: %v", err)
	}
	got := make(chan error, 1)
	go func() {
		l, err := acquireModLock(context.Background(), root)
		if err == nil {
			err = l.Release()
		}
		got <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	if err := <-got; err != nil {
		t.Fatalf("the waiter must take the lock once it is released: %v", err)
	}
}

func TestGenRefusesWhenItCannotGetTheModuleLockBeforeItsContextEnds(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/tool\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package tool\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	holder, err := acquireModLock(context.Background(), root)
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
	err = generate(root, nil, nil)
	if err == nil || !errors.Is(err, context.DeadlineExceeded) || ran {
		t.Fatalf("a gen that never got the module lock must stop, not run: err %v ran %v", err, ran)
	}
	if _, serr := os.Stat(filepath.Join(root, "zz_hamadryad_prebuilt_test.go")); serr == nil {
		t.Fatal("a test file was written without the module lock")
	}
}
