// startbench times the process start-up of several commands the way fwimg#41
// does: every command is executed once per round, the rounds are interleaved
// (the starting command rotates, so no command always runs first or right
// after the same neighbour), the run is meant to be pinned to one core
// (`taskset -c 0`) with binaries built CGO_ENABLED=0, and the verdict is the
// MEDIAN of the rounds, in microseconds, with the 10th and 90th percentiles
// beside it. A command is "name=path arg arg ..." (arguments split on spaces).
//
//	startbench --rounds 400 true=/usr/bin/true cobra="bin/cobra --version"
//
// The first command is the reference: the table gives each other command's
// median minus the reference's.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var osExit = os.Exit

// spec is one command to time.
type spec struct {
	name string
	argv []string
}

// parseSpec reads "name=path arg arg".
func parseSpec(s string) (spec, error) {
	name, rest, ok := strings.Cut(s, "=")
	if !ok || name == "" {
		return spec{}, fmt.Errorf("command %q: want name=path [args...]", s)
	}
	argv := strings.Fields(rest)
	if len(argv) == 0 {
		return spec{}, fmt.Errorf("command %q: no program after '='", s)
	}
	return spec{name: name, argv: argv}, nil
}

// stat is the summary of one command's rounds.
type stat struct {
	name             string
	median, p10, p90 time.Duration
}

// summarize sorts a copy of d and reads the percentiles by nearest rank.
func summarize(name string, d []time.Duration) stat {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	// Nearest rank; the caller guarantees at least one round.
	at := func(p int) time.Duration { return s[max(0, (len(s)*p+99)/100-1)] }
	n := len(s)
	med := (s[(n-1)/2] + s[n/2]) / 2
	return stat{name: name, median: med, p10: at(10), p90: at(90)}
}

// order is the execution order of round r: a rotation of 0..n-1 starting at
// r mod n, so each command takes every position equally often.
func order(n, r int) []int {
	o := make([]int, n)
	for i := range o {
		o[i] = (r + i) % n
	}
	return o
}

// measure runs the commands rounds times (after warmup rounds that are
// dropped) and returns each command's wall times.
func measure(cmds []spec, rounds, warmup int) ([][]time.Duration, error) {
	out := make([][]time.Duration, len(cmds))
	for i := range out {
		out[i] = make([]time.Duration, rounds)
	}
	for r := -warmup; r < rounds; r++ {
		for _, i := range order(len(cmds), r+warmup) {
			c := exec.Command(cmds[i].argv[0], cmds[i].argv[1:]...)
			c.Stdin, c.Stdout, c.Stderr = nil, io.Discard, io.Discard
			t0 := time.Now()
			err := c.Run()
			d := time.Since(t0)
			if err != nil {
				// A non-zero exit still measures a start-up, but a command
				// that cannot start measures nothing.
				if _, ok := err.(*exec.ExitError); !ok {
					return nil, fmt.Errorf("%s: %w", cmds[i].name, err)
				}
			}
			if r >= 0 {
				out[i][r] = d
			}
		}
	}
	return out, nil
}

// table renders the markdown table; the first row is the reference.
func table(st []stat, rounds int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "| command | median µs | p10 | p90 | Δ median vs %s |\n|---|---:|---:|---:|---:|\n", st[0].name)
	for i, s := range st {
		delta := "—"
		if i > 0 {
			delta = fmt.Sprintf("%+d", (s.median - st[0].median).Microseconds())
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %s |\n", s.name, s.median.Microseconds(), s.p10.Microseconds(), s.p90.Microseconds(), delta)
	}
	fmt.Fprintf(&b, "\n%d interleaved rounds, medians.\n", rounds)
	return b.String()
}

// appendFile appends s to the file at path, creating it.
func appendFile(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(s)
	return errors.Join(werr, f.Close())
}

// RootCmd is the command line.
func RootCmd() *cobra.Command {
	var rounds, warmup int
	var summary string
	cmd := &cobra.Command{
		Use:          "startbench [flags] name=path[ args]...",
		Short:        "Time process start-up of several commands, interleaved, median of rounds",
		SilenceUsage: true,
		Args:         cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if rounds < 1 {
				return fmt.Errorf("--rounds must be at least 1")
			}
			cmds := make([]spec, 0, len(args))
			for _, a := range args {
				s, err := parseSpec(a)
				if err != nil {
					return err
				}
				cmds = append(cmds, s)
			}
			times, err := measure(cmds, rounds, warmup)
			if err != nil {
				return err
			}
			st := make([]stat, len(cmds))
			for i := range cmds {
				st[i] = summarize(cmds[i].name, times[i])
			}
			t := table(st, rounds)
			fmt.Fprint(cmd.OutOrStdout(), t)
			if summary == "" {
				return nil
			}
			return appendFile(summary, "### startbench\n\n"+t)
		},
	}
	cmd.Flags().IntVar(&rounds, "rounds", 400, "interleaved rounds")
	cmd.Flags().IntVar(&warmup, "warmup", 20, "warm-up rounds, dropped")
	cmd.Flags().StringVar(&summary, "summary", "", "also append the table to this file (GITHUB_STEP_SUMMARY)")
	return cmd
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		osExit(1)
	}
}
