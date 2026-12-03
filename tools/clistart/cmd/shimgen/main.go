// shimgen turns hamadryad's pflag and cobra packages into two modules that
// carry the UPSTREAM module paths, so a CLI that imports github.com/spf13/cobra
// is built against hamadryad with nothing but a go.mod replace and its own code
// unchanged:
//
//	shimgen --src . --out out/shim
//	go mod edit -replace github.com/spf13/cobra=$PWD/out/shim/cobra \
//	            -replace github.com/spf13/pflag=$PWD/out/shim/pflag
//
// A replace cannot point a module at a package of another path: the replacement
// go.mod must declare the path it replaces, and hamadryad's packages live at
// github.com/go-hamadryad/hamadryad/{cobra,pflag}. So the shim is a COPY of the
// non-test sources with one change: the import paths between the two packages
// name the upstream paths. Nothing else in a file is touched.
package main

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var osExit = os.Exit

// unquote reads an import path literal. The parser has already refused every
// malformed literal, so a test cannot reach its error with source text; it is
// a variable so a test can force the answer.
var unquote = strconv.Unquote

const modPath = "github.com/go-hamadryad/hamadryad"

// shims maps each hamadryad package to the upstream module path it stands in
// for.
var shims = map[string]string{
	"pflag": "github.com/spf13/pflag",
	"cobra": "github.com/spf13/cobra",
}

// rewrites maps each hamadryad import path to its upstream path.
func rewrites() map[string]string {
	m := map[string]string{}
	for pkg, up := range shims {
		m[modPath+"/"+pkg] = up
	}
	for _, sub := range subPackages {
		m[modPath+"/"+sub.dir] = sub.upstream
	}
	return m
}

// subPackages are the sub-packages that travel inside a shim module, each at
// its upstream path. pflag's internal hook package must be among them: the
// shim's pflag imports it, and an internal package cannot be reached from
// another module.
//
// optional marks a package that older checkouts lack: the start-up pilots shim
// an earlier release as their baseline, and it has no hook package to carry.
var subPackages = []struct {
	dir, upstream string
	optional      bool
}{
	{"cobra/gen", "github.com/spf13/cobra/gen", false},
	{"pflag/internal/goflaghook", "github.com/spf13/pflag/internal/goflaghook", true},
}

// edit is one replaced byte range.
type edit struct {
	start, end int
	text       string
}

// rewriteImports returns src with every import whose path is a key of m
// replaced by its value. Only the import path literal changes; an alias, a
// comment and the layout stay as they were.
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
			continue
		}
		edits = append(edits, edit{
			start: fset.Position(spec.Path.Pos()).Offset,
			end:   fset.Position(spec.Path.End()).Offset,
			text:  strconv.Quote(to),
		})
	}
	// Apply from the end so earlier offsets stay valid.
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := append([]byte(nil), src...)
	for _, e := range edits {
		tail := append([]byte(e.text), out[e.end:]...)
		out = append(out[:e.start], tail...)
	}
	return out, nil
}

// wanted reports whether a file of a package directory belongs in the shim:
// the package's own Go sources (not its tests) and its licence.
func wanted(name string) bool {
	if strings.HasSuffix(name, ".go") {
		return !strings.HasSuffix(name, "_test.go")
	}
	return strings.HasPrefix(name, "LICENSE") || name == "NOTICE"
}

// copyPackage writes the shim of one package directory into dstDir.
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
				return fmt.Errorf("%s: %w", e.Name(), err)
			}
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

// generate writes the two shim modules under out.
func generate(src, out, goVersion string) error {
	m := rewrites()
	for pkg, upstream := range shims {
		dst := filepath.Join(out, pkg)
		if err := copyPackage(filepath.Join(src, pkg), dst, m); err != nil {
			return err
		}
		gomod := "module " + upstream + "\n\ngo " + goVersion + "\n"
		if err := os.WriteFile(filepath.Join(dst, "go.mod"), []byte(gomod), 0o644); err != nil {
			return err
		}
	}
	// The generation side of the pre-built tables lives in a sub-package of
	// cobra, and pflag's std flag hooks in an internal one; each travels inside
	// its shim, at <upstream path>/<sub-directory>.
	for _, sub := range subPackages {
		from := filepath.Join(src, filepath.FromSlash(sub.dir))
		if _, err := os.Stat(from); sub.optional && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := copyPackage(from, filepath.Join(out, filepath.FromSlash(sub.dir)), m); err != nil {
			return err
		}
	}
	return nil
}

// RootCmd is the command line.
func RootCmd() *cobra.Command {
	var src, out, goVersion string
	cmd := &cobra.Command{
		Use:          "shimgen --src DIR --out DIR",
		Short:        "Write hamadryad's pflag and cobra as modules that carry the spf13 paths",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if out == "" {
				return fmt.Errorf("--out is required")
			}
			if err := generate(src, out, goVersion); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s/pflag and %s/cobra\n", out, out)
			return nil
		},
	}
	cmd.Flags().StringVar(&src, "src", ".", "hamadryad checkout (holds cobra/ and pflag/)")
	cmd.Flags().StringVar(&out, "out", "", "directory to write the two shim modules into")
	cmd.Flags().StringVar(&goVersion, "go", "1.24", "go directive of the shim modules (must not exceed the CLI's own)")
	return cmd
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		osExit(1)
	}
}
