//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// subpackage makes a module with one package below its root, so that the module
// root is not the directory the package lock holds.
func subpackage(t *testing.T) (root, pkg string) {
	t.Helper()
	root = module(t)
	pkg = filepath.Join(root, "p")
	if err := os.Mkdir(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "main.go"), []byte("package p\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, pkg
}

// genHoldsTheModule runs generate(pkg) with the update stubbed, and reports what
// another gen trying the module lock got while the update ran.
func genHoldsTheModule(t *testing.T, root, pkg string) (during error) {
	t.Helper()
	old := runGo
	defer func() { runGo = old }()
	runGo = func(context.Context, string, *os.File, *os.File, ...string) error {
		l, err := tryModLock(t.TempDir(), root)
		if err == nil {
			l.Release()
		}
		during = err
		return nil
	}
	if err := generate(pkg, nil, nil); err != nil {
		t.Fatalf("gen must not refuse for want of a usable cache: %v", err)
	}
	return during
}

// With no HOME there is no cache directory, and the package lock goes on with
// the directory flock alone: the module lock must too, not refuse the gen.
func TestGenWithoutACacheStillHoldsTheModuleLock(t *testing.T) {
	skipIfFcntlLocks(t)
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, "")
	}
	root, pkg := subpackage(t)
	if during := genHoldsTheModule(t, root, pkg); !errors.Is(during, errLocked) {
		t.Fatalf("another gen must be held off while this one runs: %v", during)
	}
}

// A read-only cache cannot hold a lock file either: same, no refusal.
func TestGenWithAReadOnlyCacheStillHoldsTheModuleLock(t *testing.T) {
	skipIfFcntlLocks(t)
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	isolateCache(t)
	root, pkg := subpackage(t)
	p, err := lockPathWith(root, modLockSuffix) // creates the lock directory
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(p), 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Dir(p), 0o700)
	if during := genHoldsTheModule(t, root, pkg); !errors.Is(during, errLocked) {
		t.Fatalf("another gen must be held off while this one runs: %v", during)
	}
}

// A module root that cannot be opened is reported with its own cause, not
// replaced by what locking a missing descriptor says.
func TestModLockReportsWhyTheModuleRootCannotBeOpened(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := t.TempDir()
	cause := errors.New("root refused")
	old := osOpenFile
	defer func() { osOpenFile = old }()
	osOpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
		if name == root {
			return nil, cause
		}
		return old(name, flag, perm)
	}
	l, err := tryModLock(t.TempDir(), root)
	if err == nil {
		l.Release()
	}
	if !errors.Is(err, cause) {
		t.Fatalf("want the open error of the module root, got %v", err)
	}
}

// With a cache and a directory that cannot be locked, the cache file alone
// serves.
func TestModLockFallsBackToTheCacheFileWhereDirectoriesCannotBeLocked(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	old := dirLockFile
	defer func() { dirLockFile = old }()
	dirLockFile = func(*os.File) error { return syscall.ENOLCK }
	root := t.TempDir()
	l, err := tryModLock(t.TempDir(), root)
	if err != nil || l == nil {
		t.Fatalf("the cache file must serve: %v %v", l, err)
	}
	defer l.Release()
	if len(l.files()) != 1 {
		t.Fatalf("want the cache file alone, got %d", len(l.files()))
	}
	l2, err := tryModLock(t.TempDir(), root)
	if err == nil {
		l2.Release()
	}
	if !errors.Is(err, errLocked) {
		t.Fatalf("the cache file must exclude a second gen: %v", err)
	}
}
