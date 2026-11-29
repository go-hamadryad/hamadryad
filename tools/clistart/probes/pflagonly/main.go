// pflagonly: the same four flags through spf13/pflag, without cobra.
package main

import (
	"os"

	"github.com/spf13/pflag"
)

func main() {
	var d, v bool
	var i, o string
	fs := pflag.NewFlagSet("probe", pflag.ContinueOnError)
	fs.BoolVarP(&d, "decompress", "d", false, "Decompress (default is compress)")
	fs.StringVarP(&i, "input", "i", "", "Input file (default: stdin)")
	fs.StringVarP(&o, "output", "o", "", "Output file (default: stdout)")
	fs.BoolVarP(&v, "verbose", "v", false, "Print byte counts")
	ver := fs.Bool("version", false, "version")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *ver {
		os.Stdout.WriteString("probe 0.0.0\n")
	}
}
