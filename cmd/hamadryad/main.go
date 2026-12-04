// hamadryad is the command line of the hamadryad toolchain.
//
//	hamadryad gen [DIR]
//
// gen pre-renders the help and usage of the CLI whose main package is in DIR
// (default .) from its own RootCmd(), and writes them as immutable tables to
// zz_hamadryad_prebuilt.go next to a generated test that asserts the tables
// equal what RootCmd() renders at run time. The files carry the build tag
// hamadryad, so a build without it, or against upstream cobra, is unchanged.
// The CLI's package must import exactly one of github.com/go-hamadryad/hamadryad/cobra
// (the default route) or github.com/spf13/cobra (the drop-in route, go.mod
// replace); gen generates for that one and refuses both or neither.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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
	pkg, err := gen.PackageOf(dir)
	if err != nil {
		return err
	}
	path, err := gen.CobraPathOf(dir)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, gen.TestFile), gen.TestSource(pkg, path), 0o644); err != nil {
		return err
	}
	return runGo(dir, out, errOut, "test", "-tags", "hamadryad", "-count=1", "-run", "^TestHamadryadPrebuilt$", ".", "-args", "-hamadryad.update")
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
