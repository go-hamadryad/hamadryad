// Command ceilingbuild builds the ceiling pilots for linux/amd64, prints their
// sizes, and runs `offload startbench` once per measured path with the three
// variants (upstream cobra, hamadryad, hand-written) and a bare func main(){}
// floor, three byte-identical copies each (the A/A control), one report file per
// path. See design/ceiling.md.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// variants are the program suffixes of one pilot, in baseline order.
var variants = []string{"up", "ham", "min"}

type path struct {
	Name  string   // report label, e.g. "fwimg-help"
	Pilot string   // fwimg or stamp
	Args  []string // arguments of the measured command
}

var paths = []path{
	{"fwimg-version", "fwimg", []string{"--version"}},
	{"fwimg-help", "fwimg", []string{"--help"}},
	{"fwimg-info", "fwimg", []string{"info", "x"}},
	{"stamp-pretool", "stamp", []string{"--pretool"}},
	{"stamp-help", "stamp", []string{"--help"}},
}

// programs lists the packages to build: output name -> package.
func programs() map[string]string {
	m := map[string]string{"bare": "./bare"}
	for _, p := range []string{"fwimg", "stamp"} {
		for _, v := range variants {
			m[p+"-"+v] = "./" + p + "/" + v
		}
	}
	return m
}

// startbenchArgs builds the argument list of `offload startbench` for one path:
// the bare floor first would make it the baseline, so upstream goes first and
// the other differences are read against it.
func startbenchArgs(dir string, p path, rounds, runs int, pmu bool, host string, maxLoad float64) []string {
	a := []string{"startbench", "--rounds", strconv.Itoa(rounds), "--copies", "3", "--baseline", "up",
		"--max-load", strconv.FormatFloat(maxLoad, 'g', -1, 64)}
	if runs > 1 {
		a = append(a, "--runs", strconv.Itoa(runs))
	}
	if pmu {
		a = append(a, "--pmu-sudo")
	}
	if host != "" {
		a = append(a, "--host", host)
	}
	for _, v := range variants {
		// startbench takes each command as ONE argument: label=path arg arg.
		a = append(a, strings.Join(append([]string{v + "=" + filepath.Join(dir, p.Pilot+"-"+v)}, p.Args...), " "))
	}
	return append(a, "bare="+filepath.Join(dir, "bare"))
}

// goBuild and offloadRun are the two external commands, replaceable by tests.
var (
	goBuild = func(out, pkg string, w io.Writer) error {
		c := exec.Command("go", "build", "-o", out, pkg)
		c.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
		c.Stdout, c.Stderr = w, w
		return c.Run()
	}
	offloadRun = func(args []string, report io.Writer) error {
		x := exec.Command("offload", args...)
		x.Stdout, x.Stderr = report, report
		return x.Run()
	}
)

// statFile reads the size of a built binary; a test replaces it.
var statFile = os.Stat

func build(dir string, w io.Writer) error {
	for name, pkg := range programs() {
		out := filepath.Join(dir, name)
		if err := goBuild(out, pkg, w); err != nil {
			return fmt.Errorf("build %s: %w", pkg, err)
		}
		st, err := statFile(out)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "SIZE %-12s %9d bytes\n", name, st.Size())
	}
	return nil
}

func RootCmd() *cobra.Command {
	var dir, host string
	var rounds, runs int
	var maxLoad float64
	var run, pmu bool
	cmd := &cobra.Command{
		Use:          "ceilingbuild",
		Short:        "Build the ceiling pilots and run startbench on them",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if dir == "" {
				return fmt.Errorf("--out is required (a durable directory, never /tmp)")
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			w := c.OutOrStdout()
			if err := build(dir, w); err != nil {
				return err
			}
			for _, p := range paths {
				a := startbenchArgs(dir, p, rounds, runs, pmu, host, maxLoad)
				fmt.Fprintf(w, "offload %v\n", a)
				if !run {
					continue
				}
				report, err := os.Create(filepath.Join(dir, "report-"+p.Name+".txt"))
				if err != nil {
					return err
				}
				err = offloadRun(a, report)
				_ = report.Close() // the child wrote through its own descriptor
				if err != nil {
					return fmt.Errorf("startbench %s: %w (see %s)", p.Name, err, report.Name())
				}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&dir, "out", "", "directory for the binaries and the reports (required)")
	f.StringVar(&host, "host", "", "ssh host of offload (default offload's own)")
	f.IntVar(&rounds, "rounds", 400, "measured rounds")
	f.IntVar(&runs, "runs", 1, "repeat the interleaved measurement")
	f.Float64Var(&maxLoad, "max-load", 8, "refuse to time when the host's 1-minute load is above this")
	f.BoolVar(&run, "run", false, "run startbench (otherwise only build and print the command lines)")
	f.BoolVar(&pmu, "pmu-sudo", false, "read the PMU counters through offload's sudo wrapper")
	return cmd
}

var osExit = os.Exit

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "ceilingbuild:", err)
		osExit(1)
	}
}
