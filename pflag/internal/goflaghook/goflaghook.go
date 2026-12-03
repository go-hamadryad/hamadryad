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

// ScalarPointer is set by package pflag in its init. Given a pflag.Value, it
// returns a pointer to the value's storage when v is one of pflag's own string,
// int, int64, uint, uint64, duration or float64 values: a *string, *int,
// *int64, *uint, *uint64, *time.Duration or *float64 (upstream's CopyToGoFlagSet
// type-switches on those unexported types, which pflag/goflag cannot name). The
// compiler checks the switch inside pflag, so a rename cannot go unnoticed.
var ScalarPointer func(v any) (p any, ok bool)
