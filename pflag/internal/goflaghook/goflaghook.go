// Package goflaghook is the private route by which pflag/goflag registers a
// std *flag.FlagSet with a *pflag.FlagSet, so that Parse of the latter parses
// it (upstream flag.go:1294-1299), without pflag importing the std flag
// package and without an exported method that upstream does not have.
package goflaghook

// Parser is what a *flag.FlagSet offers and Parse needs.
type Parser interface{ Parse([]string) error }

// AddParser appends p to the parsers that Parse of fs, a *pflag.FlagSet,
// runs first with no arguments. package pflag sets it in its init.
var AddParser func(fs any, p Parser)

// Pointer is implemented by pflag's own string, int, int64, uint, uint64,
// duration and float64 values (method GoFlagPointer, pflag/goflagptr.go): it
// returns a *string, *int, *int64, *uint, *uint64, *time.Duration or *float64
// to the value's storage. Only pflag/goflag calls it, through this interface,
// so the linker drops the methods from a program that does not link goflag.
type Pointer interface{ GoFlagPointer() any }
