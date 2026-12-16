package oracle

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func upstreamPflagDir(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/spf13/pflag").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// TestGeneratedCommandLineIsNotStale regenerates pflag/commandline_gen.go from
// upstream pflag v1.1.0 with internal/gencommandline and fails when the
// committed file differs: the generator and its output travel together.
func TestGeneratedCommandLineIsNotStale(t *testing.T) {
	out := filepath.Join(t.TempDir(), "commandline_gen.go")
	cmd := exec.Command("go", "run", "./internal/gencommandline",
		"-upstream", upstreamPflagDir(t), "-ours", "pflag", "-out", out)
	cmd.Dir = ".."
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generator: %v\n%s", err, b)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../pflag/commandline_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("pflag/commandline_gen.go is stale: run `go run ./internal/gencommandline -upstream <pflag@v1.1.0 dir> -ours pflag -out pflag/commandline_gen.go`")
	}
}

func parseSurface(t *testing.T, dir string) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	text := func(n ast.Node) string {
		var b bytes.Buffer
		_ = printer.Fprint(&b, fset, n)
		return b.String()
	}
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if !d.Name.IsExported() {
						continue
					}
					key := "func " + d.Name.Name
					if d.Recv != nil {
						// Methods of unexported types are not API.
						if !ast.IsExported(strings.TrimPrefix(text(d.Recv.List[0].Type), "*")) {
							continue
						}
						key = "method " + text(d.Recv.List[0].Type) + "." + d.Name.Name
					}
					m[key] = text(d.Type)
				case *ast.GenDecl:
					for _, s := range d.Specs {
						switch s := s.(type) {
						case *ast.ValueSpec:
							for _, n := range s.Names {
								if n.IsExported() {
									m["var "+n.Name] = ""
								}
							}
						case *ast.TypeSpec:
							if s.Name.IsExported() {
								m["type "+s.Name.Name] = ""
							}
						}
					}
				}
			}
		}
	}
	return m
}

// TestExportedSurfaceMatchesUpstream compares every exported function, method,
// variable and type name of the two packages, with signatures.
func TestExportedSurfaceMatchesUpstream(t *testing.T) {
	up := parseSurface(t, upstreamPflagDir(t))
	our := parseSurface(t, "../pflag")
	gof := parseSurface(t, "../pflag/goflag")
	// The std flag bridge is in pflag/goflag, so that pflag does not import
	// the std flag package: upstream's methods there are functions taking the
	// *FlagSet first (signatures differ by that parameter, so only the name is
	// compared), and pflag has the one hook they need.
	moved := map[string]string{
		"func PFlagFromGoFlag":            "func PFlagFromGoFlag",
		"func ParseSkippedFlags":          "func ParseSkippedFlags",
		"method *FlagSet.AddGoFlag":       "func AddGoFlag",
		"method *FlagSet.AddGoFlagSet":    "func AddGoFlagSet",
		"method *FlagSet.CopyToGoFlagSet": "func CopyToGoFlagSet",
	}
	for k, sig := range up {
		if to, isMoved := moved[k]; isMoved {
			if _, ok := gof[to]; !ok {
				t.Errorf("%s: not in pflag/goflag as %s", k, to)
			}
			if _, ok := our[k]; ok {
				t.Errorf("%s: still in pflag, which must not import std flag", k)
			}
			continue
		}
		got, ok := our[k]
		if !ok {
			t.Errorf("missing %s", k)
			continue
		}
		if got != sig {
			t.Errorf("%s: upstream %s, ours %s", k, sig, got)
		}
	}
	// The other direction: nothing exported that upstream lacks, unless it is
	// listed here with the reason. A stale entry fails as well.
	extras := map[string]string{
		"method *FlagSet.RegisterPlans": "flag plans (hamadryad gen, plan.go): capacity hints of flag sets, builtin types only; cobra reaches it through an interface assertion so that it still builds against upstream pflag",
	}
	ownExtra := map[string]bool{}
	for k := range our {
		if _, inUp := up[k]; !inUp {
			reason, ok := extras[k]
			if !ok {
				t.Errorf("pflag exports %s, which upstream does not have and no reason is listed", k)
			}
			_ = reason
			ownExtra[k] = true
		}
	}
	for k := range extras {
		if !ownExtra[k] {
			t.Errorf("extras lists %s, which pflag no longer exports", k)
		}
	}
	// pflag/goflag exports exactly the moved bridge and what is listed here.
	goExtras := map[string]string{}
	movedTo := map[string]bool{}
	for _, to := range moved {
		movedTo[to] = true
	}
	for k := range gof {
		if !movedTo[k] && goExtras[k] == "" {
			t.Errorf("pflag/goflag exports %s: not a moved upstream name and no reason is listed", k)
		}
	}
	for to := range movedTo {
		if _, ok := gof[to]; !ok {
			t.Errorf("pflag/goflag lacks %s", to)
		}
	}
	for _, must := range []string{"var CommandLine", "var Usage", "func Parse", "func PFlagFromGoFlag", "func ParseSkippedFlags", "method *FlagSet.AddGoFlagSet", "method *FlagSet.CopyToGoFlagSet", "func VarP", "func StringP", "func BoolFuncP"} {
		if _, ok := up[must]; !ok {
			t.Errorf("sanity: upstream lacks %s; the comparison reads nothing", must)
		}
	}
}
