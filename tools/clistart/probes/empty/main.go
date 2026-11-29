// empty: the Go runtime and one write, the floor every CLI stands on.
package main

import "os"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		os.Stdout.WriteString("probe 0.0.0\n")
	}
}
