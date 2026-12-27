// Package gen is the generation and verification side of the pre-built tables
// of package cobra (see cobra.Prebuilt). It is imported by the generated test
// of a CLI and by the hamadryad gen command, never by the CLI itself, so none of
// it reaches the binary.
package gen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/go-hamadryad/hamadryad/cobra"
)

// TablesFile is the name of the generated tables file.
const TablesFile = "zz_hamadryad_prebuilt.go"

// CobraPath is the upstream import path of cobra, which hamadryad's drop-in
// module carries (the drop-in route).
const CobraPath = "github.com/spf13/cobra"

// HamadryadPath is hamadryad's own cobra import path (the default route).
const HamadryadPath = "github.com/go-hamadryad/hamadryad/cobra"

// CobraPathOf returns the cobra import path the package in dir builds
// against: HamadryadPath or CobraPath, read from the non-test files the
// package builds (go/build's view of dir). A package importing both, or
// neither, is refused: generating for the wrong one would compile and register
// the tables into a cobra the CLI does not use, where they are silently never
// consulted.
//
// A package that imports neither directly (its RootCmd may come from a
// subpackage) is judged by its transitive dependencies, as `go list -deps`
// resolves them under the tag the generated test is built with.
func CobraPathOf(dir string) (string, error) { return cobraPathTags(dir, "hamadryad") }

// cobraPathTags is CobraPathOf with the dependencies listed under tags.
func cobraPathTags(dir, tags string) (string, error) {
	p, err := build.ImportDir(dir, 0)
	if err != nil {
		return "", fmt.Errorf("gen: reading the imports of %s: %w", dir, err)
	}
	ham, up := cobraIn(p.Imports)
	if !ham && !up {
		deps, err := listDeps(dir, tags)
		if err != nil {
			return "", fmt.Errorf("gen: listing the dependencies of %s: %w", dir, err)
		}
		ham, up = cobraIn(deps)
	}
	switch {
	case ham && up:
		return "", fmt.Errorf("gen: %s imports both %s and %s: tables can be generated for one cobra only", dir, HamadryadPath, CobraPath)
	case ham:
		return HamadryadPath, nil
	case up:
		return CobraPath, nil
	}
	return "", fmt.Errorf("gen: %s imports neither %s nor %s: it is not a CLI built on a hamadryad-supported cobra", dir, HamadryadPath, CobraPath)
}

// TestFile is the name of the generated test file.
const TestFile = "zz_hamadryad_prebuilt_test.go"

// absPath is filepath.Abs; a test replaces it to force the failure Abs reports
// when the working directory is gone, which not every system lets one provoke.
var absPath = filepath.Abs

var update = flag.Bool("hamadryad.update", false, "regenerate "+TablesFile)

// InputHash digests the inputs the tables are generated from: the Go sources
// of the package directory dir (tests and generated files excluded), the
// go.mod and go.sum of its module, and the table format. It is the cheap,
// early staleness signal; VerifyPrebuilt is the authority.
func InputHash(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var names []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || strings.HasPrefix(n, "zz_hamadryad_") {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	fmt.Fprintf(h, "format %d\n", cobra.PrebuiltFormat)
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "file %s %d\n", n, len(b))
		h.Write(b)
	}
	mod, err := moduleRoot(dir)
	if err != nil {
		return "", err
	}
	for _, n := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(mod, n))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		fmt.Fprintf(h, "mod %s %d\n", n, len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ModuleRoot returns the nearest directory at or above dir that holds go.mod.
func ModuleRoot(dir string) (string, error) { return moduleRoot(dir) }

// moduleRoot returns the nearest directory at or above dir that holds go.mod.
func moduleRoot(dir string) (string, error) {
	d, err := absPath(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return "", fmt.Errorf("gen: no go.mod at or above %s", dir)
		}
		d = up
	}
}

// cobraIn reports which of the two cobra paths appear in imports.
func cobraIn(imports []string) (ham, up bool) {
	for _, imp := range imports {
		switch imp {
		case HamadryadPath:
			ham = true
		case CobraPath:
			up = true
		}
	}
	return ham, up
}

// listDeps returns the import paths of the transitive dependencies of the
// package in dir, built with the build tags tags (none when empty). A
// replaceable seam: tests stub it.
var listDeps = func(dir, tags string) ([]string, error) {
	args := []string{"list", "-deps"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	c := exec.Command("go", append(args, "-f", "{{.ImportPath}}", ".")...)
	c.Dir = dir
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(errb.String()))
	}
	return strings.Fields(out.String()), nil
}

// optIn is the build constraint of an opt-in file: built under -tags hamadryad.
const optIn = "hamadryad"

// optOut is the build constraint of an on-by-default tables file.
const optOut = "!hamadryad_notables"

// reasonPrefix starts the header comment line of a tables file that records why
// the file of a default-route CLI is opt-in; OptInNotice reads it back.
const reasonPrefix = "// Opt-in (-tags hamadryad) because "

// recordReason adds why, as one comment line, to the header of the tables file
// src. The header is how the reason reaches the hamadryad gen command: it runs
// Check inside go test, which shows nothing a passing test printed. why may
// quote the go command, so it is flattened to one line, and root (the module's
// directory) is written "." to keep the machine's paths out of a committed file.
func recordReason(src []byte, why, root string) []byte {
	if why == "" {
		return src
	}
	if root != "" {
		why = strings.ReplaceAll(why, root, ".")
	}
	line := reasonPrefix + strings.Join(strings.Fields(strings.ToValidUTF8(why, "?")), " ")
	return bytes.Replace(src, []byte("\n\n"), []byte("\n//\n"+line+"\n\n"), 1)
}

// OptInNotice reads the header of the tables file src: whether the file is built
// only under -tags hamadryad, and the reason it records for that ("" when it
// records none).
func OptInNotice(src []byte) (opted bool, why string) {
	header, _, _ := strings.Cut(string(src), "\npackage ")
	for _, line := range strings.Split(header, "\n") {
		if line == "//go:build "+optIn {
			opted = true
		}
		if r, ok := strings.CutPrefix(line, reasonPrefix); ok {
			why = r
		}
	}
	return opted, why
}

// TablesConstraint is the //go:build expression of the tables file of the CLI
// in dir, whose cobra comes from cobraPath, and, when it falls back to opt-in,
// the reason. On the default route (HamadryadPath) the tables are ON unless
// built with -tags hamadryad_notables: the runtime signature of each command
// already falls back to live rendering when stale. That holds only if the file
// compiles tagless, so the route must resolve to HamadryadPath both tagless and
// under -tags hamadryad; otherwise (and on the drop-in route, where upstream
// cobra has no RegisterPrebuilt) the file stays opt-in behind -tags hamadryad.
func TablesConstraint(dir, cobraPath string) (constraint, why string) {
	if cobraPath != HamadryadPath {
		return optIn, ""
	}
	bare, err := cobraPathTags(dir, "")
	if err != nil {
		return optIn, "the route without tags cannot be resolved (" + err.Error() + ")"
	}
	if bare != HamadryadPath {
		return optIn, "the CLI builds against " + bare + " without -tags hamadryad"
	}
	return optOut, ""
}

// testConstraint is the build constraint of the generated test, on both
// routes: its input hash covers go.mod and go.sum, so run tagless it would go
// red on every dependency bump; verification stays opt-in.
const testConstraint = optIn

// buildAdvice is the clause of the generated test's failure message that says
// how the tables get built in under -tags hamadryad.
func buildAdvice(cobraPath string) string {
	if cobraPath == HamadryadPath {
		return "and do not build with -tags hamadryad_notables"
	}
	return "and build with -tags hamadryad"
}

// noTablesMessage is the generated test's failure when no tables are
// registered; it names the build tag of the route dir's CLI is on.
func noTablesMessage(dir string) string {
	cp, err := CobraPathOf(dir)
	if err != nil {
		return "no tables registered: run hamadryad gen (" + err.Error() + ")"
	}
	return "no tables registered: run hamadryad gen, " + buildAdvice(cp)
}

// Source renders the tables file for a package named pkg whose CLI imports
// cobra from cobraPath, under the build constraint constraint (see
// TablesConstraint).
func Source(p *cobra.Prebuilt, pkg, cobraPath, constraint string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by hamadryad gen; DO NOT EDIT.\n\n")
	b.WriteString("//go:build " + constraint + "\n\n")
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	fmt.Fprintf(&b, "import cobra %s\n\n", strconv.Quote(cobraPath))
	b.WriteString("func init() { cobra.RegisterPrebuilt(&hamadryadPrebuilt) }\n\n")
	b.WriteString("var hamadryadPrebuilt = cobra.Prebuilt{\n")
	fmt.Fprintf(&b, "Format: %d,\nInputHash: %s,\nCommands: []cobra.PrebuiltCommand{\n", p.Format, strconv.Quote(p.InputHash))
	for _, e := range p.Commands {
		fmt.Fprintf(&b, "{Path: %s, Sig: %#x, Help: %s, Usage: %s},\n",
			strconv.Quote(e.Path), e.Sig, strconv.Quote(e.Help), strconv.Quote(e.Usage))
	}
	b.WriteString("},\nPlans: []cobra.FlagPlan{\n")
	for _, e := range p.Plans {
		fmt.Fprintf(&b, "{Set: %s, First: %s, Cap: %d},\n",
			strconv.Quote(e.Set), strconv.Quote(e.First), e.Cap)
	}
	b.WriteString("},\n}\n")
	return format.Source(b.Bytes())
}

// TestSource renders the test file for a package named pkg.
func TestSource(pkg, cobraPath string) []byte {
	return []byte("// Code generated by hamadryad gen; DO NOT EDIT.\n\n" +
		"//go:build " + testConstraint + "\n\n" +
		"package " + pkg + "\n\n" +
		"import (\n\t\"testing\"\n\n\t\"" + cobraPath + "/gen\"\n)\n\n" +
		"func TestHamadryadPrebuilt(t *testing.T) { gen.Check(t, \".\", RootCmd) }\n")
}

// TB is the part of testing.TB Check uses.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
	Errorf(format string, args ...any)
}

// Check is the generated test's body. With -hamadryad.update it regenerates
// the tables file in dir from newRoot; otherwise it asserts, for the tables
// the binary registered, that
//
//   - their input hash equals the current inputs' (else: regenerate),
//   - they equal what newRoot renders live (cobra.VerifyPrebuilt), and
//   - every command's help, run through Execute, is byte-identical with the
//     tables consulted and with them switched off.
func Check(t TB, dir string, newRoot func() *cobra.Command) {
	t.Helper()
	in, err := InputHash(dir)
	if err != nil {
		t.Fatalf("input hash: %v", err)
		return
	}
	if *update {
		p, err := cobra.GeneratePrebuilt(newRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		p.InputHash = in
		pkg, err := PackageOf(dir)
		if err != nil {
			t.Fatalf("%v", err)
			return
		}
		path, err := CobraPathOf(dir)
		if err != nil {
			t.Fatalf("%v", err)
			return
		}
		constraint, why := TablesConstraint(dir, path)
		if why != "" {
			fmt.Fprintf(os.Stderr, "hamadryad gen: %s stays opt-in (-tags hamadryad): %s\n", TablesFile, why)
		}
		src, err := Source(p, pkg, path, constraint)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		root, _ := moduleRoot(dir) // InputHash already found it
		src = recordReason(src, why, root)
		if err := os.WriteFile(filepath.Join(dir, TablesFile), src, 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		return
	}
	p := cobra.RegisteredPrebuilt()
	if p == nil {
		t.Fatalf("%s", noTablesMessage(dir))
		return
	}
	if p.InputHash != in {
		t.Errorf("tables were generated from other inputs (%s, now %s): run hamadryad gen", p.InputHash, in)
	}
	if err := cobra.VerifyPrebuilt(p, newRoot); err != nil {
		t.Errorf("%v", err)
	}
	for _, e := range p.Commands {
		with := helpOutput(newRoot, e.Path)
		cobra.RegisterPrebuilt(nil)
		without := helpOutput(newRoot, e.Path)
		cobra.RegisterPrebuilt(p)
		if with != without {
			t.Errorf("%q --help differs with the tables:\n--- tables\n%s--- live\n%s", e.Path, with, without)
		}
	}
}

// helpOutput runs `<path> --help` on a fresh tree and returns what it wrote.
func helpOutput(newRoot func() *cobra.Command, path string) string {
	root := newRoot()
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	args := strings.Fields(path)
	if len(args) > 0 {
		args = args[1:] // the first word is the root's own name
	}
	root.SetArgs(append(args, "--help"))
	if err := root.Execute(); err != nil {
		return "error: " + err.Error()
	}
	return buf.String()
}

// PackageOf names the package of the first non-test, non-generated Go source
// of dir.
func PackageOf(dir string) (string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || strings.HasPrefix(n, "zz_hamadryad_") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return "", err
		}
		if pkg := PackageName(b); pkg != "" {
			return pkg, nil
		}
	}
	return "", fmt.Errorf("gen: no Go package in %s", dir)
}

// PackageName returns the identifier after the first `package` keyword at the
// start of a line, or "" when there is none.
func PackageName(src []byte) string {
	for _, line := range strings.Split(string(src), "\n") {
		if rest, ok := strings.CutPrefix(line, "package "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
