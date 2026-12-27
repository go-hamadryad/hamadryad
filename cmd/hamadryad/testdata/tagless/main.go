// A default-route CLI, built without tags by tagless_test.go after hamadryad gen.
package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/go-hamadryad/hamadryad/cobra"
)

func RootCmd() *cobra.Command {
	root := &cobra.Command{Use: "tool", Short: "a tool", Run: func(*cobra.Command, []string) {}}
	root.AddCommand(&cobra.Command{Use: "run", Short: "run it", Run: func(*cobra.Command, []string) {}})
	return root
}

// markTables registers a copy of the tables whose help says it came from them.
// The signatures are kept, so the text shows only where the tables are consulted.
func markTables() {
	p := cobra.RegisteredPrebuilt()
	if p == nil {
		fmt.Println("no tables registered")
		os.Exit(3)
	}
	marked := *p
	marked.Commands = slices.Clone(p.Commands)
	for i := range marked.Commands {
		marked.Commands[i].Help = "from the tables: " + marked.Commands[i].Path + "\n"
	}
	cobra.RegisterPrebuilt(&marked)
}

func main() {
	if os.Getenv("TAGLESS_PROBE") != "" {
		markTables()
	}
	if err := RootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
