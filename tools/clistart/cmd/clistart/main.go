// clistart measures what a cobra CLI pays between main() and RunE, without
// changing the CLI: it injects a benchmark file into the command's package
// through `go test -overlay`, so the repository under measurement is only read.
//
//	clistart --dir <package dir> --work <scratch dir> [--args "--help"] [--count 5] [--memprofile f]
//
// (the Go source it injects is a raw string below; it imports spf13/cobra on
// purpose, it measures that library)
//
// The package must be `package main` and export `RootCmd() *cobra.Command`.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const benchSrc = `package main

import (
	"io"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var clistartArgs = []string{%s}

func TestClistartCensus(t *testing.T) {
	var cmds, flags, runs int
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		cmds++
		if c.Run != nil || c.RunE != nil {
			runs++
		}
		c.Flags().VisitAll(func(*pflag.Flag) { flags++ })
		c.PersistentFlags().VisitAll(func(*pflag.Flag) { flags++ })
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(RootCmd())
	t.Logf("CENSUS commands=%%d flags=%%d runnable=%%d", cmds, flags, runs)
}

// Construct: the caller's RootCmd() alone.
func BenchmarkClistartConstruct(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RootCmd()
	}
}

// ConstructFindParse: RootCmd, command lookup, flag merge and parse; no Run.
func BenchmarkClistartConstructFindParse(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c := RootCmd()
		sub, rest, err := c.Find(clistartArgs)
		if err == nil {
			_ = sub.ParseFlags(rest)
		}
	}
}

// ConstructHelp: the whole Execute path for --help (default help/completion
// commands, help flag, template parse and render), output discarded.
func BenchmarkClistartConstructHelp(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c := RootCmd()
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		c.SetArgs([]string{"--help"})
		_ = c.Execute()
	}
}

// BareExecute: cobra's own per-Execute floor on an empty one-command tree.
func BenchmarkClistartBareExecute(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c := &cobra.Command{Use: "x", Run: func(*cobra.Command, []string) {}}
		c.SetArgs([]string{})
		_ = c.Execute()
	}
}
`

func render(args string) string {
	var q []string
	for _, a := range strings.Fields(args) {
		q = append(q, fmt.Sprintf("%q", a))
	}
	return fmt.Sprintf(benchSrc, strings.Join(q, ", "))
}

// options are the command line's values.
type options struct {
	dir, work, args, mem, bench string
	count                       int
}

// runner executes `go <args>` in dir; replaced by tests.
type runner func(dir string, goArgs []string) error

func goRunner(dir string, goArgs []string) error {
	cmd := exec.Command("go", goArgs...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// plan writes the injected file and the overlay under o.work and returns the
// package directory and the `go test` arguments.
func plan(o options) (string, []string, error) {
	if o.dir == "" || o.work == "" {
		return "", nil, fmt.Errorf("--dir and --work are required")
	}
	// Abs fails only when the working directory is gone, and then the
	// `go test` that follows fails with its own message.
	abs, _ := filepath.Abs(o.dir)
	if err := os.MkdirAll(o.work, 0o755); err != nil {
		return "", nil, err
	}
	src := filepath.Join(o.work, "clistart_bench_src.go")
	if err := os.WriteFile(src, []byte(render(o.args)), 0o644); err != nil {
		return "", nil, err
	}
	// A map of strings always marshals.
	ov, _ := json.Marshal(map[string]map[string]string{
		"Replace": {filepath.Join(abs, "zz_clistart_bench_test.go"): src},
	})
	ovPath := filepath.Join(o.work, "overlay.json")
	if err := os.WriteFile(ovPath, ov, 0o644); err != nil {
		return "", nil, err
	}
	goArgs := []string{"test", "-overlay", ovPath, "-run", "^TestClistartCensus$", "-v",
		"-bench", o.bench, "-benchmem", "-count", fmt.Sprint(o.count)}
	if o.mem != "" {
		goArgs = append(goArgs, "-memprofile", o.mem, "-memprofilerate", "1", "-o", filepath.Join(o.work, "bench.test"))
	}
	return abs, append(goArgs, "."), nil
}

// RootCmd is the command line.
func RootCmd(run runner) *cobra.Command {
	var o options
	cmd := &cobra.Command{
		Use:          "clistart --dir <package dir> --work <scratch dir>",
		Short:        "Measure what a cobra CLI pays between main() and RunE, without changing it",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			abs, goArgs, err := plan(o)
			if err != nil {
				return err
			}
			return run(abs, goArgs)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.dir, "dir", "", "package directory holding RootCmd()")
	f.StringVar(&o.work, "work", "", "scratch directory for the injected file and the overlay")
	f.StringVar(&o.args, "args", "", "arguments for the find+parse benchmark")
	f.IntVar(&o.count, "count", 3, "benchmark repetitions")
	f.StringVar(&o.mem, "memprofile", "", "write an allocation profile of -bench (sample rate 1)")
	f.StringVar(&o.bench, "bench", "Clistart", "benchmark pattern")
	return cmd
}

var osExit = os.Exit

func main() {
	if err := RootCmd(goRunner).Execute(); err != nil {
		osExit(2)
	}
}
