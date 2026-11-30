package gen

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	write("main.go", "// Package main is a tool.\npackage main\n\nfunc main() {}\n")
	return d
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
	if _, err := InputHash(t.TempDir()); err == nil {
		t.Fatal("a dir with no module hashed")
	}
}

func TestSourceIsGoAndRoundTripsText(t *testing.T) {
	p := &cobra.Prebuilt{Format: cobra.PrebuiltFormat, InputHash: "abc", Commands: []cobra.PrebuiltCommand{{Path: "tool", Sig: 0xdeadbeef, Help: "h \"q\"\n", Usage: "u\t\n"}}}
	src, err := Source(p, "main", CobraPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.AllErrors); err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	s := string(src)
	for _, want := range []string{"//go:build hamadryad", "package main", `"github.com/spf13/cobra"`, "0xdeadbeef", `"h \"q\"\n"`, `"u\t\n"`, `InputHash: "abc"`, "RegisterPrebuilt(&hamadryadPrebuilt)"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in\n%s", want, s)
		}
	}
	ts := string(TestSource("main", CobraPath))
	if _, err := parser.ParseFile(token.NewFileSet(), "x_test.go", ts, parser.AllErrors); err != nil || !strings.Contains(ts, `"github.com/spf13/cobra/gen"`) || !strings.Contains(ts, "//go:build hamadryad") {
		t.Fatalf("%v\n%s", err, ts)
	}
}

func TestPackageAndImport(t *testing.T) {
	d := pkgDir(t)
	pkg, path, err := packageAndImport(d)
	if err != nil || pkg != "main" || path != CobraPath {
		t.Fatalf("%q %q %v", pkg, path, err)
	}
	if _, _, err := packageAndImport(t.TempDir()); err == nil {
		t.Fatal("an empty dir has no package")
	}
	if _, _, err := packageAndImport(filepath.Join(d, "nope")); err == nil {
		t.Fatal("a missing dir has a package")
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
	if err != nil || !strings.Contains(string(b), `Path: "tool run"`) {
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
