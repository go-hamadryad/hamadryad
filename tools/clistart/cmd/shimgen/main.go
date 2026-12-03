// shimgen turns hamadryad's pflag and cobra packages into modules that carry
// the UPSTREAM module paths, so a CLI that imports github.com/spf13/cobra is
// built against hamadryad with nothing but a go.mod replace and its own code
// unchanged:
//
//	shimgen --src . --out out/shim
//	go mod edit -replace github.com/spf13/cobra=$PWD/out/shim/cobra \
//	            -replace github.com/spf13/pflag=$PWD/out/shim/pflag
//
// A replace cannot point a module at a package of another path: the replacement
// go.mod must declare the path it replaces (https://go.dev/ref/mod#go-mod-file-replace),
// and hamadryad's packages live at github.com/go-hamadryad/hamadryad/{cobra,pflag}.
// So each shim is a COPY of the non-test sources with one change: the import
// paths between the packages name the upstream paths. Nothing else in a file is
// touched.
//
// Three modules are written:
//
//	cobra         github.com/spf13/cobra, with cobra/gen and cobra/doc inside it
//	              (upstream's doc is a package of the cobra module)
//	pflag         github.com/spf13/pflag, without the std flag bridge: it never
//	              links std flag, so a program pays nothing for it
//	pflag-bridge  github.com/spf13/pflag again, plus upstream's flag interop as
//	              upstream spells it: (*FlagSet).AddGoFlag, AddGoFlagSet,
//	              CopyToGoFlagSet and pflag.PFlagFromGoFlag, ParseSkippedFlags.
//	              It links std flag (2 allocations and some 53 KB before main).
package main

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

var osExit = os.Exit

// unquote reads an import path literal. The parser has already refused every
// malformed literal, so a test cannot reach its error with source text; it is
// a variable so a test can force the answer.
var unquote = strconv.Unquote

const (
	modPath     = "github.com/go-hamadryad/hamadryad"
	upstreamDir = "github.com/spf13/"
	// pflagRequire is what the cobra shim requires of pflag: exactly what
	// upstream cobra v1.10.2's go.mod requires, so a go.mod tidied against that
	// cobra needs only the two replace lines (a test reads upstream's go.mod
	// and compares).
	pflagRequire = "v1.0.9"
)

// shimModule is one module to write.
type shimModule struct {
	dir      string // directory under --out
	src      string // hamadryad package directory, relative to --src
	upstream string // module path the go.mod declares
	bridge   bool   // add the std flag bridge as upstream's methods
}

var modules = []shimModule{
	{"cobra", "cobra", upstreamDir + "cobra", false},
	{"pflag", "pflag", upstreamDir + "pflag", false},
	{"pflag-bridge", "pflag", upstreamDir + "pflag", true},
}

// carriedNested are directories that are modules of their own in hamadryad but
// packages of the upstream module: they travel inside the shim, at their
// upstream path.
var carriedNested = map[string]bool{"cobra/doc": true}

// folded are packages whose code is merged into another one by the generator,
// so they are not carried as packages.
var folded = map[string]bool{"pflag/goflag": true}

// edit is one replaced byte range.
type edit struct {
	start, end int
	text       string
}

// applyEdits returns src with the edits applied. They must not overlap.
func applyEdits(src []byte, edits []edit) []byte {
	// Apply from the end so earlier offsets stay valid.
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := append([]byte(nil), src...)
	for _, e := range edits {
		tail := append([]byte(e.text), out[e.end:]...)
		out = append(out[:e.start], tail...)
	}
	return out
}

// rewriteImports returns src with every import whose path is a key of m
// replaced by its value. Only the import path literal changes; an alias, a
// comment and the layout stay as they were. An import of hamadryad that m does
// not know is an error: the shim would not build, and the failure would show
// only in the consumer.
func rewriteImports(src []byte, m map[string]string) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var edits []edit
	for _, spec := range f.Imports {
		p, err := unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		to, ok := m[p]
		if !ok {
			if p == modPath || strings.HasPrefix(p, modPath+"/") {
				return nil, fmt.Errorf("imports %s, which the shim does not carry", p)
			}
			continue
		}
		edits = append(edits, edit{
			start: fset.Position(spec.Path.Pos()).Offset,
			end:   fset.Position(spec.Path.End()).Offset,
			text:  strconv.Quote(to),
		})
	}
	return applyEdits(src, edits), nil
}

// wanted reports whether a file of a package directory belongs in the shim:
// the package's own Go sources (not its tests) and its licence.
func wanted(name string) bool {
	if strings.HasSuffix(name, ".go") {
		return !strings.HasSuffix(name, "_test.go")
	}
	return strings.HasPrefix(name, "LICENSE") || name == "NOTICE"
}

// hasSource reports whether dir holds a Go source file the shim would carry.
func hasSource(dir string) (bool, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && wanted(e.Name()) {
			return true, nil
		}
	}
	return false, nil
}

// generatedHeader marks a copied file as generated, so that tools that skip
// generated code (mutsweep, linters) skip the copy: its source is swept where it
// lives, in cobra/ and pflag/.
const generatedHeader = "// Code generated by shimgen from the hamadryad sources; DO NOT EDIT.\n\n"

// subPackages lists, relative to src and with slashes, every sub-directory of
// pkg ("cobra" or "pflag") that holds a package to carry: one with Go sources,
// that is not testdata, not a module of its own (but for carriedNested) and
// not folded. The module root itself is not listed.
func subPackages(src, pkg string) ([]string, error) {
	var subs []string
	root := filepath.Join(src, pkg)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() || p == root {
			return nil
		}
		// p is root joined with a path below it: cut the prefix, no error to take.
		rel := filepath.ToSlash(strings.TrimPrefix(p, filepath.Clean(src)+string(filepath.Separator)))
		if d.Name() == "testdata" || folded[rel] {
			return filepath.SkipDir
		}
		if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil && !carriedNested[rel] {
			return filepath.SkipDir
		}
		has, err := hasSource(p)
		if err != nil {
			return fmt.Errorf("looking for sources in %s: %w", rel, err)
		}
		if has {
			subs = append(subs, rel)
		}
		return nil
	})
	return subs, err
}

// rewrites maps each hamadryad import path to its upstream path: the two
// packages and the sub-packages found.
func rewrites(subs ...string) map[string]string {
	m := map[string]string{}
	for _, pkg := range []string{"cobra", "pflag"} {
		m[modPath+"/"+pkg] = upstreamDir + pkg
	}
	for _, s := range subs {
		m[modPath+"/"+s] = upstreamDir + s
	}
	return m
}

// copyPackage writes the shim of one package directory into dstDir. Its
// sub-directories are not copied: the caller names each package.
func copyPackage(srcDir, dstDir string, m map[string]string) error {
	ents, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	n := 0
	for _, e := range ents {
		if e.IsDir() || !wanted(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(srcDir, e.Name()))
		if err != nil {
			return err
		}
		if strings.HasSuffix(e.Name(), ".go") {
			if b, err = rewriteImports(b, m); err != nil {
				return fmt.Errorf("%s: %w", filepath.Join(srcDir, e.Name()), err)
			}
			b = append([]byte(generatedHeader), b...)
			n++
		}
		if err := os.WriteFile(filepath.Join(dstDir, e.Name()), b, 0o644); err != nil {
			return err
		}
	}
	if n == 0 {
		return fmt.Errorf("%s holds no Go source", srcDir)
	}
	return nil
}

// bridgeMethods are the functions of pflag/goflag that upstream has as methods
// of *FlagSet; the first parameter of each is the set.
var bridgeMethods = map[string]bool{"AddGoFlag": true, "AddGoFlagSet": true, "CopyToGoFlagSet": true}

// bridgeSource turns pflag/goflag's source into a file of package pflag with
// upstream's shapes: the three functions above become methods of *FlagSet, the
// qualifier pflag. goes, the package comment goes and the import of pflag goes.
// The body of each function is otherwise the one the tests of goflag cover.
func bridgeSource(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "golangflag.go", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	off := func(p token.Pos) int { return fset.Position(p).Offset }
	var edits []edit
	if f.Doc != nil {
		edits = append(edits, edit{off(f.Doc.Pos()), off(f.Doc.End()), ""})
	}
	edits = append(edits, edit{off(f.Name.Pos()), off(f.Name.End()), "pflag"})
	for _, spec := range f.Imports {
		if p, err := unquote(spec.Path.Value); err != nil {
			return nil, err
		} else if p == modPath+"/pflag" {
			edits = append(edits, edit{off(spec.Pos()), off(spec.End()), ""})
		}
	}
	// The parameter "f *pflag.FlagSet," of each method becomes its receiver.
	var removed []edit
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || !bridgeMethods[fd.Name.Name] {
			continue
		}
		ps := fd.Type.Params.List
		if len(ps) < 2 || len(ps[0].Names) != 1 || ps[0].Names[0].Name != "f" {
			return nil, fmt.Errorf("%s: first parameter is not the flag set f", fd.Name.Name)
		}
		r := edit{off(ps[0].Pos()), off(ps[1].Pos()), ""}
		removed = append(removed, r)
		edits = append(edits, r, edit{off(fd.Name.Pos()), off(fd.Name.Pos()), "(f *FlagSet) "})
	}
	if len(removed) != len(bridgeMethods) {
		return nil, fmt.Errorf("found %d of the %d functions to turn into methods", len(removed), len(bridgeMethods))
	}
	inRemoved := func(p int) bool {
		for _, r := range removed {
			if p >= r.start && p < r.end {
				return true
			}
		}
		return false
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			// AddGoFlag(f, x) inside AddGoFlagSet becomes f.AddGoFlag(x).
			if id, ok := n.Fun.(*ast.Ident); ok && bridgeMethods[id.Name] && len(n.Args) == 2 {
				edits = append(edits, edit{off(id.Pos()), off(n.Args[1].Pos()), "f." + id.Name + "("})
			}
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && id.Name == "pflag" && !inRemoved(off(id.Pos())) {
				edits = append(edits, edit{off(id.Pos()), off(n.Sel.Pos()), ""})
			}
		}
		return true
	})
	return format.Source(applyEdits(src, edits))
}

// goMod renders a shim's go.mod. reqs are "path version" requirements.
func goMod(upstream, goVersion string, reqs []modfile.Require) []byte {
	f := &modfile.File{Syntax: &modfile.FileSyntax{}}
	_ = f.AddModuleStmt(upstream)
	_ = f.AddGoStmt(goVersion)
	sort.Slice(reqs, func(i, j int) bool { return reqs[i].Mod.Path < reqs[j].Mod.Path })
	ptrs := make([]*modfile.Require, len(reqs))
	for i := range reqs {
		ptrs[i] = &reqs[i]
	}
	// The layout go mod tidy writes: direct requirements, then the indirect block.
	f.SetRequireSeparateIndirect(ptrs)
	f.Cleanup()
	b, _ := f.Format()
	return b
}

// cobraRequires are the requirements of the cobra shim: pflag, and what the
// carried cobra/doc needs (read from its own go.mod, minus hamadryad itself).
func cobraRequires(src string) ([]modfile.Require, error) {
	reqs := []modfile.Require{{Mod: module.Version{Path: upstreamDir + "pflag", Version: pflagRequire}}}
	b, err := os.ReadFile(filepath.Join(src, "cobra", "doc", "go.mod"))
	if errors.Is(err, fs.ErrNotExist) {
		return reqs, nil
	}
	if err != nil {
		return nil, err
	}
	mf, err := modfile.ParseLax("cobra/doc/go.mod", b, nil)
	if err != nil {
		return nil, err
	}
	for _, r := range mf.Require {
		if r.Mod.Path != modPath {
			reqs = append(reqs, *r)
		}
	}
	return reqs, nil
}

// generate writes the shim modules under out and returns the directories it
// wrote. The bridge module is written only when the tree has pflag/goflag.
func generate(src, out, goVersion string) ([]string, error) {
	var wrote []string
	for _, mod := range modules {
		var bridge []byte
		if mod.bridge {
			b, err := os.ReadFile(filepath.Join(src, "pflag", "goflag", "golangflag.go"))
			if errors.Is(err, fs.ErrNotExist) {
				continue // an earlier tree: nothing to bridge
			}
			if err != nil {
				return nil, err
			}
			if bridge, err = bridgeSource(b); err != nil {
				return nil, fmt.Errorf("pflag/goflag/golangflag.go: %w", err)
			}
		}
		subs, err := subPackages(src, mod.src)
		if err != nil {
			return nil, err
		}
		m := rewrites(subs...)
		dst := filepath.Join(out, mod.dir)
		if err := copyPackage(filepath.Join(src, mod.src), dst, m); err != nil {
			return nil, err
		}
		for _, s := range subs {
			if err := copyPackage(filepath.Join(src, filepath.FromSlash(s)), filepath.Join(dst, filepath.FromSlash(strings.TrimPrefix(s, mod.src+"/"))), m); err != nil {
				return nil, err
			}
		}
		if mod.bridge {
			if bridge, err = rewriteImports(bridge, m); err != nil {
				return nil, fmt.Errorf("pflag/goflag/golangflag.go: %w", err)
			}
			if err := os.WriteFile(filepath.Join(dst, "golangflag.go"), append([]byte(generatedHeader), bridge...), 0o644); err != nil {
				return nil, err
			}
		}
		var reqs []modfile.Require
		if mod.src == "cobra" {
			if reqs, err = cobraRequires(src); err != nil {
				return nil, err
			}
		}
		if err := os.WriteFile(filepath.Join(dst, "go.mod"), goMod(mod.upstream, goVersion, reqs), 0o644); err != nil {
			return nil, err
		}
		wrote = append(wrote, dst)
	}
	return wrote, nil
}

// resolve returns p absolute with its symlinks evaluated; the part of p that
// does not exist yet is kept as written, below the longest part that does.
func resolve(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil || filepath.Dir(p) == p {
		return cmp.Or(r, p)
	}
	return filepath.Join(resolve(filepath.Dir(p)), filepath.Base(p))
}

// chain returns the file info of p and of each of its ancestors that exists.
func chain(p string) []os.FileInfo {
	var infos []os.FileInfo
	for {
		if fi, err := os.Stat(p); err == nil {
			infos = append(infos, fi)
		}
		if d := filepath.Dir(p); d != p {
			p = d
			continue
		}
		return infos
	}
}

// same reports whether a and b are the same file. A missing file (nil) is none.
func same(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b)
}

// checkOut refuses an output directory that the run would write over its own
// sources: one that is, or contains, the source tree, or one that is, or lies
// inside, the cobra or pflag tree that is read. A directory elsewhere below src
// (dropin/) is fine. Paths are compared by file identity (os.SameFile), not by
// spelling: on a case-insensitive file system src/COBRA is src/cobra.
func checkOut(src, out string) error {
	s, o := resolve(src), resolve(out)
	outInfo, _ := os.Stat(o)
	read := make([]os.FileInfo, 0, 2)
	for _, tree := range []string{"cobra", "pflag"} {
		fi, _ := os.Stat(filepath.Join(s, tree))
		read = append(read, fi)
	}
	for _, a := range chain(o) {
		for _, r := range read {
			if same(a, r) {
				return fmt.Errorf("--out %s is, or is inside, a tree under --src %s that is read", out, src)
			}
		}
	}
	for _, a := range chain(s) {
		if same(a, outInfo) {
			return fmt.Errorf("--out %s is, or contains, --src %s", out, src)
		}
	}
	return nil
}

// rename is os.Rename, replaceable by a test.
var rename = os.Rename

// generateAtomic writes the shim modules into a temporary directory next to
// out, and moves each into place once all are written: a failed run leaves out
// as it was (a rename that fails partway, which only an operating system error
// can cause, leaves the modules already moved replaced and says so). A go.sum of an existing module (written by go mod tidy, not by us)
// is kept.
func generateAtomic(src, out, goVersion string) ([]string, error) {
	parent := filepath.Dir(filepath.Clean(out))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, fmt.Errorf("making the parent of --out: %w", err)
	}
	tmp, err := os.MkdirTemp(parent, ".shimgen-")
	if err != nil {
		return nil, fmt.Errorf("making a temporary directory: %w", err)
	}
	defer os.RemoveAll(tmp)
	made, err := generate(src, tmp, goVersion)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, fmt.Errorf("making --out: %w", err)
	}
	var wrote []string
	for _, d := range made {
		final := filepath.Join(out, filepath.Base(d))
		_ = os.Rename(filepath.Join(final, "go.sum"), filepath.Join(d, "go.sum"))
		_ = os.RemoveAll(final)
		if err := rename(d, final); err != nil {
			return nil, fmt.Errorf("moving %s into place (the modules before it in %v are already replaced): %w", final, wrote, err)
		}
		wrote = append(wrote, final)
	}
	return wrote, nil
}

// RootCmd is the command line.
func RootCmd() *cobra.Command {
	var src, out, goVersion string
	cmd := &cobra.Command{
		Use:           "shimgen --src DIR --out DIR",
		Short:         "Write hamadryad's pflag and cobra as modules that carry the spf13 paths",
		SilenceUsage:  true,
		SilenceErrors: true, // main prints the error, once
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if out == "" {
				return fmt.Errorf("--out is required")
			}
			if err := checkOut(src, out); err != nil {
				return err
			}
			wrote, err := generateAtomic(src, out, goVersion)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", strings.Join(wrote, ", "))
			return nil
		},
	}
	cmd.Flags().StringVar(&src, "src", ".", "hamadryad checkout (holds cobra/ and pflag/)")
	cmd.Flags().StringVar(&out, "out", "", "directory to write the shim modules into (cobra, pflag, pflag-bridge)")
	cmd.Flags().StringVar(&goVersion, "go", "1.24", "go directive of the shim modules (must not exceed the CLI's own)")
	return cmd
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		osExit(1)
	}
}
