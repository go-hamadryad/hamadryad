// Command testboth runs the repository's two test suites in turn and stops at
// the first red one: the in-package tests of the main module (go test
// ./cobra/ ./pflag/), then the differential suite of the oracle module (cd
// oracle; go test ./...). It exists so a mutation sweep, which drives one
// command, sees every test that holds a guard, not only one module's.
//
// Run it from the repository root: go run ./internal/testboth
package main

import (
	"fmt"
	"os"
	"os/exec"
)

type step struct {
	dir  string
	args []string
}

var steps = []step{
	{".", []string{"test", "./cobra/", "./pflag/"}},
	{"oracle", []string{"test", "./..."}},
}

func main() { os.Exit(run(steps, os.Stdout, os.Stderr)) }

func run(steps []step, stdout, stderr *os.File) int {
	for _, s := range steps {
		cmd := exec.Command("go", s.args...)
		cmd.Dir = s.dir
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(stderr, "testboth: go %v in %s: %v\n", s.args, s.dir, err)
			return 1
		}
	}
	return 0
}
