package gen

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-hamadryad/hamadryad/cobra"
)

func newRoot() *cobra.Command {
	root := &cobra.Command{Use: "tool", Short: "a tool"}
	root.AddCommand(&cobra.Command{Use: "run", Short: "run", Run: func(*cobra.Command, []string) {}})
	root.Flags().String("x", "", "an x")
	return root
}

// fakeTB records what Check reports.
type fakeTB struct{ errs, fatals []string }

func (f *fakeTB) Helper() {}
func (f *fakeTB) Fatalf(format string, a ...any) {
	f.fatals = append(f.fatals, fmt.Sprintf(format, a...))
}
func (f *fakeTB) Errorf(format string, a ...any) { f.errs = append(f.errs, fmt.Sprintf(format, a...)) }

func pkgDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/tool\n\ngo 1.24\n")
	write("main.go", "// Package main is a tool.\npackage main\n\nimport _ \""+HamadryadPath+"\"\n\nfunc main() {}\n")
	return d
}

// stubDeps replaces listDeps for the test.
func stubDeps(t *testing.T, deps []string, err error) {
	t.Helper()
	old := listDeps
	listDeps = func(string, string) ([]string, error) { return deps, err }
	t.Cleanup(func() { listDeps = old })
}

func TestCobraPathOfFallsBackToTheDependencies(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "main.go"), []byte("package main\n\nimport _ \"example.com/app/cli\"\n\nfunc main() {}\n"), 0o644)
	for _, tc := range []struct {
		name    string
		deps    []string
		err     error
		want    string
		errPart string
	}{
		{"hamadryad below", []string{"fmt", "example.com/app/cli", HamadryadPath}, nil, HamadryadPath, ""},
		{"upstream below", []string{"example.com/app/cli", CobraPath}, nil, CobraPath, ""},
		{"both below", []string{HamadryadPath, CobraPath}, nil, "", "imports both"},
		{"neither below", []string{"fmt"}, nil, "", "imports neither"},
		{"go list fails", nil, errors.New("boom"), "", "listing the dependencies"},
	} {
		stubDeps(t, tc.deps, tc.err)
		got, err := CobraPathOf(d)
		if tc.errPart != "" {
			if err == nil || !strings.Contains(err.Error(), tc.errPart) {
				t.Errorf("%s: %q, %v", tc.name, got, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%s: %q, %v", tc.name, got, err)
		}
	}
	// Direct imports decide without asking go list.
	stubDeps(t, nil, errors.New("must not be called"))
	if got, err := CobraPathOf(pkgDir(t)); err != nil || got != HamadryadPath {
		t.Errorf("direct: %q %v", got, err)
	}
}

func TestListDepsRunsGoList(t *testing.T) {
	d := pkgDir(t)
	os.WriteFile(filepath.Join(d, "main.go"), []byte("package main\n\nimport _ \"fmt\"\n\nfunc main() {}\n"), 0o644)
	for _, tags := range []string{"", "hamadryad"} {
		deps, err := listDeps(d, tags)
		if err != nil || !strings.Contains(strings.Join(deps, " "), "fmt") {
			t.Fatalf("%q: %v %v", tags, deps, err)
		}
	}
	if _, err := listDeps(filepath.Join(d, "nope"), ""); err == nil {
		t.Fatal("a missing directory must fail")
	}
}

func TestCobraPathOf(t *testing.T) {
	stubDeps(t, nil, nil)
	src := func(imports ...string) string {
		s := "package main\n\n"
		for _, i := range imports {
			s += "import _ \"" + i + "\"\n"
		}
		return s + "\nfunc main() {}\n"
	}
	dir := func(files map[string]string) string {
		d := t.TempDir()
		for n, b := range files {
			if err := os.WriteFile(filepath.Join(d, n), []byte(b), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	for _, tc := range []struct {
		name    string
		files   map[string]string
		want    string
		errPart string
	}{
		{"hamadryad", map[string]string{"main.go": src(HamadryadPath)}, HamadryadPath, ""},
		{"upstream", map[string]string{"main.go": src(CobraPath)}, CobraPath, ""},
		{"both in one file", map[string]string{"main.go": src(HamadryadPath, CobraPath)}, "", "imports both"},
		{"both in two files", map[string]string{"a.go": src(HamadryadPath), "b.go": src(CobraPath)}, "", "imports both"},
		{"neither", map[string]string{"main.go": src("fmt")}, "", "imports neither"},
		{"only a subpackage", map[string]string{"main.go": src(HamadryadPath + "/doc")}, "", "imports neither"},
		{"a test file's import does not count", map[string]string{"main.go": src(HamadryadPath), "a_test.go": "package main\n\nimport _ \"" + CobraPath + "\"\n"}, HamadryadPath, ""},
		{"a build-excluded file's import does not count", map[string]string{"main.go": src(HamadryadPath), "x.go": "//go:build never\n\n" + src(CobraPath)}, HamadryadPath, ""},
		{"no Go source", map[string]string{}, "", "reading the imports"},
		{"unparsable", map[string]string{"main.go": "package main\nimport"}, "", "reading the imports"},
	} {
		got, err := CobraPathOf(dir(tc.files))
		if tc.errPart != "" {
			if err == nil || !strings.Contains(err.Error(), tc.errPart) {
				t.Errorf("%s: want error containing %q, got %q, %v", tc.name, tc.errPart, got, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	if _, err := CobraPathOf(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("a missing directory must fail")
	}
}

func TestCheckUpdateRefusesAnAmbiguousPackage(t *testing.T) {
	d := pkgDir(t)
	os.WriteFile(filepath.Join(d, "b.go"), []byte("package main\n\nimport _ \""+CobraPath+"\"\n"), 0o644)
	*update = true
	tb := &fakeTB{}
	Check(tb, d, newRoot)
	*update = false
	if len(tb.fatals) != 1 || !strings.Contains(tb.fatals[0], "imports both") {
		t.Fatalf("%+v", tb)
	}
	if _, err := os.Stat(filepath.Join(d, TablesFile)); err == nil {
		t.Fatal("tables were written for an ambiguous package")
	}
}

func TestCheckUpdateWritesTablesForTheRoutesCobra(t *testing.T) {
	d := pkgDir(t)
	os.WriteFile(filepath.Join(d, "main.go"), []byte("package main\n\nimport _ \""+CobraPath+"\"\n\nfunc main() {}\n"), 0o644)
	*update = true
	tb := &fakeTB{}
	Check(tb, d, newRoot)
	*update = false
	b, _ := os.ReadFile(filepath.Join(d, TablesFile))
	if len(tb.fatals) != 0 || !strings.Contains(string(b), "import cobra \""+CobraPath+"\"") {
		t.Fatalf("%+v\n%s", tb, b)
	}
}

func TestInputHashFollowsItsInputs(t *testing.T) {
	d := pkgDir(t)
	h0, err := InputHash(d)
	if err != nil || len(h0) != 64 {
		t.Fatalf("hash %q: %v", h0, err)
	}
	again, _ := InputHash(d)
	if again != h0 {
		t.Fatal("not deterministic")
	}
	// Ignored: tests and generated files.
	os.WriteFile(filepath.Join(d, "a_test.go"), []byte("package main"), 0o644)
	os.WriteFile(filepath.Join(d, TablesFile), []byte("package main"), 0o644)
	if h, _ := InputHash(d); h != h0 {
		t.Fatal("tests or generated files changed the hash")
	}
	// Counted: a source, go.mod, go.sum.
	for name, body := range map[string]string{"main.go": "package main\n\nfunc main() { _ = 1 }\n", "go.mod": "module example.com/other\n", "go.sum": "x y z\n", "extra.go": "package main\n"} {
		d2 := pkgDir(t)
		os.WriteFile(filepath.Join(d2, name), []byte(body), 0o644)
		if h, _ := InputHash(d2); h == h0 {
			t.Errorf("changing %s left the hash alone", name)
		}
	}
	if _, err := InputHash(filepath.Join(d, "nope")); err == nil {
		t.Fatal("a missing dir hashed")
	}
	// Bounded: the walk up to the filesystem root must end.
	noModule := make(chan error, 1)
	go func() { _, err := InputHash(t.TempDir()); noModule <- err }()
	select {
	case err := <-noModule:
		if err == nil {
			t.Fatal("a dir with no module hashed")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the walk up never ends")
	}
}

func TestInputHashReportsUnreadableInputs(t *testing.T) {
	d := pkgDir(t)
	// go.sum that cannot be read (a directory) is an error; an absent one is not.
	if err := os.Mkdir(filepath.Join(d, "go.sum"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := InputHash(d); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an unreadable go.sum: %v", err)
	}
	// A source that cannot be read.
	d2 := pkgDir(t)
	f := filepath.Join(d2, "main.go")
	os.Chmod(f, 0o000)
	if _, err := os.ReadFile(f); err == nil {
		t.Skip("file permissions are not enforced here")
	}
	if _, err := InputHash(d2); err == nil || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("an unreadable source: %v", err)
	}
}

func TestInputHashWhenTheWorkingDirectoryIsGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a removed working directory cannot be left on windows")
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	gone := t.TempDir()
	if err := os.Chdir(gone); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err := os.Remove(gone); err != nil {
		t.Skip("cannot remove the working directory here")
	}
	t.Setenv("PWD", "") // else Getwd trusts a PWD that still names the removed directory
	if _, err := os.Getwd(); err == nil {
		t.Skip("this system still reports a removed working directory")
	}
	// A relative dir needs the working directory to become absolute.
	if _, err := moduleRoot("rel"); err == nil || strings.Contains(err.Error(), "no go.mod") {
		t.Fatal("moduleRoot without a working directory")
	}
}

func TestSourceIsGoAndRoundTripsText(t *testing.T) {
	p := &cobra.Prebuilt{Format: cobra.PrebuiltFormat, InputHash: "abc", Commands: []cobra.PrebuiltCommand{{Path: "tool", Sig: 0xdeadbeef, Help: "h \"q\"\n", Usage: "u\t\n"}},
		Plans: []cobra.FlagPlan{{Set: "to\"ol", First: "v", Cap: 4}}}
	src, err := Source(p, "main", CobraPath, optIn)
	if err == nil {
		if h, herr := Source(p, "main", HamadryadPath, optOut); herr != nil || !strings.Contains(string(h), `"`+HamadryadPath+`"`) || strings.Contains(string(h), "spf13") {
			t.Fatalf("%v\n%s", herr, h)
		}
		if ht := string(TestSource("main", HamadryadPath)); !strings.Contains(ht, `"`+HamadryadPath+`/gen"`) || strings.Contains(ht, "spf13") {
			t.Fatalf("%s", ht)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.AllErrors); err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	s := string(src)
	for _, want := range []string{"//go:build hamadryad", "package main", `"github.com/spf13/cobra"`, "0xdeadbeef", `"h \"q\"\n"`, `"u\t\n"`, `InputHash: "abc"`, "RegisterPrebuilt(&hamadryadPrebuilt)", `{Set: "to\"ol", First: "v", Cap: 4}`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in\n%s", want, s)
		}
	}
	ts := string(TestSource("main", CobraPath))
	if _, err := parser.ParseFile(token.NewFileSet(), "x_test.go", ts, parser.AllErrors); err != nil || !strings.Contains(ts, `"github.com/spf13/cobra/gen"`) || !strings.Contains(ts, "//go:build hamadryad") {
		t.Fatalf("%v\n%s", err, ts)
	}
}

// The generated test is opt-in (`//go:build hamadryad`) on BOTH routes: its
// input hash covers go.mod and go.sum, so tagless it would go red on every
// dependency bump. The tables file is on by default only on the default route.
func TestBuildConstraintPerRoute(t *testing.T) {
	p := &cobra.Prebuilt{Format: cobra.PrebuiltFormat, InputHash: "abc"}
	for _, tc := range []struct {
		path, tables, advice string
	}{
		{HamadryadPath, "//go:build !hamadryad_notables\n", "do not build with -tags hamadryad_notables"},
		{CobraPath, "//go:build hamadryad\n", "build with -tags hamadryad"},
	} {
		src, err := Source(p, "main", tc.path, map[string]string{HamadryadPath: optOut, CobraPath: optIn}[tc.path])
		if err != nil || !strings.Contains(string(src), tc.tables) {
			t.Errorf("tables for %s: want %q in\n%s (%v)", tc.path, tc.tables, src, err)
		}
		ts := string(TestSource("main", tc.path))
		if !strings.Contains(ts, "//go:build hamadryad\n") || strings.Contains(ts, "hamadryad_notables") {
			t.Errorf("test file for %s must be opt-in in\n%s", tc.path, ts)
		}
		if got := buildAdvice(tc.path); !strings.Contains(got, tc.advice) {
			t.Errorf("advice for %s = %q, want %q", tc.path, got, tc.advice)
		}
	}
}

// The tables file is on by default only when the route resolves to
// HamadryadPath both tagless and under -tags hamadryad.
func TestTablesConstraint(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "main.go"), []byte("package main\n\nimport _ \"example.com/app/cli\"\n\nfunc main() {}\n"), 0o644)
	old := listDeps
	t.Cleanup(func() { listDeps = old })
	byTag := func(bare, tagged string, err error) {
		listDeps = func(_, tags string) ([]string, error) {
			if tags == "" {
				return []string{bare}, err
			}
			return []string{tagged}, nil
		}
	}
	for _, tc := range []struct {
		name       string
		bare, tag  string
		err        error
		cobraPath  string
		want       string
		whyContain string
	}{
		{"default route both ways", HamadryadPath, HamadryadPath, nil, HamadryadPath, optOut, ""},
		{"switches cobra by tag", CobraPath, HamadryadPath, nil, HamadryadPath, optIn, "builds against " + CobraPath},
		{"tagless unresolvable", "fmt", HamadryadPath, nil, HamadryadPath, optIn, "cannot be resolved"},
		{"go list fails tagless", "", HamadryadPath, errors.New("boom"), HamadryadPath, optIn, "cannot be resolved"},
		{"drop-in route", HamadryadPath, CobraPath, nil, CobraPath, optIn, ""},
	} {
		byTag(tc.bare, tc.tag, tc.err)
		got, why := TablesConstraint(d, tc.cobraPath)
		if got != tc.want || (tc.whyContain == "") != (why == "") || !strings.Contains(why, tc.whyContain) {
			t.Errorf("%s: %q, %q", tc.name, got, why)
		}
	}
}

func TestNoTablesMessage(t *testing.T) {
	if got := noTablesMessage(pkgDir(t)); !strings.Contains(got, "do not build with -tags hamadryad_notables") {
		t.Errorf("default route: %q", got)
	}
	if got := noTablesMessage(filepath.Join(t.TempDir(), "nope")); !strings.Contains(got, "run hamadryad gen (") {
		t.Errorf("unreadable dir: %q", got)
	}
}

func TestPackageOf(t *testing.T) {
	d := pkgDir(t)
	pkg, err := PackageOf(d)
	if err != nil || pkg != "main" {
		t.Fatalf("%q %v", pkg, err)
	}
	if _, err := PackageOf(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no Go package") {
		t.Fatalf("an empty dir has no package: %v", err)
	}
	if _, err := PackageOf(filepath.Join(d, "nope")); err == nil || strings.Contains(err.Error(), "no Go package") || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a missing dir must report the read error: %v", err)
	}
	// Tests and generated files are skipped.
	os.WriteFile(filepath.Join(d, "a_test.go"), []byte("package other_test\n"), 0o644)
	os.WriteFile(filepath.Join(d, TablesFile), []byte("package other\n"), 0o644)
	if pkg, _ := PackageOf(d); pkg != "main" {
		t.Fatalf("%q", pkg)
	}
	// An unreadable source reports why, not "no package".
	d2 := t.TempDir()
	f := filepath.Join(d2, "x.go")
	os.WriteFile(f, []byte("package x\n"), 0o000)
	if _, err := os.ReadFile(f); err == nil {
		t.Skip("file permissions are not enforced here")
	}
	if _, err := PackageOf(d2); err == nil || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("an unreadable source: %v", err)
	}
	// Check reports it as fatal when generating.
	*update = true
	tb := &fakeTB{}
	Check(tb, d2, newRoot)
	*update = false
	if len(tb.fatals) == 0 {
		t.Fatalf("%+v", tb)
	}
	if PackageName([]byte("// package fake\npackage  foo \n")) != "foo" || PackageName([]byte("x")) != "" || PackageName([]byte("package \n")) != "" {
		t.Fatal("packageName")
	}
}

func TestCheckUpdateWritesTablesAndCheckVerifiesThem(t *testing.T) {
	d := pkgDir(t)
	*update = true
	tb := &fakeTB{}
	Check(tb, d, newRoot)
	*update = false
	if len(tb.fatals)+len(tb.errs) != 0 {
		t.Fatalf("%+v", tb)
	}
	b, err := os.ReadFile(filepath.Join(d, TablesFile))
	if err != nil || !strings.Contains(string(b), `Path: "tool run"`) || !strings.Contains(string(b), `{Set: "tool", First: "x", Cap: 2}`) {
		t.Fatalf("tables not written: %v\n%s", err, b)
	}

	// Without tables registered, Check is a failure, not a pass.
	cobra.RegisterPrebuilt(nil)
	tb = &fakeTB{}
	Check(tb, d, newRoot)
	if len(tb.fatals) != 1 || !strings.Contains(tb.fatals[0], "no tables") {
		t.Fatalf("%+v", tb)
	}

	// Registered tables from other inputs are stale.
	p, _ := cobra.GeneratePrebuilt(newRoot)
	p.InputHash = "old"
	cobra.RegisterPrebuilt(p)
	defer cobra.RegisterPrebuilt(nil)
	tb = &fakeTB{}
	Check(tb, d, newRoot)
	if len(tb.errs) != 1 || !strings.Contains(tb.errs[0], "other inputs") {
		t.Fatalf("%+v", tb)
	}

	// Matching inputs and tables verify clean.
	p.InputHash, _ = InputHash(d)
	tb = &fakeTB{}
	Check(tb, d, newRoot)
	if len(tb.errs)+len(tb.fatals) != 0 {
		t.Fatalf("%+v", tb)
	}

	// A tree that moved on makes the tables stale.
	moved := func() *cobra.Command { r := newRoot(); r.Short = "changed"; return r }
	tb = &fakeTB{}
	Check(tb, d, moved)
	if len(tb.errs) == 0 || !strings.Contains(strings.Join(tb.errs, "\n"), "stale") {
		t.Fatalf("%+v", tb)
	}

	// An input hash that cannot be computed is fatal.
	tb = &fakeTB{}
	Check(tb, filepath.Join(d, "nope"), newRoot)
	if len(tb.fatals) != 1 {
		t.Fatalf("%+v", tb)
	}
}

func TestHelpOutputDropsTheRootName(t *testing.T) {
	if got := helpOutput(newRoot, "tool run"); !strings.Contains(got, "Usage:\n  tool run") {
		t.Fatalf("%q", got)
	}
	if got := helpOutput(newRoot, "tool"); !strings.Contains(got, "Available Commands") {
		t.Fatalf("%q", got)
	}
	if got := helpOutput(newRoot, "tool nosuch"); !strings.HasPrefix(got, "error: ") {
		t.Fatalf("%q", got)
	}
}

func TestCheckUpdateNamesAPackageWithoutOne(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "go.mod"), []byte("module example.com/x\n"), 0o644)
	os.WriteFile(filepath.Join(d, "x.go"), []byte("// no clause\n"), 0o644)
	*update = true
	defer func() { *update = false }()
	tb := &fakeTB{}
	Check(tb, d, newRoot)
	if len(tb.fatals) != 1 || !strings.Contains(tb.fatals[0], "no Go package") {
		t.Fatalf("%+v", tb)
	}
}

func TestModuleRootReportsAFailingAbs(t *testing.T) {
	old := absPath
	absPath = func(string) (string, error) { return "", errors.New("no cwd") }
	defer func() { absPath = old }()
	if _, err := moduleRoot("rel"); err == nil || !strings.Contains(err.Error(), "no cwd") {
		t.Fatalf("%v", err)
	}
}

func TestModuleRootEndsAtTheFilesystemRoot(t *testing.T) {
	done := make(chan error, 1)
	go func() { _, err := moduleRoot(t.TempDir()); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "no go.mod") {
			t.Fatalf("%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the walk up never ends")
	}
}
