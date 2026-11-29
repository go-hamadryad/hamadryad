// stdflag: the same four flags as lz4c, through the standard library.
package main

import (
	"flag"
	"os"
)

func main() {
	var d, v bool
	var i, o string
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.BoolVar(&d, "decompress", false, "Decompress (default is compress)")
	fs.StringVar(&i, "input", "", "Input file (default: stdin)")
	fs.StringVar(&o, "output", "", "Output file (default: stdout)")
	fs.BoolVar(&v, "verbose", false, "Print byte counts")
	ver := fs.Bool("version", false, "version")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *ver {
		os.Stdout.WriteString("probe 0.0.0\n")
	}
}
