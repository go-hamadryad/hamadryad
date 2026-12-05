// Command initenumflag links upstream cobra and enumflag with a 20-choice
// package-level map and prints the heap allocations performed before main.
package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/thediveo/enumflag/v2"
)

var ids = enumflag.EnumIdentifiers[int]{
	1: {"a1"}, 2: {"a2"}, 3: {"a3"}, 4: {"a4"}, 5: {"a5"}, 6: {"a6"}, 7: {"a7"}, 8: {"a8"}, 9: {"a9"}, 10: {"b0"},
	11: {"b1"}, 12: {"b2"}, 13: {"b3"}, 14: {"b4"}, 15: {"b5"}, 16: {"b6"}, 17: {"b7"}, 18: {"b8"}, 19: {"b9"}, 20: {"c0"},
}

var root = &cobra.Command{Use: "x"}

func main() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Println(m.Mallocs)
	_ = root
	if len(ids) != 20 {
		var v int
		_ = enumflag.New(&v, "t", ids, enumflag.EnumCaseSensitive)
	}
}
