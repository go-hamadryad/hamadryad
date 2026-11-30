// hamadryad is the command line of the hamadryad toolchain.
//
//	hamadryad gen [DIR]
//
// gen pre-renders the help and usage of the CLI whose main package is in DIR
// (default .) from its own RootCmd(), and writes them as immutable tables to
// zz_hamadryad_prebuilt.go next to a generated test that asserts the tables
// equal what RootCmd() renders at run time. The files carry the build tag
// hamadryad, so a build without it, or against upstream cobra, is unchanged.
// The CLI must be built against hamadryad's cobra (go.mod replace), which
// carries the github.com/spf13/cobra path.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/go-hamadryad/hamadryad/cobra"
	"github.com/go-hamadryad/hamadryad/cobra/gen"
)

var osExit = os.Exit

// runGo runs `go args...` in dir, with its output on out.
var runGo = func(dir string, out, errOut *os.File, args ...string) error {
	c := exec.Command("go", args...)
	c.Dir = dir
	c.Stdout, c.Stderr = out, errOut
	return c.Run()
}

func generate(dir string, out, errOut *os.File) error {
	pkg, _, err := packageOf(dir)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, gen.TestFile), gen.TestSource(pkg, gen.CobraPath), 0o644); err != nil {
		return err
	}
	return runGo(dir, out, errOut, "test", "-tags", "hamadryad", "-count=1", "-run", "^TestHamadryadPrebuilt$", ".", "-args", "-hamadryad.update")
}

// packageOf names the package of the first Go source of dir.
func packageOf(dir string) (string, string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", "", err
	}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || strings.HasPrefix(n, "zz_hamadryad_") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return "", "", err
		}
		if p := gen.PackageName(b); p != "" {
			return p, n, nil
		}
	}
	return "", "", fmt.Errorf("no Go package in %s", dir)
}

// RootCmd is the command line.
func RootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "hamadryad",
		Short:         "hamadryad toolchain",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	gc := &cobra.Command{
		Use:   "gen [DIR]",
		Short: "Generate pre-built help and usage tables for the CLI in DIR",
		Long: "Generate zz_hamadryad_prebuilt.go and its equality test from the CLI's own RootCmd().\n" +
			"The tables are consulted only while a command's signature still equals the one they\n" +
			"were rendered from; anything else renders live.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			return generate(dir, os.Stdout, os.Stderr)
		},
	}
	root.AddCommand(gc)
	return root
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		osExit(1)
	}
}
