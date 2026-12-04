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
	src := strings.Replace(genCLI, "%s", importPath, 1)
	if extra != "" {
		src = strings.Replace(src, "\tcobra ", "\t_ \""+extra+"\"\n\tcobra ", 1)
	}
	return genFiles(t, gomod, map[string]string{"main.go": src})
}

// genFiles is genApp with the module's files given by name.
func genFiles(t *testing.T, gomod string, files map[string]string) (string, string, error) {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "go.mod"), []byte(gomod))
	writeFile(t, filepath.Join(dir, "go.sum"), sum)
	for n, b := range files {
		writeFile(t, filepath.Join(dir, n), []byte(b))
	}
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
// hamadryad's cobra. Before the fix gen did not build here (upstream cobra has
// no cobra/gen package); the tables must import hamadryad's cobra.
func TestGenInAModuleThatAlsoRequiresUpstreamCobra(t *testing.T) {
	gomod := upstreamMod() + "\nrequire " + hamadryad + " v0.5.2\n\nreplace " + hamadryad + " => " + repoRoot(t) + "\n"
	dir, out, err := genApp(t, gomod, hamadryad+"/cobra", "")
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	if s := readTables(t, dir); strings.Contains(s, "spf13") {
		t.Fatalf("tables import upstream cobra:\n%s", s)
	}
	goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")
}

// The silent case: spf13/cobra is replaced by the drop-in (which carries
// cobra/gen and RegisterPrebuilt, so tables importing it compile) while the CLI
// imports hamadryad's own cobra. Tables written for spf13/cobra would register
// into the drop-in copy, never into the cobra the CLI runs on. They must import
// hamadryad's cobra, and the verification test, which fails with "no tables
// registered" when they sit elsewhere, must pass.
func TestGenDoesNotRegisterIntoTheDropInWhenTheCLIUsesHamadryad(t *testing.T) {
	root := repoRoot(t)
	gomod := dropinMod(root, "pflag") + "\nrequire " + hamadryad + " v0.5.2\n\nreplace " + hamadryad + " => " + root + "\n"
	dir, out, err := genApp(t, gomod, hamadryad+"/cobra", "")
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	if s := readTables(t, dir); strings.Contains(s, "spf13") || !strings.Contains(s, `"`+hamadryad+`/cobra"`) {
		t.Fatalf("tables register into the drop-in cobra:\n%s", s)
	}
	goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")
}

const genSubMain = `package main

import (
	"os"

	"example.com/app/cli"
)

var RootCmd = cli.New

func main() {
	if err := RootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
`

// The CLI's RootCmd comes from a subpackage: main imports no cobra itself.
func TestGenWhenOnlyASubpackageImportsCobra(t *testing.T) {
	root := repoRoot(t)
	for _, tc := range []struct{ name, gomod, path, other string }{
		{"default route", hamadryadMod(root), hamadryad + "/cobra", "spf13"},
		{"drop-in route", dropinMod(root, "pflag"), "github.com/spf13/cobra", "go-hamadryad/hamadryad/cobra"},
	} {
		cli := strings.Replace(genCLI, "package main", "package cli", 1)
		cli = strings.Replace(cli, "RootCmd()", "New()", 1)
		cli = strings.Replace(cli, "\t\"os\"\n\n", "", 1)
		cli = strings.Replace(cli, "func main() {\n\tif err := RootCmd().Execute(); err != nil {\n\t\tos.Exit(1)\n\t}\n}\n", "", 1)
		cli = strings.Replace(cli, "%s", tc.path, 1)
		dir, out, err := genFiles(t, tc.gomod, map[string]string{"main.go": genSubMain, "cli/cli.go": cli})
		if err != nil {
			t.Fatalf("%s: gen: %v\n%s", tc.name, err, out)
		}
		if s := readTables(t, dir); !strings.Contains(s, `"`+tc.path+`"`) || strings.Contains(s, tc.other) {
			t.Fatalf("%s: tables import the wrong cobra:\n%s", tc.name, s)
		}
		goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")
	}
}

// Regenerating over tables left by the other route (or by an older schema)
// replaces them, and a failing gen leaves go.mod as it was.
func TestGenRegeneratesOverStaleTablesAndKeepsGoModOnFailure(t *testing.T) {
	root := repoRoot(t)
	gomod := hamadryadMod(root)
	stale := "// Code generated by hamadryad gen; DO NOT EDIT.\n\n//go:build hamadryad\n\npackage main\n\nimport cobra \"github.com/spf13/cobra\"\n\nfunc init() { cobra.RegisterPrebuilt(nil) }\n"
	src := strings.Replace(genCLI, "%s", hamadryad+"/cobra", 1)
	dir, out, err := genFiles(t, gomod, map[string]string{"main.go": src, "zz_hamadryad_prebuilt.go": stale})
	if err != nil {
		t.Fatalf("gen over stale tables: %v\n%s", err, out)
	}
	if s := readTables(t, dir); strings.Contains(s, "spf13") {
		t.Fatalf("stale tables survived:\n%s", s)
	}
	goCmd(t, dir, nil, "test", "-tags", "hamadryad", "-count=1", ".")

	// A failure (a CLI that does not compile) restores go.mod and the tables.
	broken := strings.Replace(src, "return root", "return nosuch", 1)
	dir, out, err = genFiles(t, gomod, map[string]string{"main.go": broken, "zz_hamadryad_prebuilt.go": stale})
	if err == nil {
		t.Fatalf("a broken CLI generated:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "go.mod")); string(b) != gomod {
		t.Fatalf("go.mod left modified:\n%s", b)
	}
	if got := readTables(t, dir); got != stale {
		t.Fatalf("stale tables not restored:\n%s", got)
	}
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
	dir, out, err = genApp(t, hamadryadMod(repoRoot(t)), "fmt", "")
	if err == nil || !strings.Contains(out, "imports neither") {
		t.Fatalf("neither: err %v\n%s", err, out)
	}
	if _, serr := os.Stat(filepath.Join(dir, "zz_hamadryad_prebuilt_test.go")); serr == nil {
		t.Error("neither: a test file was written")
	}
}
