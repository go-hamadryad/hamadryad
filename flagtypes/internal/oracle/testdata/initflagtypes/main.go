// Command initflagtypes links flagtypes with a 20-choice package-level table
// and prints the heap allocations performed before main starts.
package main

import (
	"fmt"
	"runtime"

	"github.com/go-hamadryad/hamadryad/flagtypes"
)

var table = []flagtypes.Choice[int]{
	{Value: 1, Names: []string{"a1"}, Help: "h"}, {Value: 2, Names: []string{"a2"}, Help: "h"},
	{Value: 3, Names: []string{"a3"}, Help: "h"}, {Value: 4, Names: []string{"a4"}, Help: "h"},
	{Value: 5, Names: []string{"a5"}, Help: "h"}, {Value: 6, Names: []string{"a6"}, Help: "h"},
	{Value: 7, Names: []string{"a7"}, Help: "h"}, {Value: 8, Names: []string{"a8"}, Help: "h"},
	{Value: 9, Names: []string{"a9"}, Help: "h"}, {Value: 10, Names: []string{"b0"}, Help: "h"},
	{Value: 11, Names: []string{"b1"}, Help: "h"}, {Value: 12, Names: []string{"b2"}, Help: "h"},
	{Value: 13, Names: []string{"b3"}, Help: "h"}, {Value: 14, Names: []string{"b4"}, Help: "h"},
	{Value: 15, Names: []string{"b5"}, Help: "h"}, {Value: 16, Names: []string{"b6"}, Help: "h"},
	{Value: 17, Names: []string{"b7"}, Help: "h"}, {Value: 18, Names: []string{"b8"}, Help: "h"},
	{Value: 19, Names: []string{"b9"}, Help: "h"}, {Value: 20, Names: []string{"c0"}, Help: "h"},
}

func main() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Println(m.Mallocs)
	if len(table) != 20 { // keep the table (and the import) live
		var v int
		_ = flagtypes.NewEnum(&v, 1, table, "", 0)
	}
}
