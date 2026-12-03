package pflag

import (
	"fmt"
	"os"
	"time"

	"github.com/go-hamadryad/hamadryad/pflag/internal/goflaghook"
)

// CommandLine is the default set of command-line flags, parsed from os.Args.
//
// Upstream builds it with NewFlagSet(os.Args[0], ExitOnError) when the package
// is initialised, which allocates for every program that starts. Here the set
// is laid out by the linker (all its fields are constants) and only the name,
// which is not a constant, is stored by init: a program that never defines a
// flag on CommandLine pays no allocation for it.
var CommandLine = &FlagSet{
	errorHandling: ExitOnError,
	argsLenAtDash: -1,
	interspersed:  true,
	SortFlags:     true,
}

func init() {
	CommandLine.name = os.Args[0]
	goflaghook.AddParser = addGoParser // top-level functions: no allocation
	goflaghook.ScalarPointer = scalarPointer
}

// scalarPointer is goflaghook.ScalarPointer.
func scalarPointer(v any) (any, bool) {
	switch value := v.(type) {
	case *stringValue:
		return (*string)(value), true
	case *intValue:
		return (*int)(value), true
	case *int64Value:
		return (*int64)(value), true
	case *uintValue:
		return (*uint)(value), true
	case *uint64Value:
		return (*uint64)(value), true
	case *durationValue:
		return (*time.Duration)(value), true
	case *float64Value:
		return (*float64)(value), true
	}
	return nil, false
}

// addGoParser is goflaghook.AddParser: Parse of the *FlagSet fs parses p, a
// std *flag.FlagSet added by pflag/goflag, with no arguments.
func addGoParser(fs any, p goflaghook.Parser) {
	f := fs.(*FlagSet)
	f.addedGoFlagSets = append(f.addedGoFlagSets, p)
}

// NOTE: Usage is not just defaultUsage(CommandLine)
// because it serves (via godoc flag Usage) as the example
// for how to write your own usage function.

// Usage prints, to the set destination, a usage message documenting all defined
// command-line flags. The function is a variable that may be changed to point to a
// custom function. By default it prints a simple header and calls PrintDefaults; for
// details about the format of the output and how to control it, see the documentation
// for PrintDefaults.
var Usage = func() {
	_, _ = fmt.Fprintf(CommandLine.Output(), "Usage of %s:\n", os.Args[0])
	PrintDefaults()
}
