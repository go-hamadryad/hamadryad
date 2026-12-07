//go:build unix

package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestHelperHoldDir is not a test: re-executed by TestGenLockExcludesAnotherProcess
// it takes the gen lock of HAMADRYAD_DIR, says "held", and keeps it until its
// stdin closes.
func TestHelperHoldDir(t *testing.T) {
	if os.Getenv("HAMADRYAD_HELPER") != "holddir" {
		return
	}
	l, err := acquireGenLock(os.Getenv("HAMADRYAD_DIR"))
	if err != nil {
		os.Stdout.WriteString("refused: " + err.Error() + "\n")
		os.Exit(3)
	}
	defer l.Release()
	os.Stdout.WriteString("held\n")
	io.Copy(io.Discard, os.Stdin)
}

// holdInChild starts the helper holding dir's lock, under its own HOME, and
// returns once it reported "held". The returned func stops it and waits.
func holdInChild(t *testing.T, dir string) (stop func()) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperHoldDir$")
	cmd.Env = append(os.Environ(), "HAMADRYAD_HELPER=holddir", "HAMADRYAD_DIR="+dir)
	if !usesCacheFile {
		// The directory lock ignores the environment; the cache-file
		// platforms key the file by it and keep the parent's.
		home := t.TempDir()
		cmd.Env = append(cmd.Env, "HOME="+home, "XDG_CACHE_HOME="+home, "LocalAppData="+home)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(out).ReadString('\n')
	if line != "held\n" {
		in.Close()
		cmd.Wait()
		t.Fatalf("the helper did not take the lock: %q", line)
	}
	return func() {
		in.Close()
		cmd.Wait()
	}
}

// Proof that the lock excludes a second process: on flock platforms the lock is
// flock(2) on a descriptor of the package directory itself, so every spelling
// of the directory and every HOME exclude each other.
func TestGenLockExcludesAnotherProcess(t *testing.T) {
	isolateCache(t)
	d := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	linked := os.Symlink(d, link) == nil

	stop := holdInChild(t, d)
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()

	if l, err := acquireGenLock(d); err == nil {
		l.Release()
		t.Fatal("a second process took the lock of the same directory")
	}
	if linked {
		if l, err := acquireGenLock(link); err == nil {
			l.Release()
			t.Fatal("a symlink to the directory escaped the lock")
		}
	}
	// Control: an unrelated directory is free.
	other, err := acquireGenLock(t.TempDir())
	if err != nil {
		t.Fatalf("an unrelated directory is locked: %v", err)
	}
	other.Release()

	stop()
	stopped = true
	l, err := acquireGenLock(d)
	if err != nil {
		t.Fatalf("the lock outlived its holder: %v", err)
	}
	l.Release()
}

func TestGenLockExcludesACaseVariantOfThePath(t *testing.T) {
	isolateCache(t)
	d, v := caseVariant(t)
	first, err := acquireGenLock(d)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	if l, err := acquireGenLock(v); err == nil {
		l.Release()
		t.Fatal("a case variant of the path took a second lock")
	}
}

func TestGenLockRefusesAFile(t *testing.T) {
	if usesCacheFile {
		t.Skip("the cache-file platforms lock by identity, whatever it names")
	}
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if l, err := acquireGenLock(f); err == nil {
		l.Release()
		t.Fatal("a file is not a package directory")
	}
	if _, err := acquireGenLock(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing directory must be refused")
	}
}

type noSys struct{ os.FileInfo }

func (noSys) Sys() any { return nil }

func TestDirIdentityErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := dirIdentity(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a missing directory: %v", err)
	}
	fi, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inodeName(noSys{fi}, "d"); err == nil || !strings.Contains(err.Error(), "no inode") {
		t.Fatalf("a stat without an inode: %v", err)
	}
}

func TestReleaseOfALockThatCannotLockIsANoOp(t *testing.T) {
	if err := (&heldLock{}).Release(); err != nil {
		t.Fatal(err)
	}
}

func TestGenLockOfAMissingDirectoryIsNotExist(t *testing.T) {
	if usesCacheFile {
		t.Skip("the cache-file platforms fail in dirIdentity, covered above")
	}
	if _, err := acquireGenLock(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("want ErrNotExist: %v", err)
	}
}

// A file system that cannot lock a directory descriptor (NFS, CIFS) is not a
// holder: the identity-keyed cache file takes over.
func TestGenLockFallsBackToTheCacheFileWhereDirectoriesCannotBeLocked(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	for _, e := range []error{syscall.ENOLCK, syscall.EBADF, syscall.ENOTSUP, syscall.EOPNOTSUPP} {
		t.Run(e.Error(), func(t *testing.T) {
			isolateCache(t)
			old := dirLockFile
			defer func() { dirLockFile = old }()
			dirLockFile = func(*os.File) error { return e }
			d := t.TempDir()
			l, err := acquireGenLock(d)
			if err != nil {
				t.Fatalf("no fallback: %v", err)
			}
			defer l.Release()
			p, err := lockPath(d)
			if err != nil || !lockHeld(p) {
				t.Fatalf("the cache lock %s is not held (%v)", p, err)
			}
			if l2, err := acquireGenLock(d); err == nil {
				l2.Release()
				t.Fatal("the fallback does not exclude a second run")
			}
		})
	}
	// Another failure, and a holder, are refusals, not a reason to fall back.
	for _, e := range []error{syscall.EIO, errLocked} {
		old := dirLockFile
		dirLockFile = func(*os.File) error { return e }
		_, err := acquireGenLock(t.TempDir())
		dirLockFile = old
		if err == nil {
			t.Fatalf("%v must refuse", e)
		}
	}
}

// The fallback is chosen from one run's errno, and a TRANSIENT ENOLCK (kernel
// lock records exhausted, an NFSv3 lockd timeout) must not let that run in while
// another holds the directory flock: every run takes the cache file too.
func TestGenLockTransientENOLCKDoesNotSplitTheExclusion(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	isolateCache(t)
	d := t.TempDir()
	a, err := acquireGenLock(d) // run A: the directory flock works for it
	if err != nil {
		t.Fatal(err)
	}
	defer a.Release()
	old := dirLockFile
	defer func() { dirLockFile = old }()
	dirLockFile = func(*os.File) error { return syscall.ENOLCK } // run B: transient failure
	if b, err := acquireGenLock(d); err == nil {
		b.Release()
		t.Fatal("run B took the cache file while run A holds the directory: both would rewrite the package")
	}
	// The other order: B (falling back) holds first, A is refused by the cache file.
	a.Release()
	b, err := acquireGenLock(d)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release()
	dirLockFile = old
	if a2, err := acquireGenLock(d); err == nil {
		a2.Release()
		t.Fatal("run A got in beside a run holding the cache file")
	}
}

// Both locks are held, and both are dropped by Release.
func TestGenLockHoldsTheDirectoryAndTheCacheFile(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	isolateCache(t)
	d := t.TempDir()
	l, err := acquireGenLock(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := lockPath(d)
	if err != nil || !lockHeld(p) {
		t.Fatalf("the cache lock %s is not held (%v)", p, err)
	}
	if len(l.files()) != 2 {
		t.Fatalf("want the directory and the cache file handed to the child, got %d", len(l.files()))
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	if lockHeld(p) {
		t.Fatal("Release left the cache lock held")
	}
	again, err := acquireGenLock(d)
	if err != nil {
		t.Fatalf("the directory lock was not released: %v", err)
	}
	again.Release()
}

// A cache that cannot be used (no HOME) must not stop a gen the directory flock
// can serve; it only leaves the transient-ENOLCK window open.
func TestGenLockWorksWithoutACacheWhileTheDirectoryLockWorks(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, "")
	}
	d := t.TempDir()
	l, err := acquireGenLock(d)
	if err != nil {
		t.Fatalf("gen must work on the directory flock alone: %v", err)
	}
	defer l.Release()
	if len(l.files()) != 1 {
		t.Fatalf("want the directory alone, got %d", len(l.files()))
	}
	if l2, err := acquireGenLock(d); err == nil {
		l2.Release()
		t.Fatal("the directory flock alone does not exclude a second run")
	}
	// Without a cache, a directory that cannot be locked has no lock at all: refuse, naming the cause.
	old := dirLockFile
	defer func() { dirLockFile = old }()
	dirLockFile = func(*os.File) error { return syscall.ENOLCK }
	if _, err := acquireGenLock(t.TempDir()); err == nil || !strings.Contains(err.Error(), cacheHint()) {
		t.Fatalf("want a refusal naming %s: %v", cacheHint(), err)
	}
}

// A read-only cache is unusable too (the lock file cannot be created).
func TestGenLockWorksWithAReadOnlyCache(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	isolateCache(t)
	d := t.TempDir()
	p, err := lockPath(d) // creates the lock directory
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(p), 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Dir(p), 0o700)
	l, err := acquireGenLock(d)
	if err != nil {
		t.Fatalf("gen must work on the directory flock alone: %v", err)
	}
	defer l.Release()
	if len(l.files()) != 1 {
		t.Fatalf("want the directory alone, got %d", len(l.files()))
	}
}

func TestGenLockRefusalNamesTheAbsolutePath(t *testing.T) {
	if usesCacheFile {
		t.Skip("the cache file's refusal names its own path")
	}
	d := t.TempDir()
	first, err := acquireGenLock(d)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	wd, _ := os.Getwd()
	rel, err := filepath.Rel(wd, d)
	if err != nil {
		t.Skip("no relative spelling")
	}
	_, err = acquireGenLock(rel)
	if err == nil || !strings.Contains(err.Error(), d) {
		t.Fatalf("want the absolute path %s: %v", d, err)
	}
}
