package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// The package-level cost of linking the shim into a real binary, measured the way
// the runtime reports it (GODEBUG=inittrace=1): registering generated tables and
// plans from init must not allocate in the program's own package, and cobra and
// pflag keep their ceilings. A test of the in-process allocations cannot see this:
// init runs before main and before any testing.AllocsPerRun.
func TestGeneratedBinaryInitAllocatesNothingInMain(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a module")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cobra", "command.go")); err != nil {
		t.Skipf("not inside a hamadryad checkout: %v", err)
	}
	out := t.TempDir()
	env := append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local")
	run := func(dir string, extra []string, name string, args ...string) string {
		t.Helper()
		c := exec.Command(name, args...)
		c.Dir = dir
		c.Env = append(append([]string{}, env...), extra...)
		var so, se bytes.Buffer
		c.Stdout, c.Stderr = &so, &se
		if err := c.Run(); err != nil {
			t.Fatalf("%s %v: %v\n%s%s", name, args, err, so.String(), se.String())
		}
		return se.String()
	}

	if _, err := generate(root, filepath.Join(out, "shim"), "1.24"); err != nil {
		t.Fatal(err)
	}
	gen := filepath.Join(out, "hamadryad")
	run(root, nil, "go", "build", "-o", gen, "./cmd/hamadryad")

	app := filepath.Join(out, "app")
	write(t, filepath.Join(app, "go.mod"), "module example.com/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgithub.com/spf13/pflag v1.0.9\n)\n\nreplace github.com/spf13/cobra => "+filepath.Join(out, "shim", "cobra")+"\n\nreplace github.com/spf13/pflag => "+filepath.Join(out, "shim", "pflag")+"\n")
	write(t, filepath.Join(app, "main.go"), `package main

import (
	"os"

	"github.com/spf13/cobra"
)

func RootCmd() *cobra.Command {
	root := &cobra.Command{Use: "app", Short: "a probe", Run: func(*cobra.Command, []string) {}}
	root.Flags().Bool("verbose", false, "verbose")
	root.Flags().String("name", "", "name")
	root.PersistentFlags().Int("level", 1, "level")
	sub := &cobra.Command{Use: "sub", Short: "a subcommand", Run: func(*cobra.Command, []string) {}}
	sub.Flags().Bool("force", false, "force")
	sub.Flags().Duration("wait", 0, "wait")
	root.AddCommand(sub)
	return root
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
`)
	run(app, nil, gen, "gen", ".")
	bin := filepath.Join(out, "app-bin")
	run(app, nil, "go", "build", "-tags", "hamadryad", "-o", bin, ".")
	trace := run(app, []string{"GODEBUG=inittrace=1"}, bin, "--help")

	re := regexp.MustCompile(`(?m)^init (\S+) @[\d.]+ ms, [\d.]+ ms clock, (\d+) bytes, (\d+) allocs$`)
	allocs := map[string]int{}
	for _, m := range re.FindAllStringSubmatch(trace, -1) {
		n, _ := strconv.Atoi(m[3])
		allocs[m[1]] = n
	}
	for pkg, ceiling := range map[string]int{"main": 0, "github.com/spf13/cobra": 12, "github.com/spf13/pflag": 2} {
		got, ok := allocs[pkg]
		if !ok {
			// A package without init work is not traced at all: zero allocations.
			if ceiling == 0 {
				continue
			}
			t.Fatalf("no inittrace line for %s in:\n%s", pkg, trace)
		}
		if got > ceiling {
			t.Errorf("init %s allocated %d times, ceiling %d\n%s", pkg, got, ceiling, trace)
		}
	}
	if _, ok := allocs["main"]; !ok {
		t.Fatalf("no inittrace line for main: the generated file registered nothing from init?\n%s", trace)
	}
}
