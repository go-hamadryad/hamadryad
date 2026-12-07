package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/cobra/gen"
)

// TestMain points every cache variable at a scratch directory: no test may
// touch the real user cache.
func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "hamadryad-cache")
	if err != nil {
		panic(err)
	}
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		os.Setenv(k, d)
	}
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

func isolateCache(t *testing.T) string {
	t.Helper()
	c := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, c)
	}
	return c
}

// caseVariant returns d with the case of its last element swapped, or skips
// when the file system tells the two spellings apart.
func caseVariant(t *testing.T) (dir, variant string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "PkgDir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	variant = filepath.Join(filepath.Dir(dir), "pkgdir")
	a, _ := os.Stat(dir)
	b, err := os.Stat(variant)
	if err != nil || !os.SameFile(a, b) {
		t.Skip("case-sensitive file system")
	}
	return dir, variant
}

func TestLockPathIsDeterministicAndOutsideDir(t *testing.T) {
	c := isolateCache(t)
	d := t.TempDir()
	a, err := lockPath(d)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := lockPath(d)
	if a != b {
		t.Fatalf("not deterministic: %s vs %s", a, b)
	}
	rel, err := filepath.Rel(d, a)
	if err != nil || !strings.HasPrefix(rel, "..") {
		t.Fatalf("lock %s lies inside %s", a, d)
	}
	if !strings.Contains(a, filepath.Base(c)) || !strings.HasSuffix(a, lockSuffix) || filepath.Base(filepath.Dir(a)) != "genlock" {
		t.Fatalf("unexpected location %s", a)
	}
	other, _ := lockPath(t.TempDir())
	if other == a {
		t.Fatal("two directories share a lock")
	}
}

func TestLockPathFollowsSymlinks(t *testing.T) {
	isolateCache(t)
	d := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(d, link); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	a, _ := lockPath(d)
	b, err := lockPath(link)
	if err != nil || a != b {
		t.Fatalf("%s vs %s (%v)", a, b, err)
	}
}

// The name is the directory's identity, not its spelling.
func TestLockPathIgnoresTheCaseOfThePath(t *testing.T) {
	isolateCache(t)
	d, v := caseVariant(t)
	a, err := lockPath(d)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := lockPath(v); err != nil || a != b {
		t.Fatalf("%s vs %s (%v)", a, b, err)
	}
}

func TestLockPathRefusesWithoutACacheDir(t *testing.T) {
	if runtime.GOOS == "plan9" || runtime.GOOS == "js" {
		t.Skip("no cache dir variable")
	}
	d := staleDir(t)
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, "")
	}
	_, err := lockPath(d)
	if err == nil || !strings.Contains(err.Error(), cacheHint()) {
		t.Fatalf("want the refusal naming %s: %v", cacheHint(), err)
	}
	if !usesCacheFile {
		return // gen locks the directory itself and needs no cache here
	}
	// And gen refuses before touching anything, for that cause.
	ran := noGoRun(t)
	if err := generate(d, nil, nil); err == nil || !strings.Contains(err.Error(), cacheHint()) || *ran {
		t.Fatalf("err %v ran %v", err, *ran)
	}
	b, _ := os.ReadFile(filepath.Join(d, "zz_hamadryad_prebuilt.go"))
	if string(b) != genStale || exists(filepath.Join(d, gen.TestFile)) {
		t.Fatal("the directory was touched")
	}
}

func TestCacheLockRefusesWithoutACacheDirNamingTheCause(t *testing.T) {
	if runtime.GOOS == "plan9" || runtime.GOOS == "js" {
		t.Skip("no cache dir variable")
	}
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, "")
	}
	l, err := acquireCacheLock(t.TempDir())
	if err == nil || l != nil || !strings.Contains(err.Error(), cacheHint()) {
		t.Fatalf("want the refusal naming %s: %v", cacheHint(), err)
	}
}

func TestCacheHintNamesOnlyWhatTheSystemReads(t *testing.T) {
	h := cacheHint()
	switch runtime.GOOS {
	case "darwin", "ios":
		if h != "HOME" {
			t.Fatalf("darwin ignores XDG_CACHE_HOME: %q", h)
		}
	case "windows":
		if h != "LocalAppData" {
			t.Fatalf("%q", h)
		}
	}
}

// A relative cache root would put the lock in the working directory, which can
// be the package: it is refused.
func TestLockPathRefusesARelativeCacheRoot(t *testing.T) {
	if runtime.GOOS == "plan9" || runtime.GOOS == "js" {
		t.Skip("no cache dir variable")
	}
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, "relative/cache")
	}
	if _, err := lockPath(t.TempDir()); err == nil {
		t.Fatal("a relative cache dir must be refused")
	}
}

func TestLockPathReportsEachFailure(t *testing.T) {
	isolateCache(t)
	if _, err := lockPath(filepath.Join(t.TempDir(), "missing")); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("a missing directory: %v", err)
	}
	// The cache location is a file: the lock directory cannot be created.
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(k, f)
	}
	d := staleDir(t)
	if _, err := lockPath(d); err == nil || !strings.Contains(err.Error(), "genlock") {
		t.Fatalf("an unusable cache: %v", err)
	}
	if !usesCacheFile {
		return
	}
	ran := noGoRun(t)
	if err := generate(d, nil, nil); err == nil || !strings.Contains(err.Error(), "genlock") || *ran {
		t.Fatalf("gen must refuse for that cause: %v ran %v", err, *ran)
	}
}

func TestSecondLockOnOneDirectoryIsRefusedWithItsFullPath(t *testing.T) {
	isolateCache(t)
	d := t.TempDir()
	p, err := lockPath(d)
	if err != nil {
		t.Fatal(err)
	}
	first, err := lockDir(p)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	second, err := lockDir(p)
	if err == nil || second != nil || !strings.Contains(err.Error(), p) {
		t.Fatalf("want a refusal naming %s: %v", p, err)
	}
}

func TestGenLeavesOnlyTheGeneratedFilesInThePackage(t *testing.T) {
	isolateCache(t)
	d := staleDir(t)
	before := listing(t, d)
	old := runGo
	defer func() { runGo = old }()
	runGo = func(_ context.Context, dir string, _, _ *os.File, _ ...string) error {
		return os.WriteFile(filepath.Join(dir, gen.TablesFile), []byte(genStale), 0o644)
	}
	if err := generate(d, nil, nil); err != nil {
		t.Fatal(err)
	}
	want := append(slices.Clone(before), gen.TestFile)
	if !slices.Contains(want, gen.TablesFile) {
		want = append(want, gen.TablesFile)
	}
	slices.Sort(want)
	if got := listing(t, d); !slices.Equal(got, want) {
		t.Fatalf("package directory holds %v, want %v", got, want)
	}
}

func listing(t *testing.T, d string) []string {
	t.Helper()
	es, err := os.ReadDir(d)
	if err != nil {
		t.Fatal(err)
	}
	var n []string
	for _, e := range es {
		n = append(n, e.Name())
	}
	slices.Sort(n)
	return n
}
