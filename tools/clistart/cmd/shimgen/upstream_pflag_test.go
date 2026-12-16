package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A consumer that replaces ONLY spf13/cobra and keeps upstream pflag v1.0.9 must
// still build (step 4 of #28), and the flag plans must not be taken: upstream
// pflag has no plan code, so cobra's interface assertion fails and a flag set is
// built exactly as before.
func TestCobraOnlyShimBuildsAgainstUpstreamPflagAndTakesNoPlan(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cobra", "command.go")); err != nil {
		t.Skipf("not inside a hamadryad checkout: %v", err)
	}
	out := t.TempDir()
	if _, err := generate(root, filepath.Join(out, "shim"), "1.24"); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(out, "app")
	write(t, filepath.Join(app, "go.mod"), "module example.com/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgithub.com/spf13/pflag v1.0.9\n)\n\nreplace github.com/spf13/cobra => "+filepath.Join(out, "shim", "cobra")+"\n")
	write(t, filepath.Join(app, "main.go"), `package main

import (
	"fmt"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func main() {
	_, has := any(pflag.NewFlagSet("c", 0)).(interface {
		RegisterPlans(n int, at func(i int) (set, first string, caps int))
	})
	build := func() {
		fs := pflag.NewFlagSet("c", pflag.ContinueOnError)
		fs.Bool("a", false, "u")
		fs.Bool("b", false, "u")
		fs.Bool("c", false, "u")
	}
	before := testing.AllocsPerRun(100, build)
	cobra.RegisterPrebuilt(&cobra.Prebuilt{Format: cobra.PrebuiltFormat, Plans: []cobra.FlagPlan{{Set: "c", First: "a", Cap: 3}}})
	after := testing.AllocsPerRun(100, build)
	cmd := &cobra.Command{Use: "x", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().Bool("v", false, "verbose")
	cmd.SetArgs([]string{"--v"})
	fmt.Println("executed", cmd.Execute() == nil, "upstream-has-plans", has, "allocs-equal", before == after)
}
`)
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = app
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("a cobra-only replacement does not build or run against upstream pflag: %v\n%s", err, stderr.String())
	}
	if got, want := strings.TrimSpace(stdout.String()), "executed true upstream-has-plans false allocs-equal true"; got != want {
		t.Fatalf("probe printed %q, want %q", got, want)
	}
}
