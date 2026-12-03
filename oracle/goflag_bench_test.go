package oracle

import (
	goflag "flag"
	"io"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	ourgo "github.com/go-hamadryad/hamadryad/pflag/goflag"
	upstream "github.com/spf13/pflag"
)

// BenchmarkCopyToGoFlagSet copies a set of 8 flags (7 of the types the copy
// reflects on, one custom) to a fresh std flag set, upstream against ours.
func BenchmarkCopyToGoFlagSet(b *testing.B) {
	up := upstream.NewFlagSet("u", upstream.ContinueOnError)
	up.String("s", "x", "u")
	up.Int("i", 1, "u")
	up.Int64("i64", 1, "u")
	up.Uint("u", 1, "u")
	up.Uint64("u64", 1, "u")
	up.Duration("d", time.Second, "u")
	up.Float64("f", 1, "u")
	up.Bool("b", true, "u")
	our := ours.NewFlagSet("o", ours.ContinueOnError)
	our.String("s", "x", "u")
	our.Int("i", 1, "u")
	our.Int64("i64", 1, "u")
	our.Uint("u", 1, "u")
	our.Uint64("u64", 1, "u")
	our.Duration("d", time.Second, "u")
	our.Float64("f", 1, "u")
	our.Bool("b", true, "u")
	b.Run("upstream", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			gs := goflag.NewFlagSet("g", goflag.ContinueOnError)
			gs.SetOutput(io.Discard)
			up.CopyToGoFlagSet(gs)
		}
	})
	b.Run("ours", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			gs := goflag.NewFlagSet("g", goflag.ContinueOnError)
			gs.SetOutput(io.Discard)
			ourgo.CopyToGoFlagSet(our, gs)
		}
	})
}
