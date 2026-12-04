package oracle

// hamadryad gen generates for the cobra the CLI's package imports: both routes
// end to end (the generated test builds and passes), the refusals for a package
// importing both or neither, and the regression where a module that also
// requires upstream cobra got tables registered into upstream, silently unused.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const genCLI = `package main

import (
	"os"

	cobra "%s"
)

func RootCmd() *cobra.Command {
	root := &cobra.Command{Use: "tool", Short: "a tool", Run: func(*cobra.Command, []string) {}}
	root.AddCommand(&cobra.Command{Use: "run", Short: "run it", Run: func(*cobra.Command, []string) {}})
	return root
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
`

func hamadryadMod(root string) string {
	return "module example.com/app\n\ngo 1.27.4\n\nrequire " + hamadryad + " v0.5.2\n" +
		"\nreplace " + hamadryad + " => " + root + "\n"
}

// genTool builds cmd/hamadryad once per call.
func genTool(t *testing.T, root string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "hamadryad.bin")
	goCmd(t, root, nil, "build", "-buildvcs=false", "-o", bin, "./cmd/hamadryad")
	return bin
}

// genApp writes a module with go.mod gomod and a main.go whose cobra import is
// importPath (plus extra, if any), runs hamadryad gen on it and returns the
// directory, the command's output and its error.
func genApp(t *testing.T, gomod, importPath, extra string) (string, string, error) {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "go.mod"), []byte(gomod))
	writeFile(t, filepath.Join(dir, "go.sum"), sum)
	src := strings.Replace(genCLI, "%s", importPath, 1)
	if extra != "" {
		src = strings.Replace(src, "\tcobra ", "\t_ \""+extra+"\"\n\tcobra ", 1)
	}
	writeFile(t, filepath.Join(dir, "main.go"), []byte(src))
	cmd := exec.Command(genTool(t, root), "gen", dir)
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0")
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	err = cmd.Run()
	return dir, b.String(), err
}

func readTables(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "zz_hamadryad_prebuilt.go"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGenDefaultRouteHamadryadImportPath(t *testing.T) {
	dir, out, err := genApp(t, hamadryadMod(repoRoot(t)), hamadryad+"/cobra", "")
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	if s := readTables(t, dir); !strings.Contains(s, `"`+hamadryad+`/cobra"`) || strings.Contains(s, "spf13") {
		t.Fatalf("tables import the wrong cobra:\n%s", s)
	}
	goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")
}

func TestGenDropInRoute(t *testing.T) {
	dir, out, err := genApp(t, dropinMod(repoRoot(t), "pflag"), "github.com/spf13/cobra", "")
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	if s := readTables(t, dir); !strings.Contains(s, `"github.com/spf13/cobra"`) || strings.Contains(s, "go-hamadryad") {
		t.Fatalf("tables import the wrong cobra:\n%s", s)
	}
	goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")
}

// A module that also requires upstream cobra (no replace): the CLI imports
// hamadryad's cobra. Before the fix gen wrote tables importing spf13/cobra,
// which compiled and registered into upstream, silently never used. The
// tables must import hamadryad's cobra and the verification test must pass,
// which it cannot if they registered elsewhere ("no tables registered").
func TestGenDoesNotRegisterIntoUpstreamCobra(t *testing.T) {
	gomod := upstreamMod() + "\nrequire " + hamadryad + " v0.5.2\n\nreplace " + hamadryad + " => " + repoRoot(t) + "\n"
	dir, out, err := genApp(t, gomod, hamadryad+"/cobra", "")
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	if s := readTables(t, dir); strings.Contains(s, "spf13") {
		t.Fatalf("tables register into upstream cobra:\n%s", s)
	}
	goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")
}

func TestGenRefusesBothAndNeither(t *testing.T) {
	// Both: the CLI imports hamadryad's cobra and upstream's.
	gomod := upstreamMod() + "\nrequire " + hamadryad + " v0.5.2\n\nreplace " + hamadryad + " => " + repoRoot(t) + "\n"
	dir, out, err := genApp(t, gomod, hamadryad+"/cobra", "github.com/spf13/cobra")
	if err == nil || !strings.Contains(out, "imports both") {
		t.Fatalf("both: err %v\n%s", err, out)
	}
	for _, f := range []string{"zz_hamadryad_prebuilt.go", "zz_hamadryad_prebuilt_test.go"} {
		if _, serr := os.Stat(filepath.Join(dir, f)); serr == nil {
			t.Errorf("both: %s was written", f)
		}
	}
	// Neither: the CLI imports a cobra of another path.
	dir, out, err = genApp(t, hamadryadMod(repoRoot(t)), "example.com/other/cobra", "")
	if err == nil || !strings.Contains(out, "imports neither") {
		t.Fatalf("neither: err %v\n%s", err, out)
	}
	if _, serr := os.Stat(filepath.Join(dir, "zz_hamadryad_prebuilt_test.go")); serr == nil {
		t.Error("neither: a test file was written")
	}
}
