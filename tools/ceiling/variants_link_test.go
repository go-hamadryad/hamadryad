package ceiling

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/tools/ceiling/internal/linkgraph"
)

// TestVariantsLink reads the graph of the linux/amd64 build of every variant:
// the packages a variant claims to remove are gone, the others of the three are
// still there, and ham, the control, has all three. Identical output, which
// TestVariantsMatchHam checks, says nothing about this.
//
// Two graphs are read. The import graph (go list -deps) covers all three. The
// binary covers text/template and net only: the pilots call no slice or map
// flag, so the linker keeps no symbol of encoding/csv even in ham.
func TestVariantsLink(t *testing.T) {
	const tmpl, netp, csv = "text/template", "net", "encoding/csv"
	removes := map[string][]string{
		"ham":        nil,
		"notemplate": {tmpl},
		"nonet":      {netp},
		"nocsv":      {csv},
		"all3":       {tmpl, netp, csv},
		"tmplnet":    {tmpl, netp},
		"importonly": nil,
	}
	out := t.TempDir()
	for _, v := range linkgraph.Variants() {
		gone, ok := removes[v.Name]
		if !ok {
			t.Errorf("%s: no claim to check", v.Name)
			continue
		}
		dir, err := linkgraph.Generate("../..", filepath.Join(out, v.Name), v)
		if err != nil {
			t.Fatal(err)
		}
		goTool := func(args ...string) string {
			c := exec.Command("go", args...)
			c.Dir = dir
			c.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
			msg, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: go %v: %v\n%s", v.Name, args, err, msg)
			}
			return string(msg)
		}
		for pilot := range cases {
			pkg := "./" + pilot + "/ham"
			deps := strings.Fields(goTool("list", "-deps", pkg))
			bin := filepath.Join(out, v.Name+"-"+pilot)
			goTool("build", "-trimpath", "-o", bin, pkg)
			s, err := linkgraph.ReadSizes(bin)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{tmpl, netp, csv} {
				want := !slices.Contains(gone, p)
				if got := slices.Contains(deps, p); got != want {
					t.Errorf("%s %s: %s imported %v, want %v", v.Name, pilot, p, got, want)
				}
				if got := s.Packages[p] > 0; p != csv && got != want {
					t.Errorf("%s %s: %s linked %v, want %v", v.Name, pilot, p, got, want)
				}
			}
		}
	}
}
