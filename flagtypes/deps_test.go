package flagtypes_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const self = "github.com/go-hamadryad/hamadryad/flagtypes"

// deps returns the import paths pkg depends on, itself included, test files
// left out: what a binary importing pkg links in.
func deps(t *testing.T, pkg string) map[string]bool {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", pkg, err)
	}
	m := map[string]bool{}
	for _, l := range strings.Fields(string(out)) {
		m[l] = true
	}
	if len(m) < 2 {
		t.Fatalf("go list -deps %s printed %d packages: it read nothing", pkg, len(m))
	}
	return m
}

// TestNoHeavyDeps: no reflection, regexp, fmt, std flag, and neither flag
// package nor cobra (the values satisfy pflag's interfaces structurally, so one
// type serves our pflag, the drop-ins and upstream).
func TestNoHeavyDeps(t *testing.T) {
	// The control: the check must see an import when it is there.
	if !deps(t, "github.com/go-hamadryad/hamadryad/pflag/goflag")["flag"] {
		t.Fatal("control: pflag/goflag must depend on std flag, or this test sees nothing")
	}
	d := deps(t, self)
	for _, banned := range []string{
		"reflect", "regexp", "fmt", "flag", "text/template", "encoding/json",
		"github.com/go-hamadryad/hamadryad/pflag",
		"github.com/go-hamadryad/hamadryad/cobra",
		"github.com/spf13/pflag",
		"github.com/spf13/cobra",
	} {
		if d[banned] {
			t.Errorf("flagtypes depends on %s", banned)
		}
	}
}

// TestNoPackageInit: no init function and no package-level variable whose
// initialiser runs code (a call that is not a conversion or a builtin). A
// table of Choice or Form is a composite literal of constants: static data.
func TestNoPackageInit(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob: %v (%d files)", err, len(files))
	}
	fset := token.NewFileSet()
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.Name == "init" {
					t.Errorf("%s: func init", name)
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					for _, v := range spec.(*ast.ValueSpec).Values {
						ast.Inspect(v, func(n ast.Node) bool {
							if c, ok := n.(*ast.CallExpr); ok {
								t.Errorf("%s: package-level var runs a call: %s", name, fset.Position(c.Pos()))
							}
							return true
						})
					}
				}
			}
		}
	}
	if checked < 5 {
		t.Fatalf("checked %d source files: the guard saw nothing", checked)
	}
}

// The detector of TestNoPackageInit sees a call in a var initialiser.
func TestNoPackageInitControl(t *testing.T) {
	src := "package p\nvar x = f()\nfunc init() {}\n"
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls, inits := 0, 0
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == "init" {
				inits++
			}
		case *ast.GenDecl:
			ast.Inspect(d, func(n ast.Node) bool {
				if _, ok := n.(*ast.CallExpr); ok {
					calls++
				}
				return true
			})
		}
	}
	if calls != 1 || inits != 1 {
		t.Fatalf("calls=%d inits=%d", calls, inits)
	}
}
