// Package linkgraph holds the measurement code of design/link-graph.md: the
// variants of hamadryad that drop one linked dependency (generated copies, never
// the published packages), the per-package size of a built binary, the reading
// of the linker's -dumpdep output and of GODEBUG=inittrace=1.
package linkgraph

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Variant names one generated copy of hamadryad.
type Variant struct {
	Name  string
	Edits []func(root string) error
}

// Variants are the copies design/link-graph.md reports, "ham" being the
// unmodified one that all others are compared with.
func Variants() []Variant {
	return []Variant{
		{Name: "ham"},
		{Name: "notemplate", Edits: []func(string) error{dropTemplate}},
		{Name: "nonet", Edits: []func(string) error{dropNet}},
		{Name: "nocsv", Edits: []func(string) error{dropCSV}},
		{Name: "all3", Edits: []func(string) error{dropTemplate, dropNet, dropCSV}},
		{Name: "tmplnet", Edits: []func(string) error{dropTemplate, dropNet}},
		{Name: "importonly", Edits: []func(string) error{dropTemplate, importTemplate}},
	}
}

// importTemplate makes cobra import text/template and use nothing of it: after
// dropTemplate, the control that tells what the import alone costs.
func importTemplate(root string) error {
	return replace(filepath.Join(root, "cobra/cobra.go"),
		"\npackage cobra\n", "\npackage cobra\n\nimport _ \"text/template\"\n")
}

// Generate writes the tree of v under dir: the published packages of the
// repository at repo (edited as v says) and the hamadryad pilots of
// tools/ceiling, which it points at them with a replace directive. It returns
// the directory to build the pilots in.
func Generate(repo, dir string, v Variant) (string, error) {
	for _, sub := range []string{"cobra", "pflag", "internal", "tools/ceiling/fwimg/ham", "tools/ceiling/stamp/ham", "tools/ceiling/internal/spec"} {
		if err := copyGo(filepath.Join(repo, sub), filepath.Join(dir, sub)); err != nil {
			return "", err
		}
	}
	for _, f := range []string{"go.mod", "tools/ceiling/go.mod", "tools/ceiling/go.sum"} {
		if err := copyFile(filepath.Join(repo, f), filepath.Join(dir, f)); err != nil {
			return "", err
		}
	}
	mod := filepath.Join(dir, "tools/ceiling/go.mod")
	b, err := readFile(mod)
	if err != nil {
		return "", err
	}
	b = append(b, "\nreplace github.com/go-hamadryad/hamadryad => ../..\n"...)
	if err := writeFile(mod, b, 0o644); err != nil {
		return "", err
	}
	for _, e := range v.Edits {
		if err := e(dir); err != nil {
			return "", fmt.Errorf("variant %s: %w", v.Name, err)
		}
	}
	return filepath.Join(dir, "tools/ceiling"), nil
}

// copyGo copies the non-test Go files under from, subdirectories included,
// except cobra/doc and cobra/gen, which the pilots do not import.
func copyGo(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil && rel != "." {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		return copyFile(p, filepath.Join(to, rel))
	})
}

// readFile and writeFile rewrite the copied go.mod. A test replaces them: the
// file was written a moment before, so nothing else makes them fail.
var (
	readFile  = os.ReadFile
	writeFile = os.WriteFile
)

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

// replace substitutes old by new in file, refusing unless old occurs exactly
// once: an edit that silently applies to nothing would measure ham twice.
func replace(file, old, new string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if n := bytes.Count(b, []byte(old)); n != 1 {
		return fmt.Errorf("%s: %q occurs %d times, want 1", file, old, n)
	}
	return os.WriteFile(file, bytes.Replace(b, []byte(old), []byte(new), 1), 0o644)
}

func replaceAll(file string, pairs ...[2]string) error {
	for _, p := range pairs {
		if err := replace(file, p[0], p[1]); err != nil {
			return err
		}
	}
	return nil
}

// dropTemplate removes text/template from cobra. A template set by the program
// is then written verbatim: the variant gives up custom usage, help and version
// templates, and nothing else.
func dropTemplate(root string) error {
	return replaceAll(filepath.Join(root, "cobra/cobra.go"),
		[2]string{"\t\"text/template\"\n", ""},
		[2]string{"var templateFuncs = template.FuncMap{", "var templateFuncs = map[string]any{"},
		[2]string{"func AddTemplateFuncs(tmplFuncs template.FuncMap) {", "func AddTemplateFuncs(tmplFuncs map[string]any) {"},
		[2]string{"\t\t\tt := template.New(\"top\")\n\t\t\tt.Funcs(templateFuncs)\n\t\t\ttemplate.Must(t.Parse(text))\n\t\t\treturn t.Execute(w, data)\n",
			"\t\t\t_, err := io.WriteString(w, text)\n\t\t\treturn err\n"},
	)
}

// dropCSV removes encoding/csv from pflag: a slice or map value is split at
// every comma, so quoting is given up.
func dropCSV(root string) error {
	if err := replaceAll(filepath.Join(root, "pflag/slice.go"),
		[2]string{"\t\"encoding/csv\"\n", ""},
		[2]string{"return csv.NewReader(strings.NewReader(val)).Read()", "return strings.Split(val, \",\"), nil"},
	); err != nil {
		return err
	}
	return replaceAll(filepath.Join(root, "pflag/string_to.go"),
		[2]string{"\t\"encoding/csv\"\n", ""},
		[2]string{"\t\"io\"\n", ""},
		[2]string{`		r := csv.NewReader(strings.NewReader(val))
		var err error
		ss, err = r.Read()
		if err != nil {
			return err
		}
		if _, err := r.Read(); err != io.EOF { //nolint:errorlint // same comparison as upstream
			return fmt.Errorf("must be a single CSV record; quote fields containing newlines")
		}
`, "\t\tss = strings.Split(val, \",\")\n"},
	)
}

// dropNet removes every declaration of pflag that needs package net: the IP,
// IPMask, IPNet flag types, their slices, methods and package-level functions.
func dropNet(root string) error {
	// The one reference that is a case of a type switch, not a declaration.
	if err := replace(filepath.Join(root, "pflag/usage.go"),
		"\tcase *ipValue, *ipMaskValue, *ipNetValue:\n\t\treturn f.DefValue == \"<nil>\"\n", ""); err != nil {
		return err
	}
	return DropImport(filepath.Join(root, "pflag"), "net")
}

// formatNode prints a rewritten file. A test replaces it: an AST obtained by
// deleting declarations from a parsed file gives it no reason to fail.
var formatNode = format.Node

// DropImport deletes, from the package in dir, every top-level declaration that
// uses the import path, then every declaration that uses a deleted one, then the
// import itself.
func DropImport(dir, path string) error {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		files[n] = f
	}
	pkg := path[strings.LastIndex(path, "/")+1:]
	imports := func(f *ast.File) bool {
		for _, i := range f.Imports {
			if i.Path.Value == `"`+path+`"` {
				return true
			}
		}
		return false
	}
	gone := map[string]bool{} // dropped top-level type, func, var and const names
	dropped := map[ast.Decl]bool{}
	for changed := true; changed; {
		changed = false
		for _, f := range files {
			has := imports(f)
			for _, d := range f.Decls {
				if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT {
					continue
				}
				if dropped[d] || !uses(d, pkg, has, gone) {
					continue
				}
				dropped[d], changed = true, true
				for _, n := range declared(d) {
					gone[n] = true
				}
			}
		}
	}
	for n, f := range files {
		var keep []ast.Decl
		any := false
		for _, d := range f.Decls {
			if dropped[d] {
				any = true
				continue
			}
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT {
				var specs []ast.Spec
				for _, s := range g.Specs {
					if s.(*ast.ImportSpec).Path.Value != `"`+path+`"` {
						specs = append(specs, s)
					} else {
						any = true
					}
				}
				if len(specs) == 0 {
					continue
				}
				g.Specs = specs
			}
			keep = append(keep, d)
		}
		if !any {
			continue
		}
		f.Decls = keep
		pruneImports(f)
		f.Comments = nil // positions of comments of deleted nodes would garble the output
		var b bytes.Buffer
		if err := formatNode(&b, fset, f); err != nil {
			return err
		}
		if err := os.WriteFile(n, b.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// pruneImports removes the imports no remaining selector names.
func pruneImports(f *ast.File) {
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	var decls []ast.Decl
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.IMPORT {
			decls = append(decls, d)
			continue
		}
		var specs []ast.Spec
		for _, s := range g.Specs {
			i := s.(*ast.ImportSpec)
			name := strings.Trim(i.Path.Value, `"`)
			name = name[strings.LastIndex(name, "/")+1:]
			if i.Name != nil {
				name = i.Name.Name
			}
			if name == "_" || name == "." || used[name] {
				specs = append(specs, s)
			}
		}
		if len(specs) > 0 {
			g.Specs = specs
			decls = append(decls, g)
		}
	}
	f.Decls = decls
}

// uses reports whether d refers to the package (in a file that imports it) or
// to a dropped name. A selector's field or method name is not a reference.
func uses(d ast.Decl, pkg string, imported bool, gone map[string]bool) bool {
	found := false
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && imported && id.Name == pkg {
				found = true
				return false
			}
			ast.Inspect(x.X, visit)
			return false
		case *ast.Field:
			// A field or parameter name is not a reference, its type is.
			ast.Inspect(x.Type, visit)
			return false
		case *ast.Ident:
			if gone[x.Name] {
				found = true
			}
		}
		return !found
	}
	if f, ok := d.(*ast.FuncDecl); ok {
		// The name of a method is not a use: only receiver, signature and body.
		if f.Recv != nil {
			ast.Inspect(f.Recv, visit)
		}
		ast.Inspect(f.Type, visit)
		if f.Body != nil {
			ast.Inspect(f.Body, visit)
		}
		return found
	}
	ast.Inspect(d, visit)
	return found
}

// declared lists the package-scope names d declares (methods declare none).
func declared(d ast.Decl) []string {
	var out []string
	switch x := d.(type) {
	case *ast.FuncDecl:
		if x.Recv == nil {
			out = append(out, x.Name.Name)
		}
	case *ast.GenDecl:
		for _, s := range x.Specs {
			switch s := s.(type) {
			case *ast.TypeSpec:
				out = append(out, s.Name.Name)
			case *ast.ValueSpec:
				for _, n := range s.Names {
					out = append(out, n.Name)
				}
			}
		}
	}
	return out
}
