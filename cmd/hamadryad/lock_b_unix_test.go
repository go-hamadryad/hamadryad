//go:build unix && !solaris && !illumos && !aix

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A gen on the module ROOT package holds the root directory as its package lock.
// An update orphaned by a killed gen keeps what it inherited, so it must not
// inherit the root directory: a subpackage gen's module lock IS a flock on that
// directory and would wait on the orphan for as long as it lives.
func TestAnOrphanedUpdateOfARootPackageGenDoesNotHoldTheModuleLock(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root, pkg := subpackage(t)
	oldGo := runGo
	defer func() { runGo = oldGo }()
	var orphan []*os.File // what a child that outlives gen still holds
	defer func() {
		for _, f := range orphan {
			f.Close()
		}
	}()
	runGo = func(ctx context.Context, _ string, _, _ *os.File, _ ...string) error {
		held, _ := ctx.Value(holdKey{}).([]*os.File)
		for _, f := range held {
			fd, err := syscall.Dup(int(f.Fd()))
			if err != nil {
				t.Error(err)
				continue
			}
			orphan = append(orphan, os.NewFile(uintptr(fd), f.Name()))
		}
		return nil
	}
	if err := generate(root, nil, nil); err != nil {
		t.Fatal(err)
	}
	l, err := tryModLock(pkg, root)
	if err != nil {
		t.Fatalf("a subpackage gen must not wait for an orphaned update of the root package: %v", err)
	}
	l.Release()
}

// inheritable drops the module root directory, and anything it cannot examine,
// and keeps cache files and the directories of other packages.
func TestInheritableDropsTheModuleRootDirectoryOnly(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	open := func(name string) *os.File {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	file := filepath.Join(t.TempDir(), "c")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rootDir, otherDir, cache := open(root), open(other), open(file)
	closed := open(file)
	closed.Close()

	got := inheritable([]*os.File{rootDir, cache, otherDir, closed}, root)
	if len(got) != 2 || got[0] != cache || got[1] != otherDir {
		t.Fatalf("want the cache file and the other directory, got %v", got)
	}
	got = inheritable([]*os.File{otherDir, cache}, filepath.Join(root, "missing"))
	if len(got) != 1 || got[0] != cache {
		t.Fatalf("a module root that cannot be examined drops every directory, got %v", got)
	}
}

// The wait line names what is waited on: the module root when its directory is
// the held object, so that lsof or fuser on it finds the holder.
func TestModLockWaitNamesTheDirectoryWhenTheDirectoryIsHeld(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	root := t.TempDir()
	d, err := lockModuleDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = acquireModLock(ctx, &out, t.TempDir(), root)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the wait must end with the context: %v", err)
	}
	msg := out.String()
	if !strings.Contains(msg, root) || strings.Contains(msg, modLockSuffix) {
		t.Fatalf("the line must name the directory, not the lock file:\n%s", msg)
	}
}

// A directory whose identity cannot be read is refused, never taken for another
// directory (which would flock the module root a second time and wait on the
// gen's own package lock).
func TestModLockRefusesWhenADirectoryIdentityCannotBeRead(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	cause := errors.New("no identity")
	old := dirIdentityOf
	defer func() { dirIdentityOf = old }()
	dirIdentityOf = func(string) (string, error) { return "", cause }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	l, err := acquireModLock(ctx, &bytes.Buffer{}, t.TempDir(), t.TempDir())
	if err == nil {
		l.Release()
	}
	if !errors.Is(err, cause) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want a refusal naming the cause, not a wait: %v", err)
	}
}

// Either directory failing is a refusal, and it names that directory.
func TestSameDirectoryRefusesWhicheverIdentityFails(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	cause := errors.New("no identity")
	old := dirIdentityOf
	defer func() { dirIdentityOf = old }()
	for _, bad := range []string{a, b} {
		dirIdentityOf = func(d string) (string, error) {
			if d == bad {
				return "", cause
			}
			return old(d)
		}
		same, err := sameDirectory(a, b)
		if same || !errors.Is(err, cause) || !strings.Contains(err.Error(), bad) {
			t.Fatalf("failing %s: want a refusal naming it, got %v %v", bad, same, err)
		}
	}
}

// A refusal names the object that refused. An update orphaned by a root-package
// gen holds the cache file and not the directory, so lsof or fuser on the
// directory finds nothing: the refusal must name the cache file.
func TestGenLockRefusalNamesTheCacheFileWhenItIsTheObjectHeld(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	d := t.TempDir()
	first, err := acquireGenLock(d)
	if err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Dup(int(first.also.Fd())) // the orphan keeps the cache file alone
	if err != nil {
		t.Fatal(err)
	}
	orphan := os.NewFile(uintptr(fd), "orphan")
	defer orphan.Close()
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	l, err := acquireGenLock(d)
	if err == nil {
		l.Release()
		t.Fatal("a second gen must be refused while the orphan holds the cache file")
	}
	cache, perr := lockPath(d)
	if perr != nil {
		t.Fatal(perr)
	}
	var held *lockedError
	if !errors.As(err, &held) || held.object != cache {
		t.Fatalf("want the refusal to name the cache file %s, got %v", cache, err)
	}
	if !strings.Contains(err.Error(), d) {
		t.Fatalf("the refusal must still name the directory %s: %v", d, err)
	}
}

// When the directory is what refused (no cache in use), it is the one named.
func TestGenLockRefusalNamesTheDirectoryWhenItIsTheObjectHeld(t *testing.T) {
	skipIfFcntlLocks(t)
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, "")
	}
	d := t.TempDir()
	f, err := lockModuleDir(d)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	l, err := acquireGenLock(d)
	if err == nil {
		l.Release()
		t.Fatal("a second gen must be refused while the directory is locked")
	}
	var held *lockedError
	if !errors.As(err, &held) || held.object != d {
		t.Fatalf("want the refusal to name the directory %s, got %v", d, err)
	}
}
