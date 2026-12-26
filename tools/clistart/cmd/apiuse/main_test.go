package main

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

const fakePflag = `package pflag
type FlagSet struct{ SortFlags bool; Count int }
func (f *FlagSet) StringVarP(p *string, name, short, value, usage string) {}
func (f *FlagSet) IPVar(p *string, name string) {}
func NewFlagSet() *FlagSet { return nil }
func Parse() {}
var CommandLine *FlagSet
const Max = 3
type Value interface{ Set(string) error }
type Holder struct{ Opt interface{ Opaque() } }
`

const user = `package main
import "github.com/spf13/pflag"
func main() {
	var s string
	var h pflag.Holder
	fs := pflag.NewFlagSet()
	fs.StringVarP(&s, "a", "b", "", "")
	fs.IPVar(&s, "ip")
	fs.SortFlags = false
	_ = pflag.FlagSet{SortFlags: true}
	_ = fs.SortFlags
	pflag.Parse()
	_ = pflag.CommandLine
	_ = pflag.Max
	var v pflag.Value
	_ = v.Set
	h.Opt.Opaque()
	(fs.Count)++
}
`

type fakeImporter map[string]*types.Package

func (m fakeImporter) Import(path string) (*types.Package, error) { return m[path], nil }

// safely runs f; a panic is reported as a failed assertion, so a removed
// guard shows as a wrong answer and never as a crash of the whole run.
func safely(t *testing.T, what string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked: %v", what, r)
		}
	}()
	f()
}

func check(t *testing.T) []use {
	t.Helper()
	fset := token.NewFileSet()
	pf, err := parser.ParseFile(fset, "pflag.go", fakePflag, 0)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := (&types.Config{}).Check(pflagPath, fset, []*ast.File{pf}, nil)
	if err != nil {
		t.Fatal(err)
	}
	uf, err := parser.ParseFile(fset, "main.go", user, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{Importer: fakeImporter{pflagPath: lib}}).Check("main", fset, []*ast.File{uf}, info); err != nil {
		t.Fatal(err)
	}
	var got []use
	safely(t, "collect", func() {
		collect(fset, []*ast.File{uf}, info, func(u use, pos token.Position) {
			u.Line = pos.Line
			got = append(got, u)
		})
	})
	return got
}

func TestCollectNamesKindsAndAccess(t *testing.T) {
	got := check(t)
	want := []struct {
		sym, kind, access, reason string
		line                      int
	}{
		{"pflag.Holder", "type", "use", "", 5},
		{"pflag.NewFlagSet", "func", "use", "", 6},
		{"pflag.FlagSet.StringVarP", "method", "use", "", 7},
		{"pflag.FlagSet.IPVar", "method", "use", "net", 8},
		{"pflag.FlagSet.SortFlags", "field", "write", "exported write", 9},
		{"pflag.FlagSet", "type", "use", "", 10},
		{"pflag.FlagSet.SortFlags", "field", "lit", "", 10},
		{"pflag.FlagSet.SortFlags", "field", "use", "", 11},
		{"pflag.Parse", "func", "use", "global CommandLine", 12},
		{"pflag.CommandLine", "var", "use", "global CommandLine", 13},
		{"pflag.Max", "const", "use", "", 14},
		{"pflag.Value", "type", "use", "", 15},
		{"pflag.Value.Set", "method", "use", "", 16},
		{"pflag.Holder.Opt", "field", "use", "", 17},
		{"pflag.(interface).Opaque", "method", "use", "", 17},
		{"pflag.FlagSet.Count", "field", "write", "exported write", 18},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d uses, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Symbol != w.sym || g.Kind != w.kind || g.Access != w.access || g.Line != w.line || costly(g) != w.reason {
			t.Errorf("use %d = %s %s %s line %d reason %q, want %+v", i, g.Symbol, g.Kind, g.Access, g.Line, costly(g), w)
		}
	}
}

func TestSymbolOfOtherObject(t *testing.T) {
	pkg := types.NewPackage(pflagPath, "pflag")
	obj := types.NewPkgName(token.NoPos, pkg, "Alias", pkg)
	if sym, kind := symbolOf(obj, nil); sym != "pflag.Alias" || kind != "other" {
		t.Fatalf("got %q %q", sym, kind)
	}
	// A field the table of owners does not know belongs to an anonymous struct.
	f := types.NewField(token.NoPos, pkg, "Anon", types.Typ[types.Int], false)
	if sym, kind := symbolOf(f, map[*types.Var]string{}); sym != "pflag.(struct).Anon" || kind != "field" {
		t.Fatalf("got %q %q", sym, kind)
	}
}

func TestCostlyClasses(t *testing.T) {
	for sym, want := range map[string]string{
		"cobra.Command.SetUsageTemplate":           "text/template",
		"cobra.AddTemplateFunc":                    "text/template",
		"cobra.OnInitialize":                       "global initializers",
		"cobra.Command.SetHelpFunc":                "render override",
		"cobra.Command.RegisterFlagCompletionFunc": "completion",
		"cobra.Command.RemoveCommand":              "tree mutation",
		"cobra/doc.GenMarkdownTree":                "doc generation",
		"pflag.FlagSet.AddGoFlagSet":               "stdlib flag bridge",
		"pflag.FlagSet.StringToStringVar":          "encoding values",
		"cobra.Command.AddCommand":                 "",
		"cobra.Command.SetArgs":                    "",
		"pflag.FlagSet.StringSliceVar":             "",
	} {
		if got := costly(use{Symbol: sym, Kind: "method", Access: "use"}); got != want {
			t.Errorf("costly(%s) = %q, want %q", sym, got, want)
		}
	}
}

func TestHamadryadPathsAreTrackedApart(t *testing.T) {
	for path, want := range map[string]string{
		hamadryadPath + "/cobra":        "hamadryad/cobra",
		hamadryadPath + "/cobra/doc":    "hamadryad/cobra/doc",
		hamadryadPath + "/pflag":        "hamadryad/pflag",
		hamadryadPath + "/pflag/goflag": "hamadryad/pflag/goflag",
		cobraPath:                       "cobra",
	} {
		if !tracked(path) || short(path) != want {
			t.Errorf("%s: tracked %v, short %q, want %q", path, tracked(path), short(path), want)
		}
	}
	for _, path := range []string{hamadryadPath, hamadryadPath + "/dropin", "example.com/cobra"} {
		if tracked(path) {
			t.Errorf("%s is tracked", path)
		}
	}
	u := use{Symbol: "hamadryad/pflag.FlagSet.IPVar", Kind: "method", Access: "use"}
	if got := costly(u); got != "net" {
		t.Errorf("costly(%s) = %q, want net", u.Symbol, got)
	}
}

func TestParseListKeepsOnlyRepositoryLines(t *testing.T) {
	set := map[repoRef]bool{}
	in := "go-binfmt/fwimg   v1.10.2  direct github.com/go-binfmt/fwimg\n\n" +
		"2320 repositories (inventory of 2026-11-28 20:11), 1185 root go.mod read\n" +
		"not seen: private repositories\n" +
		"a/b/c v1.0.0 direct x\n" +
		"/name v1.0.0 direct x\n" +
		"org/ v1.0.0 direct x\n" +
		"noslash v1.0.0 direct x\n" +
		"org/short v1.0.0\n" +
		"org/nov 1.0.0 direct x\n"
	if err := parseList(strings.NewReader(in), set); err != nil {
		t.Fatal(err)
	}
	if len(set) != 1 || !set[repoRef{"go-binfmt", "fwimg"}] {
		t.Fatalf("got %v", set)
	}
}

func TestParseListReportsAReadError(t *testing.T) {
	long := strings.Repeat("x", 1<<20)
	if err := parseList(strings.NewReader(long), map[repoRef]bool{}); err == nil {
		t.Fatal("a line beyond the scanner's buffer was accepted")
	}
}

func TestRunRefusesAnEmptyPopulation(t *testing.T) {
	cmd := RootCmd()
	cmd.SetArgs([]string{"--list", "/dev/null", "--corpus", t.TempDir()})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "nothing was measured") {
		t.Fatalf("err = %v", err)
	}
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// symlink makes a link whose target does not exist, or skips the test where
// links cannot be made.
func danglingLink(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(filepath.Dir(path), "no-such-target"), path); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

func TestModulesFindsTheModulesRequiringTheLibraries(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".root")
	req := func(path string) string {
		return "module m\n\ngo 1.21\n\nrequire " + path + " v1.0.0\n"
	}
	writeTree(t, root, map[string]string{
		"go.mod":              req(cobraPath),
		"sub/go.mod":          req(pflagPath),
		"doc/go.mod":          req(cobraPath + "/doc"),
		"ham/go.mod":          req(hamadryadPath),
		"other/go.mod":        req("example.com/other"),
		"bad/go.mod":          "this is not a go.mod \x00 {{{\n",
		"vendor/go.mod":       req(cobraPath),
		"testdata/go.mod":     req(cobraPath),
		".hidden/go.mod":      req(cobraPath),
		"_under/go.mod":       req(cobraPath),
		"deep/vendor/go.mod":  req(cobraPath),
		"notgomod/other.mod":  req(cobraPath),
		"notgomod/go.mod.txt": req(cobraPath),
	})
	// A link that cannot be read, which is not a go.mod, is not read.
	danglingLink(t, filepath.Join(root, "linked", "README"))
	var got []string
	safely(t, "modules", func() {
		mods, err := modules(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range mods {
			rel, _ := filepath.Rel(root, m)
			got = append(got, filepath.ToSlash(rel))
		}
	})
	slices.Sort(got)
	if want := []string{".", "doc", "ham", "sub"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestModulesRefusesWhatItCannotRead(t *testing.T) {
	safely(t, "modules of a missing root", func() {
		if _, err := modules(filepath.Join(t.TempDir(), "missing")); err == nil {
			t.Error("a missing root was accepted")
		}
	})
	root := t.TempDir()
	danglingLink(t, filepath.Join(root, "go.mod"))
	safely(t, "modules with an unreadable go.mod", func() {
		if _, err := modules(root); err == nil {
			t.Error("an unreadable go.mod was accepted")
		}
	})
}

// libs writes fake cobra and pflag modules, and returns their directory.
func libs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"pflag/go.mod":   "module github.com/spf13/pflag\n\ngo 1.21\n",
		"pflag/pflag.go": fakePflag,
		"cobra/go.mod":   "module github.com/spf13/cobra\n\ngo 1.21\n",
		"cobra/cobra.go": `package cobra
type Command struct{ Use string }
func (c *Command) SetArgs(a []string) {}
func (c *Command) AddCommand(cs ...*Command) {}
func OnInitialize(f ...func()) {}
`,
		"cobra/doc/doc.go": `package doc
import "github.com/spf13/cobra"
func GenMarkdownTree(c *cobra.Command) error { return nil }
`,
	})
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOWORK", "off")
	return dir
}

// goMod is a go.mod requiring both fake libraries from dir.
func goMod(module, lib string) string {
	l := filepath.ToSlash(lib)
	return "module " + module + "\n\ngo 1.21\n\n" +
		"require github.com/spf13/cobra v1.0.0\nrequire github.com/spf13/pflag v1.0.0\n" +
		"replace github.com/spf13/cobra => " + l + "/cobra\nreplace github.com/spf13/pflag => " + l + "/pflag\n"
}

// apiModule is a module from which the fake libraries' surface is read.
func apiModule(t *testing.T, lib string) string {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": goMod("apimod", lib),
		"a.go": `package apimod
import (
	_ "github.com/spf13/cobra"
	_ "github.com/spf13/cobra/doc"
	_ "github.com/spf13/pflag"
)
`,
	})
	return dir
}

func TestApiListsTheSurface(t *testing.T) {
	lib := libs(t)
	var got map[string]string
	var err error
	safely(t, "api", func() { got, err = api(apiModule(t, lib)) })
	if err != nil {
		t.Fatal(err)
	}
	for sym, kind := range map[string]string{
		"cobra.Command":                     "type",
		"cobra.Command.Use":                 "field",
		"cobra.Command.SetArgs":             "method",
		"cobra.OnInitialize":                "func",
		"cobra/doc.GenMarkdownTree":         "func",
		"pflag.FlagSet.StringVarP":          "method",
		"pflag.FlagSet.SortFlags":           "field",
		"pflag.CommandLine":                 "var",
		"pflag.Max":                         "const",
		"pflag.Value.Set":                   "method",
		"pflag.NewFlagSet":                  "func",
		"pflag.Holder.Opt":                  "field",
		"cobra.Command.AddCommand":          "method",
		"pflag.FlagSet.Count":               "field",
		"pflag.FlagSet.IPVar":               "method",
		"pflag.Parse":                       "func",
		"pflag.Value":                       "type",
		"pflag.Holder":                      "type",
		"pflag.FlagSet":                     "type",
		"cobra/doc.GenMarkdownTree.missing": "",
	} {
		if got[sym] != kind {
			t.Errorf("api[%s] = %q, want %q", sym, got[sym], kind)
		}
	}
}

func TestApiRefusesWhatItCannotLoad(t *testing.T) {
	defer func(f func(*packages.Config, ...string) ([]*packages.Package, error)) { load = f }(load)
	load = func(*packages.Config, ...string) ([]*packages.Package, error) {
		return nil, errors.New("no go command")
	}
	if _, err := api("."); err == nil || !strings.Contains(err.Error(), "no go command") {
		t.Errorf("a failed load was accepted: %v", err)
	}
	load = func(*packages.Config, ...string) ([]*packages.Package, error) {
		return []*packages.Package{{PkgPath: pflagPath}}, nil
	}
	if _, err := api("."); err == nil || !strings.Contains(err.Error(), "not loaded") {
		t.Errorf("a package without types was accepted: %v", err)
	}
}

// repoFiles are the sources of the fixture repositories, by org/name.
func repoFiles(lib string) map[string]map[string]string {
	return map[string]map[string]string{
		"org/a": {
			"go.mod": goMod("zmod", lib),
			"main.go": `package main
import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)
func main() {
	c := &cobra.Command{Use: "x"}
	c.SetArgs(nil)
	c.Use = "y"
	cobra.OnInitialize()
	_ = pflag.NewFlagSet()
}
`,
			"main_test.go": `package main
import (
	"testing"
	"github.com/spf13/cobra"
)
func TestX(t *testing.T) { c := &cobra.Command{}; c.AddCommand() }
`,
			"zroot.go": `package main
import "github.com/spf13/pflag"
func z() { pflag.Parse() }
`,
			"sub/x.go": `package sub
import (
	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)
func F() { _ = doc.GenMarkdownTree(&cobra.Command{}) }
`,
		},
		"org/b": {
			"go.mod": goMod("amod", lib),
			"b.go": `package b
import "github.com/spf13/cobra"
var C cobra.Command
`,
			"broken/b.go": "package broken\nvar x = nope\n",
		},
		"org/c": {
			"go.mod": goMod("cmod", lib),
			"c.go":   "package c\n",
		},
	}
}

func fakeClone(files map[string]map[string]string) func(repoRef, string) (string, error) {
	return func(r repoRef, dest string) (string, error) {
		f, ok := files[r.String()]
		if !ok {
			return "", errors.New("repository not found\nsecond line")
		}
		for name, body := range f {
			p := filepath.Join(dest, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				return "", err
			}
		}
		return "deadbeef", nil
	}
}

func listFile(t *testing.T, repos ...string) string {
	t.Helper()
	var b strings.Builder
	for _, r := range repos {
		b.WriteString(r + " v1.10.2 direct github.com/" + r + "\n")
	}
	p := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func inOrder(t *testing.T, out string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(out[at:], p)
		if i < 0 {
			t.Errorf("%q not found, in this order, in:\n%s", p, out)
			return
		}
		at += i + len(p)
	}
}

func TestRunCensus(t *testing.T) {
	lib := libs(t)
	api := apiModule(t, lib)
	files := repoFiles(lib)
	var out bytes.Buffer
	var err error
	safely(t, "run", func() {
		err = run(&out, options{
			lists:  []string{listFile(t, "org/a", "org/b", "org/c", "org/d")},
			corpus: t.TempDir(), apiDir: api, jobs: 2, clone: fakeClone(files),
		})
	})
	if err != errUnread {
		t.Fatalf("err = %v, want errUnread (org/d is not cloned)", err)
	}
	s := out.String()
	for _, want := range []string{
		"4 repositories listed, 3 read, 1 UNREAD; 3 modules read, 0 UNREAD, 1 read with package errors",
		"1 read repositories use neither library in source",
		"UNREAD REPOSITORIES (1)\n    org/d: repository not found\n",
		"MODULES WITH PACKAGE ERRORS (1)\n    org/b .: 1 of 2 packages with errors\n",
		"NO USE IN SOURCE (1)\n    org/c\n",
		"core     1      1      1      0     0  method cobra.Command.AddCommand",
		"UNUSED (",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Symbols: most repositories, then most sites, then name.
	inOrder(t, s, "cobra.Command  ", "cobra.OnInitialize", "pflag.FlagSet.StringVarP")
	// Costly uses are grouped by repository, package then file.
	inOrder(t, s, "org/a zmod [main]\n", "global initializers", "global CommandLine", "org/a zmod/sub\n", "doc generation")
	if n := strings.Count(s, "org/a zmod [main]\n"); n != 1 {
		t.Errorf("the group of org/a zmod printed %d times", n)
	}
}

func TestRunDeduplicatesASourcePosition(t *testing.T) {
	lib := libs(t)
	repo := t.TempDir()
	writeTree(t, repo, repoFiles(lib)["org/a"])
	var res modResult
	safely(t, "loadModule", func() { res = loadModule(repoRef{"org", "a"}, repo, repo) })
	if res.Err != "" {
		t.Fatal(res.Err)
	}
	// main.go is compiled twice (alone, and with its test); each position counts once.
	seen := map[string]int{}
	for _, u := range res.Uses {
		seen[u.File+":"+string(rune('0'+u.Line))+":"+u.Symbol]++
	}
	for k, n := range seen {
		if n != 1 {
			t.Errorf("%s counted %d times", k, n)
		}
	}
	if len(res.Uses) == 0 || res.Packages < 3 {
		t.Fatalf("got %d uses in %d packages", len(res.Uses), res.Packages)
	}
	for _, u := range res.Uses {
		if u.File == "main_test.go" && !u.Test {
			t.Errorf("a use in a test file is not marked as such: %+v", u)
		}
		if u.File == "main.go" && u.Test {
			t.Errorf("a use in a source file is marked as a test: %+v", u)
		}
		if u.File == "main.go" && (!u.Main || u.Pkg != "zmod" || u.Repo != "org/a" || u.Module != ".") {
			t.Errorf("wrong provenance: %+v", u)
		}
	}
}

func TestLoadModuleRefusesAFailedLoad(t *testing.T) {
	defer func(f func(*packages.Config, ...string) ([]*packages.Package, error)) { load = f }(load)
	load = func(*packages.Config, ...string) ([]*packages.Package, error) {
		return nil, errors.New("go list failed")
	}
	var res modResult
	safely(t, "loadModule", func() { res = loadModule(repoRef{"o", "r"}, "/r", "/r/m") })
	if res.Err != "go list failed" || res.Module != "m" || res.Repo != "o/r" || len(res.Uses) != 0 {
		t.Fatalf("got %+v", res)
	}
}

func TestRunReportsAnUnreadModule(t *testing.T) {
	defer func(f func(*packages.Config, ...string) ([]*packages.Package, error)) { load = f }(load)
	lib := libs(t)
	api := apiModule(t, lib)
	real := load
	load = func(cfg *packages.Config, p ...string) ([]*packages.Package, error) {
		if cfg.Tests {
			return nil, errors.New("go list failed\nmore")
		}
		return real(cfg, p...)
	}
	var out bytes.Buffer
	var err error
	safely(t, "run", func() {
		err = run(&out, options{
			lists:  []string{listFile(t, "org/a")},
			corpus: t.TempDir(), apiDir: api, jobs: 1, clone: fakeClone(repoFiles(lib)),
		})
	})
	if err != errUnread {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "UNREAD MODULES (1)\n    org/a .: go list failed\n") {
		t.Fatalf("output:\n%s", out.String())
	}
}

func TestRunReportsACrashedAnalysisAsUnread(t *testing.T) {
	defer func(f func(*packages.Config, ...string) ([]*packages.Package, error)) { load = f }(load)
	lib := libs(t)
	api := apiModule(t, lib)
	real := load
	load = func(cfg *packages.Config, p ...string) ([]*packages.Package, error) {
		if cfg.Tests {
			panic("boom")
		}
		return real(cfg, p...)
	}
	var out bytes.Buffer
	var err error
	safely(t, "run", func() {
		err = run(&out, options{
			lists:  []string{listFile(t, "org/a")},
			corpus: t.TempDir(), apiDir: api, jobs: 1, clone: fakeClone(repoFiles(lib)),
		})
	})
	if err != errUnread || !strings.Contains(out.String(), "org/a: analysis panicked: boom") {
		t.Fatalf("err = %v, output:\n%s", err, out.String())
	}
}

func TestRunReportsATreeItCannotWalk(t *testing.T) {
	lib := libs(t)
	clone := func(r repoRef, dest string) (string, error) {
		danglingLink(t, filepath.Join(dest, "go.mod"))
		return "deadbeef", nil
	}
	var out bytes.Buffer
	var err error
	safely(t, "run", func() {
		err = run(&out, options{
			lists:  []string{listFile(t, "org/a")},
			corpus: t.TempDir(), apiDir: apiModule(t, lib), jobs: 1, clone: clone,
		})
	})
	if err != errUnread || !strings.Contains(out.String(), "UNREAD REPOSITORIES (1)") {
		t.Fatalf("err = %v, output:\n%s", err, out.String())
	}
}

func TestRunRefusals(t *testing.T) {
	lib := libs(t)
	api := apiModule(t, lib)
	good := listFile(t, "org/c")
	clone := fakeClone(repoFiles(lib))
	dir := t.TempDir() // a directory is not a list: opening works, reading fails
	badInv := filepath.Join(t.TempDir(), "inv.json")
	writeTree(t, filepath.Dir(badInv), map[string]string{"inv.json": "{not json", "empty.json": `{"repos":[]}`})
	for name, tc := range map[string]struct {
		o    options
		want string // a message of our own; "" when the OS words the error
		is   error  // the OS error to match with errors.Is, not by its text
	}{
		"missing list":    {options{lists: []string{filepath.Join(dir, "none")}, apiDir: api, jobs: 1, clone: clone}, "", fs.ErrNotExist},
		"list unreadable": {options{lists: []string{dir}, apiDir: api, jobs: 1, clone: clone}, "", nil}, // EISDIR on Unix, another error on Windows
		"api unreadable":  {options{lists: []string{good}, apiDir: filepath.Join(dir, "none"), jobs: 1, clone: clone}, "reading the libraries' own surface", nil},
		"inventory gone":  {options{lists: []string{good}, apiDir: api, jobs: 1, clone: clone, inventory: filepath.Join(dir, "none")}, "", fs.ErrNotExist},
		"inventory bad":   {options{lists: []string{good}, apiDir: api, jobs: 1, clone: clone, inventory: badInv}, "invalid character", nil},
		"inventory empty": {options{lists: []string{good}, apiDir: api, jobs: 1, clone: clone, inventory: filepath.Join(filepath.Dir(badInv), "empty.json")}, "no repository in the inventory", nil},
	} {
		t.Run(name, func(t *testing.T) {
			tc.o.corpus = t.TempDir()
			var err error
			safely(t, name, func() { err = run(&bytes.Buffer{}, tc.o) })
			if err == nil || !strings.Contains(err.Error(), tc.want) || (tc.is != nil && !errors.Is(err, tc.is)) {
				t.Fatalf("err = %v, want %q / %v", err, tc.want, tc.is)
			}
			if name == "list unreadable" {
				// Reading a directory fails with a *fs.PathError on every OS (the
				// OS words the cause); an error dropped by the scanner would read
				// as an empty list instead.
				var pe *fs.PathError
				if !errors.As(err, &pe) || pe.Path != dir {
					t.Fatalf("err = %v, want a *fs.PathError naming %s", err, dir)
				}
			}
		})
	}
}

func TestOrgCoverage(t *testing.T) {
	inv := filepath.Join(t.TempDir(), "inv.json")
	writeTree(t, filepath.Dir(inv), map[string]string{"inv.json": `{"repos":[
		{"org":"o1"},{"org":"o1"},{"org":"o1","archived":true},{"org":"o2"},{"org":"o3"}]}`})
	repos := []repoRef{{"o1", "a"}, {"o1", "b"}, {"o2", "c"}}
	read := func(i int) bool { return i != 1 }
	var out bytes.Buffer
	safely(t, "orgCoverage", func() {
		if err := orgCoverage(&out, inv, repos, read); err != nil {
			t.Error(err)
		}
	})
	for _, want := range []string{"    2    2    1  o1\n", "    1    1    1  o2\n", "3 organisations in the inventory (4 unarchived repositories); 2 of them hold a listed repository\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	out.Reset()
	if err := orgCoverage(&out, "", repos, read); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "    ?    2    1  o1\n") || strings.Contains(out.String(), "organisations in the inventory") {
		t.Errorf("without an inventory:\n%s", out.String())
	}
}

func TestSectionAndFirstLine(t *testing.T) {
	var b bytes.Buffer
	section(&b, "T", nil)
	if b.Len() != 0 {
		t.Errorf("an empty section printed %q", b.String())
	}
	section(&b, "T", []string{"x", "y"})
	if b.String() != "\nT (2)\n    x\n    y\n" {
		t.Errorf("got %q", b.String())
	}
	if got := firstLine("  one\ntwo\n"); got != "one" {
		t.Errorf("firstLine = %q", got)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGitClone(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	defer func(f func(repoRef) string) { cloneURL = f }(cloneURL)
	src := t.TempDir()
	git(t, src, "init", "--quiet")
	writeTree(t, src, map[string]string{"f.txt": "x"})
	git(t, src, "add", ".")
	git(t, src, "commit", "--quiet", "-m", "m")
	cloneURL = func(repoRef) string { return "file://" + filepath.ToSlash(src) }

	base := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", base)
	dest := filepath.Join(base, "org", "name")
	var head, again string
	var err error
	safely(t, "gitClone", func() {
		head, err = gitClone(repoRef{"org", "name"}, dest)
		if err == nil {
			again, err = gitClone(repoRef{"org", "name"}, dest) // an existing clone is read as it is
		}
	})
	if err != nil || len(head) != 40 || head != again {
		t.Fatalf("head %q again %q err %v", head, again, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "f.txt")); err != nil {
		t.Error(err)
	}

	// The clone fails.
	cloneURL = func(repoRef) string { return "file://" + filepath.ToSlash(filepath.Join(base, "nowhere")) }
	if _, err := gitClone(repoRef{"org", "other"}, filepath.Join(base, "org", "other")); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("a failed clone was reported as %v, want git's own message", err)
	}
	// The directory above the clone cannot be made.
	blocker := filepath.Join(base, "file")
	writeTree(t, base, map[string]string{"file": "x"})
	if _, err := gitClone(repoRef{"org", "x"}, filepath.Join(blocker, "x")); err == nil {
		t.Error("an impossible destination was accepted")
	}
	// A directory that holds a .git which is no repository has no HEAD.
	bad := filepath.Join(base, "org", "bad")
	if err := os.MkdirAll(filepath.Join(bad, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if h, err := gitClone(repoRef{"org", "bad"}, bad); err == nil {
		t.Errorf("a .git without a repository gave HEAD %q", h)
	}
}

func TestMainExitStatus(t *testing.T) {
	lib := libs(t)
	api := apiModule(t, lib)
	defer func(f func(int), a []string, c func(repoRef) string) { osExit, os.Args, cloneURL = f, a, c }(osExit, os.Args, cloneURL)
	var code = -1
	osExit = func(c int) { code = c }
	cloneURL = func(repoRef) string { return "file://" + filepath.ToSlash(filepath.Join(t.TempDir(), "nowhere")) }
	t.Setenv("GIT_CEILING_DIRECTORIES", t.TempDir())
	run := func(args ...string) int {
		code = -1
		os.Args = append([]string{"apiuse"}, args...)
		safely(t, "main", main)
		return code
	}
	if got := run("--list", listFile(t, "org/a"), "--corpus", t.TempDir(), "--api-dir", api); got != 1 {
		t.Errorf("an unread repository exits %d, want 1", got)
	}
	if got := run("--list", "/dev/null", "--corpus", t.TempDir(), "--api-dir", api); got != 2 {
		t.Errorf("an empty population exits %d, want 2", got)
	}
}
