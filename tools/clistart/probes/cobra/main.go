// cobra: the same four flags as lz4c through cobra, the fleet's shape.
package main

import (
	"os"

	"github.com/spf13/cobra"
)

func RootCmd() *cobra.Command {
	var d, v bool
	var i, o string
	cmd := &cobra.Command{
		Use:          "probe",
		Short:        "probe",
		Version:      "0.0.0",
		SilenceUsage: true,
		Args:         cobra.NoArgs,
		RunE:         func(*cobra.Command, []string) error { _, _, _, _ = d, v, i, o; return nil },
	}
	cmd.Flags().BoolVarP(&d, "decompress", "d", false, "Decompress (default is compress)")
	cmd.Flags().StringVarP(&i, "input", "i", "", "Input file (default: stdin)")
	cmd.Flags().StringVarP(&o, "output", "o", "", "Output file (default: stdout)")
	cmd.Flags().BoolVarP(&v, "verbose", "V", false, "Print byte counts")
	return cmd
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
