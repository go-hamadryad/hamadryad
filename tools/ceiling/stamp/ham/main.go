// Command stamp-up is the replystamp-shaped pilot on upstream spf13/cobra
// (fleettools v0.207.2 cmd/replystamp/main.go:331): six root flags, interspersed
// off, a help func, one subcommand with one flag. RunE does nothing, as in
// oracle/design5_profile_test.go. stamp/ham is this file with the import line
// changed and stamp/min is the same command line written by hand.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/go-hamadryad/hamadryad/cobra"
)

const long = "l"

func RootCmd() *cobra.Command {
	var s string
	var b1, b2 bool
	var d time.Duration
	var n, last int
	c := &cobra.Command{Use: "replystamp", Short: "s", Long: long, Args: cobra.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true}
	c.Flags().SetInterspersed(false)
	c.SetHelpFunc(func(cmd *cobra.Command, _ []string) { fmt.Fprintln(cmd.ErrOrStderr(), cmd.Long) })
	c.Flags().StringVar(&s, "transcript", "", "u")
	c.Flags().Bool("clock", false, "u")
	c.Flags().BoolVar(&b1, "hook", false, "u")
	c.Flags().BoolVar(&b2, "pretool", false, "u")
	c.Flags().DurationVar(&d, "tolerance", 3*time.Hour, "u")
	c.Flags().IntVar(&n, "max-blocks", 2, "u")
	c.RunE = func(*cobra.Command, []string) error { return nil }
	w := &cobra.Command{Use: "why [--last N]", Short: "w", Args: cobra.NoArgs, SilenceUsage: true, RunE: func(*cobra.Command, []string) error { return nil }}
	w.Flags().IntVar(&last, "last", 1, "u")
	c.AddCommand(w)
	return c
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "replystamp: %v\n", err)
		os.Exit(1)
	}
}
