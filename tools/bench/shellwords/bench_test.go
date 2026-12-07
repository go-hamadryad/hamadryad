// Benchmarks of shellwords.Split against google/shlex and mvdan.cc/sh/v3/shell.
// Run with: go test -bench . -benchmem -cpu 1
package bench

import (
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/shellwords"
	"github.com/google/shlex"
	"mvdan.cc/sh/v3/shell"
)

var inputs = map[string]string{
	"short":  `--exclude "Library/Application Support" -v a"b c"'d'`,
	"medium": strings.Repeat(`--opt "two words" 'single quoted' plain\ escaped `, 20),
	"long":   strings.Repeat(`word "quoted word" `, 50000),
}

var sink []string

func BenchmarkSplit(b *testing.B) {
	for name, in := range inputs {
		b.Run("hamadryad/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				sink, _ = shellwords.Split(in)
			}
		})
		b.Run("shlex/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				sink, _ = shlex.Split(in)
			}
		})
		b.Run("mvdan/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				sink, _ = shell.Fields(in, func(string) string { return "" })
			}
		})
	}
}
