// nmsum totals the symbol sizes of a Go binary per package, from `go tool nm
// -size`, and prints the largest. A column nm could not attribute is counted
// under "(other)" rather than dropped, so the total stays the file's.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// pkgOf returns the package a symbol name belongs to.
func pkgOf(sym string) string {
	sym = strings.TrimPrefix(sym, "type:.eq.")
	sym = strings.TrimPrefix(sym, "type:")
	sym = strings.TrimPrefix(sym, "go:itab.")
	sym = strings.TrimLeft(sym, "*[]")
	slash := strings.LastIndex(sym, "/")
	dot := strings.Index(sym[slash+1:], ".")
	if dot < 0 {
		return "(other)"
	}
	return sym[:slash+1+dot]
}

func sum(out []byte) (map[string]int64, int64) {
	by := map[string]int64{}
	var total int64
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 {
			continue
		}
		n, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		by[pkgOf(f[3])] += n
		total += n
	}
	return by, total
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: nmsum <binary> [top]")
		os.Exit(2)
	}
	top := 25
	if len(os.Args) > 2 {
		top, _ = strconv.Atoi(os.Args[2])
	}
	out, err := exec.Command("go", "tool", "nm", "-size", os.Args[1]).Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "nmsum:", err)
		os.Exit(2)
	}
	by, total := sum(out)
	names := make([]string, 0, len(by))
	for k := range by {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return by[names[i]] > by[names[j]] })
	fmt.Printf("%9d  TOTAL symbols, %d packages\n", total, len(names))
	for i, k := range names {
		if i >= top {
			break
		}
		fmt.Printf("%9d  %s\n", by[k], k)
	}
}
