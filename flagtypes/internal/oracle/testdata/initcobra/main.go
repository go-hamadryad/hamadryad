// Command initcobra links upstream cobra only and prints the heap allocations
// performed before main starts.
package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

var root = &cobra.Command{Use: "x"}

func main() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Println(m.Mallocs)
	_ = root
}
