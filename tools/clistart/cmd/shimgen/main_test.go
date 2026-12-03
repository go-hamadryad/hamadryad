package main

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRewriteImports(t *testing.T) {
	src := `package x

import (
	"fmt"
	flag "github.com/go-hamadryad/hamadryad/pflag" // keep this comment
	"github.com/go-hamadryad/hamadryad/cobra"
	"github.com/other/thing"
)

var _ = fmt.Sprint
`
	got, err := rewriteImports([]byte(src), rewrites())
	if err != nil {
		t.Fatal(err)
	}
	want := `package x

import (
	"fmt"
	flag "github.com/spf13/pflag" // keep this comment
	"github.com/spf13/cobra"
	"github.com/other/thing"
)

var _ = fmt.Sprint
`
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRewriteImportsLeavesOthersAlone(t *testing.T) {
	src := "package x\n\nimport \"github.com/go-hamadryad/hamadryad-other/pflag\"\nimport \"strings\"\n\nvar _ = strings.ToUpper\n"
	got, err := rewriteImports([]byte(src), rewrites())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("a path that only starts like ours was rewritten:\n%s", got)
	}
	// A path of OUR module that the shim does not carry is a refusal.
	_, err = rewriteImports([]byte("package x\n\nimport \"github.com/go-hamadryad/hamadryad/pflag/extra\"\n"), rewrites())
	if err == nil || !strings.Contains(err.Error(), "pflag/extra") {
		t.Fatalf("err = %v, want the refusal naming pflag/extra", err)
	}
	if _, err = rewriteImports([]byte("package x\n\nimport \"github.com/go-hamadryad/hamadryad\"\n"), rewrites()); err == nil {
		t.Fatal("the root module's own path is not carried either")
	}
}

func TestRewriteImportsErrorsOnBadSource(t *testing.T) {
	if _, err := rewriteImports([]byte("not go at all"), rewrites()); err == nil {
		t.Fatal("want a parse error")
	}
}

func TestRewriteImportsDoesNotAliasItsInput(t *testing.T) {
	src := []byte("package x\n\nimport \"github.com/go-hamadryad/hamadryad/pflag\"\n")
	keep := string(src)
	if _, err := rewriteImports(src, rewrites()); err != nil {
		t.Fatal(err)
	}
	if string(src) != keep {
		t.Fatal("the input was modified")
	}
}

func TestWanted(t *testing.T) {
	for name, want := range map[string]bool{
		"command.go":      true,
		"command_test.go": false,
		"LICENSE":         true,
		"LICENSE.txt":     true,
		"NOTICE":          true,
		"NOTICES":         false,
		"README.md":       false,
		"testdata":        false,
	} {
		if got := wanted(name); got != want {
			t.Errorf("wanted(%q) = %v, want %v", name, got, want)
		}
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCopyPackageEmptyIsAnError(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "only_test.go"), "package x\n")
	err := copyPackage(src, filepath.Join(t.TempDir(), "d"), rewrites())
	if err == nil || !strings.Contains(err.Error(), "holds no Go source") {
		t.Fatalf("err = %v, want the empty-directory refusal", err)
	}
}

func TestCopyPackageMissingSourceIsTheReadError(t *testing.T) {
	err := copyPackage(filepath.Join(t.TempDir(), "missing"), t.TempDir(), rewrites())
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Op != "open" || strings.Contains(err.Error(), "holds no Go source") {
		t.Fatalf("err = %v, want the directory read error", err)
	}
}

func TestCopyPackageDestinationUnderAFileIsTheMkdirError(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "a.go"), "package x\n")
	blocker := filepath.Join(t.TempDir(), "file")
	write(t, blocker, "x")
	err := copyPackage(src, filepath.Join(blocker, "sub"), rewrites())
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Op != "mkdir" {
		t.Fatalf("err = %v, want the mkdir error", err)
	}
}

func TestCopyPackageUnreadableFileIsTheReadError(t *testing.T) {
	src := t.TempDir()
	if err := os.Symlink(filepath.Join(src, "gone"), filepath.Join(src, "dangling.go")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	err := copyPackage(src, filepath.Join(t.TempDir(), "d"), rewrites())
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Op != "open" || strings.Contains(err.Error(), "expected") {
		t.Fatalf("err = %v, want the file read error, not a parse error", err)
	}
}

func TestCopyPackageUnwritableTargetIsAnError(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "a.go"), "package x\n")
	if err := os.Mkdir(filepath.Join(dst, "a.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyPackage(src, dst, rewrites()); err == nil {
		t.Fatal("a target that cannot be written must be an error")
	}
}

func TestRewriteImportsUnquoteErrorIsReturned(t *testing.T) {
	want := errors.New("boom")
	old := unquote
	unquote = func(string) (string, error) { return "", want }
	defer func() { unquote = old }()
	_, err := rewriteImports([]byte("package x\n\nimport \"strings\"\n"), rewrites())
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestCopyPackageBadSourceNamesTheFile(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "bad.go"), "not go")
	err := copyPackage(src, filepath.Join(t.TempDir(), "d"), rewrites())
	if err == nil || !strings.Contains(err.Error(), "bad.go") {
		t.Fatalf("err = %v, want it to name bad.go", err)
	}
}

func fakeTree(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	write(t, filepath.Join(src, "pflag", "p.go"), "package pflag\n\nconst P = 1\n")
	write(t, filepath.Join(src, "pflag", "p_test.go"), "package pflag\n")
	write(t, filepath.Join(src, "pflag", "LICENSE"), "lic\n")
	write(t, filepath.Join(src, "pflag", "testdata", "x"), "skip\n")
	write(t, filepath.Join(src, "cobra", "c.go"), "package cobra\n\nimport \"github.com/go-hamadryad/hamadryad/pflag\"\n\nconst C = pflag.P\n")
	write(t, filepath.Join(src, "cobra", "gen", "g.go"), "package gen\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra\"\n")
	write(t, filepath.Join(src, "pflag", "internal", "goflaghook", "h.go"), "package goflaghook\n")
	write(t, filepath.Join(src, "pflag", "x.go"), "package pflag\n\nimport _ \"github.com/go-hamadryad/hamadryad/pflag/internal/goflaghook\"\n")
	write(t, filepath.Join(src, "pflag", "goflag", "golangflag.go"), fakeGoflag)
	write(t, filepath.Join(src, "cobra", "doc", "d.go"), "package doc\n\nimport \"github.com/go-hamadryad/hamadryad/cobra\"\n\nconst D = cobra.C\n")
	write(t, filepath.Join(src, "cobra", "doc", "d_test.go"), "package doc\n")
	write(t, filepath.Join(src, "cobra", "doc", "go.mod"), "module github.com/go-hamadryad/hamadryad/cobra/doc\n\ngo 1.27\n\nrequire (\n\tgithub.com/go-hamadryad/hamadryad v0.5.2\n\tgithub.com/cpuguy83/go-md2man/v2 v2.0.6\n\tgithub.com/russross/blackfriday/v2 v2.1.0 // indirect\n)\n\nreplace github.com/go-hamadryad/hamadryad => ../../\n")
	// A nested module that is not carried, a directory without sources.
	write(t, filepath.Join(src, "cobra", "other", "go.mod"), "module example.com/other\n")
	write(t, filepath.Join(src, "cobra", "other", "o.go"), "package other\n")
	write(t, filepath.Join(src, "cobra", "empty", "README.md"), "x\n")
	return src
}

// fakeGoflag has the three functions bridgeSource turns into methods.
const fakeGoflag = `// Copyright header.

// Package goflag is the bridge.
package goflag

import (
	"flag"

	"github.com/go-hamadryad/hamadryad/pflag"
	"github.com/go-hamadryad/hamadryad/pflag/internal/goflaghook"
)

func PFlagFromGoFlag(g *flag.Flag) *pflag.Flag { return &pflag.Flag{Name: g.Name} }

func AddGoFlag(f *pflag.FlagSet, goflag *flag.Flag) { f.AddFlag(PFlagFromGoFlag(goflag)) }

func AddGoFlagSet(f *pflag.FlagSet, newSet *flag.FlagSet) {
	newSet.VisitAll(func(goflag *flag.Flag) {
		AddGoFlag(f, goflag)
	})
	goflaghook.AddParser(f, newSet)
}

func CopyToGoFlagSet(f *pflag.FlagSet, newSet *flag.FlagSet) {
	f.VisitAll(func(fl *pflag.Flag) { _ = fl })
}
`

func TestGenerate(t *testing.T) {
	src, out := fakeTree(t), filepath.Join(t.TempDir(), "o")
	wrote, err := generate(src, out, "1.24")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(out, "cobra"), filepath.Join(out, "pflag"), filepath.Join(out, "pflag-bridge")}; !reflect.DeepEqual(wrote, want) {
		t.Errorf("wrote %v, want %v", wrote, want)
	}
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(out, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got, want := read("cobra/go.mod"), "module github.com/spf13/cobra\n\ngo 1.24\n\nrequire (\n\tgithub.com/cpuguy83/go-md2man/v2 v2.0.6\n\tgithub.com/spf13/pflag v1.0.9\n)\n\nrequire github.com/russross/blackfriday/v2 v2.1.0 // indirect\n"; got != want {
		t.Errorf("cobra go.mod = %q, want %q", got, want)
	}
	for _, p := range []string{"pflag/go.mod", "pflag-bridge/go.mod"} {
		if got := read(p); got != "module github.com/spf13/pflag\n\ngo 1.24\n" {
			t.Errorf("%s = %q", p, got)
		}
	}
	// cobra/doc, a module of its own here, is a package of the cobra shim.
	if got := read("cobra/doc/d.go"); !strings.Contains(got, `"github.com/spf13/cobra"`) || strings.Contains(got, "go-hamadryad") {
		t.Errorf("cobra/doc is not carried and rewritten:\n%s", got)
	}
	for _, gone := range []string{"cobra/doc/go.mod", "cobra/doc/d_test.go", "cobra/other", "cobra/empty", "pflag/goflag", "pflag-bridge/goflag", "pflag/golangflag.go"} {
		if _, err := os.Stat(filepath.Join(out, gone)); err == nil {
			t.Errorf("%s must not be written", gone)
		}
	}
	if got := read("pflag-bridge/golangflag.go"); !strings.Contains(got, "func (f *FlagSet) AddGoFlagSet(newSet *flag.FlagSet)") || strings.Contains(got, "go-hamadryad") {
		t.Errorf("the bridge flavor lacks upstream's method:\n%s", got)
	}
	if read("pflag-bridge/internal/goflaghook/h.go") != generatedHeader+"package goflaghook\n" {
		t.Error("the bridge flavor lacks the hook package")
	}
	if read("pflag-bridge/p.go") != read("pflag/p.go") {
		t.Error("the two pflag flavors differ in the shared sources")
	}
	if got := read("cobra/c.go"); !strings.Contains(got, `"github.com/spf13/pflag"`) || strings.Contains(got, "go-hamadryad") {
		t.Errorf("cobra/c.go not rewritten:\n%s", got)
	}
	if got := read("cobra/gen/g.go"); !strings.Contains(got, `"github.com/spf13/cobra"`) || strings.Contains(got, "go-hamadryad") {
		t.Errorf("the gen sub-package is not shimmed at cobra/gen:\n%s", got)
	}
	if got := read("pflag/x.go"); !strings.Contains(got, `"github.com/spf13/pflag/internal/goflaghook"`) || strings.Contains(got, "go-hamadryad") {
		t.Errorf("pflag's internal hook import is not rewritten:\n%s", got)
	}
	if read("pflag/internal/goflaghook/h.go") != generatedHeader+"package goflaghook\n" {
		t.Error("the internal hook package is not copied into the pflag shim")
	}
	if read("pflag/LICENSE") != "lic\n" {
		t.Error("licence not copied")
	}
	for _, gone := range []string{"pflag/p_test.go", "pflag/testdata"} {
		if _, err := os.Stat(filepath.Join(out, gone)); err == nil {
			t.Errorf("%s must not be copied", gone)
		}
	}
}

// A package that a file imports but that is not in the tree must fail the
// generation, naming it: the shim would otherwise fail only at the consumer's
// build.
func TestGenerateFailsOnMissingImportedPackage(t *testing.T) {
	for _, missing := range []string{"pflag/internal/goflaghook", "cobra/gen"} {
		src := fakeTree(t)
		if err := os.RemoveAll(filepath.Join(src, filepath.FromSlash(missing))); err != nil {
			t.Fatal(err)
		}
		if missing == "cobra/gen" {
			// cobra/gen is imported by nobody in the fake tree: restore an importer.
			write(t, filepath.Join(src, "cobra", "c2.go"), "package cobra\n\nimport _ \"github.com/go-hamadryad/hamadryad/cobra/gen\"\n")
		}
		_, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24")
		if err == nil || !strings.Contains(err.Error(), "github.com/go-hamadryad/hamadryad/"+missing) || !strings.Contains(err.Error(), "does not carry") {
			t.Errorf("a tree without %s but importing it: err = %v, want the refusal naming it", missing, err)
		}
	}
}

// An earlier tree has no hook and no bridge, and nothing imports them: it
// generates, with two modules.
func TestGenerateEarlierTreeWithoutHookOrBridge(t *testing.T) {
	src := fakeTree(t)
	for _, gone := range []string{"pflag/internal", "pflag/goflag", "pflag/x.go"} {
		if err := os.RemoveAll(filepath.Join(src, filepath.FromSlash(gone))); err != nil {
			t.Fatal(err)
		}
	}
	wrote, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24")
	if err != nil || len(wrote) != 2 {
		t.Fatalf("wrote %v, err %v: want the two modules cobra and pflag", wrote, err)
	}
}

func TestSubPackages(t *testing.T) {
	src := fakeTree(t)
	got, err := subPackages(src, "cobra")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"cobra/doc", "cobra/gen"}; !reflect.DeepEqual(got, want) {
		t.Errorf("cobra: %v, want %v (not the nested module, not the empty directory)", got, want)
	}
	got, err = subPackages(src, "pflag")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pflag/internal/goflaghook"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pflag: %v, want %v (not testdata, not the folded goflag)", got, want)
	}
	if _, err := subPackages(src, "missing"); err == nil {
		t.Error("a missing package directory must be an error")
	}
}

func TestBridgeSource(t *testing.T) {
	got, err := bridgeSource([]byte(fakeGoflag))
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"package pflag\n",
		"func PFlagFromGoFlag(g *flag.Flag) *Flag { return &Flag{Name: g.Name} }",
		"func (f *FlagSet) AddGoFlag(goflag *flag.Flag) { f.AddFlag(PFlagFromGoFlag(goflag)) }",
		"func (f *FlagSet) AddGoFlagSet(newSet *flag.FlagSet) {",
		"\t\tf.AddGoFlag(goflag)\n",
		"func (f *FlagSet) CopyToGoFlagSet(newSet *flag.FlagSet) {",
		"f.VisitAll(func(fl *Flag) { _ = fl })",
		"// Copyright header.",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	for _, bad := range []string{"pflag.", "Package goflag", "package goflag", `hamadryad/pflag"`} {
		if strings.Contains(s, bad) {
			t.Errorf("%q must be gone from:\n%s", bad, s)
		}
	}
	// It must be valid Go.
	if _, err := parser.ParseFile(token.NewFileSet(), "", got, 0); err != nil {
		t.Errorf("the output does not parse: %v", err)
	}
}

func TestBridgeSourceRefusals(t *testing.T) {
	for name, src := range map[string]string{
		"syntax error late": fakeGoflag + "\n)\n", // a partial tree that would otherwise convert
		"not Go":            "not go",
		"no functions":      "package goflag\n",
		"one function":      "package goflag\n\nfunc AddGoFlag(f *X, g int) {}\n",
		"first param name":  strings.Replace(fakeGoflag, "func AddGoFlag(f ", "func AddGoFlag(set ", 1),
		"one parameter":     strings.Replace(fakeGoflag, "func AddGoFlag(f *pflag.FlagSet, goflag *flag.Flag)", "func AddGoFlag(f *pflag.FlagSet)", 1),
	} {
		if _, err := bridgeSource([]byte(src)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	want := errors.New("boom")
	old := unquote
	unquote = func(string) (string, error) { return "", want }
	defer func() { unquote = old }()
	if _, err := bridgeSource([]byte(fakeGoflag)); !errors.Is(err, want) {
		t.Errorf("unquote error: %v", err)
	}
}

// The parse error is the one reported, not whatever the formatter says later.
func TestBridgeSourceReportsTheParseError(t *testing.T) {
	_, err := bridgeSource([]byte(fakeGoflag + "\n)\n"))
	if err == nil || !strings.Contains(err.Error(), "golangflag.go:") {
		t.Fatalf("err = %v, want the parser's, naming golangflag.go with a position", err)
	}
}

func TestGenerateBridgeSourceErrorNamesTheFile(t *testing.T) {
	src := fakeTree(t)
	write(t, filepath.Join(src, "pflag", "goflag", "golangflag.go"), "package goflag\n")
	_, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24")
	if err == nil || !strings.Contains(err.Error(), "golangflag.go") || !strings.Contains(err.Error(), "functions to turn into methods") {
		t.Fatalf("err = %v, want it to name golangflag.go and the conversion's own refusal", err)
	}
}

func TestGenerateSubPackageWalkErrorIsReturned(t *testing.T) {
	src := fakeTree(t)
	d := filepath.Join(src, "cobra", "gen")
	if err := os.Chmod(d, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(d, 0o755)
	if f, err := os.Open(d); err == nil {
		f.Close()
		t.Skip("running with privileges that ignore directory modes")
	}
	if _, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24"); err == nil {
		t.Fatal("a sub-directory that cannot be walked must be an error")
	}
	// The source search names the directory it could not read.
	if _, err := subPackages(src, "cobra"); err == nil || !strings.Contains(err.Error(), "looking for sources in cobra/gen") {
		t.Fatalf("err = %v, want the source search's own error", err)
	}
}

func TestHasSource(t *testing.T) {
	if _, err := hasSource(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("an unreadable directory must be an error")
	}
	d := t.TempDir()
	write(t, filepath.Join(d, "a_test.go"), "package a\n")
	write(t, filepath.Join(d, "LICENSE"), "x")
	if ok, err := hasSource(d); ok || err != nil {
		t.Errorf("tests and a licence are no source: %v %v", ok, err)
	}
	if err := os.Mkdir(filepath.Join(d, "sub.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if ok, err := hasSource(d); ok || err != nil {
		t.Errorf("a directory named x.go is no source: %v %v", ok, err)
	}
	write(t, filepath.Join(d, "a.go"), "package a\n")
	if ok, err := hasSource(d); !ok || err != nil {
		t.Errorf("a.go is a source: %v %v", ok, err)
	}
}

func TestCopiedGoFilesAreMarkedGenerated(t *testing.T) {
	src, out := fakeTree(t), filepath.Join(t.TempDir(), "o")
	if _, err := generate(src, out, "1.24"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"cobra/c.go", "pflag/p.go", "pflag-bridge/golangflag.go"} {
		b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(f)))
		if err != nil || !strings.HasPrefix(string(b), generatedHeader) {
			t.Errorf("%s: no generated-code header (%v)", f, err)
		}
	}
}

func TestGenerateBridgeThatImportsAnUncarriedPackageIsAnError(t *testing.T) {
	src := fakeTree(t)
	write(t, filepath.Join(src, "pflag", "goflag", "golangflag.go"), strings.Replace(fakeGoflag, "hamadryad/pflag/internal/goflaghook", "hamadryad/elsewhere", 1))
	_, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24")
	if err == nil || !strings.Contains(err.Error(), "elsewhere") {
		t.Fatalf("err = %v, want the refusal naming the package", err)
	}
}

func TestGenerateGoflagUnreadableIsAnError(t *testing.T) {
	src := fakeTree(t)
	g := filepath.Join(src, "pflag", "goflag", "golangflag.go")
	if err := os.Remove(g); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(g, 0o755); err != nil { // a directory: ReadFile fails, but not with "not exist"
		t.Fatal(err)
	}
	_, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24")
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want the read error itself", err)
	}
}

func TestCobraRequiresErrors(t *testing.T) {
	src := fakeTree(t)
	write(t, filepath.Join(src, "cobra", "doc", "go.mod"), "module x\nrequire (\n")
	if _, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24"); err == nil {
		t.Error("a doc go.mod that does not parse must be an error")
	}
	src = fakeTree(t)
	g := filepath.Join(src, "cobra", "doc", "go.mod")
	if err := os.Remove(g); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(g, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := cobraRequires(src); err == nil {
		t.Error("a doc go.mod that cannot be read must be an error")
	}
	// No cobra/doc at all: just pflag.
	reqs, err := cobraRequires(t.TempDir())
	if err != nil || len(reqs) != 1 || reqs[0].Mod.Path != "github.com/spf13/pflag" {
		t.Errorf("reqs = %v, err = %v", reqs, err)
	}
}

func TestGenerateFailsOnMissingSource(t *testing.T) {
	_, err := generate(t.TempDir(), t.TempDir(), "1.24")
	if err == nil || strings.Contains(err.Error(), "go.mod") {
		t.Fatalf("err = %v, want the package read error", err)
	}
}

func TestGenerateGoModNotWritableIsAnError(t *testing.T) {
	for _, dir := range []string{"cobra", "pflag", "pflag-bridge"} {
		src, out := fakeTree(t), t.TempDir()
		if err := os.MkdirAll(filepath.Join(out, dir, "go.mod"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := generate(src, out, "1.24"); err == nil {
			t.Fatalf("%s: a go.mod that cannot be written must be an error", dir)
		}
	}
}

func TestGenerateBridgeFileNotWritableIsAnError(t *testing.T) {
	src, out := fakeTree(t), t.TempDir()
	if err := os.MkdirAll(filepath.Join(out, "pflag-bridge", "golangflag.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(src, out, "1.24"); err == nil {
		t.Fatal("a golangflag.go that cannot be written must be an error")
	}
}

func TestGenerateSubPackageCopyErrorIsReturned(t *testing.T) {
	src := fakeTree(t)
	if err := os.Chmod(filepath.Join(src, "cobra", "gen", "g.go"), 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(filepath.Join(src, "cobra", "gen", "g.go")); err == nil {
		f.Close()
		t.Skip("running with privileges that ignore file modes")
	}
	if _, err := generate(src, filepath.Join(t.TempDir(), "o"), "1.24"); err == nil {
		t.Fatal("an unreadable sub-package file must be an error")
	}
}

func TestSubPackagesWalkError(t *testing.T) {
	src := fakeTree(t)
	d := filepath.Join(src, "cobra", "gen")
	if err := os.Chmod(d, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(d, 0o755)
	if f, err := os.Open(d); err == nil {
		f.Close()
		t.Skip("running with privileges that ignore directory modes")
	}
	if _, err := subPackages(src, "cobra"); err == nil {
		t.Fatal("an unreadable sub-directory must be an error")
	}
}

// The shim of the REAL packages must build as the upstream paths: a consumer
// that imports github.com/spf13/cobra and is pointed at the shims by replace
// compiles. This is the property the whole harness stands on.
func TestRealShimBuildsAsUpstreamPaths(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cobra", "command.go")); err != nil {
		t.Skipf("not inside a hamadryad checkout: %v", err)
	}
	out := t.TempDir()
	if _, err := generate(root, filepath.Join(out, "shim"), "1.24"); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(out, "app")
	write(t, filepath.Join(app, "go.mod"), "module example.com/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgithub.com/spf13/pflag v1.0.9\n)\n\nreplace github.com/spf13/cobra => "+filepath.Join(out, "shim", "cobra")+"\n\nreplace github.com/spf13/pflag => "+filepath.Join(out, "shim", "pflag")+"\n")
	write(t, filepath.Join(app, "main.go"), "package main\n\nimport (\n\t\"github.com/spf13/cobra\"\n\t\"github.com/spf13/pflag\"\n)\n\nfunc main() {\n\tvar fs *pflag.FlagSet\n\t_ = fs\n\t_ = (&cobra.Command{Use: \"x\"}).Execute()\n}\n")
	cmd := exec.Command("go", "build", "-o", filepath.Join(out, "app.bin"), ".")
	cmd.Dir = app
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local")
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	if err := cmd.Run(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, b.String())
	}
}

func TestRootCmd(t *testing.T) {
	src, out := fakeTree(t), filepath.Join(t.TempDir(), "o")
	cmd := RootCmd()
	var so bytes.Buffer
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", src, "--out", out})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(so.String(), "wrote "+out+"/cobra, "+out+"/pflag, "+out+"/pflag-bridge") {
		t.Errorf("output %q", so.String())
	}
	if _, err := os.Stat(filepath.Join(out, "cobra", "go.mod")); err != nil {
		t.Error(err)
	}

	cmd = RootCmd()
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", src})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "--out is required") {
		t.Errorf("err = %v", err)
	}
	cmd = RootCmd()
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", t.TempDir(), "--out", t.TempDir()})
	if err := cmd.Execute(); err == nil {
		t.Error("a bad source must fail")
	}
}

func TestMainExits(t *testing.T) {
	var code int
	old := osExit
	osExit = func(c int) { code = c }
	defer func() { osExit = old }()
	oldArgs := os.Args
	os.Args = []string{"shimgen", "--bogus"}
	defer func() { os.Args = oldArgs }()
	main()
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
}
