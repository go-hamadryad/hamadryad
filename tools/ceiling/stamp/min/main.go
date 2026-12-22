// Command stamp-min is the replystamp-shaped command line written by hand on the
// standard library alone (see fwimg/min for the rules and the limits). Root flags
// stop at the first positional argument, as pflag's SetInterspersed(false) does;
// the only subcommand is why. The help func prints the long text on stderr.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

const long = "l"

const (
	kBool uint8 = iota
	kStr
	kInt
	kDur
)

type def struct {
	name string
	kind uint8
}

var rootDefs = [...]def{
	{"transcript", kStr},
	{"clock", kBool},
	{"hook", kBool},
	{"pretool", kBool},
	{"tolerance", kDur},
	{"max-blocks", kInt},
	{"help", kBool},
}

var whyDefs = [...]def{
	{"last", kInt},
	{"help", kBool},
}

func lookup(defs []def, name string) *def {
	for i := range defs {
		if defs[i].name == name {
			return &defs[i]
		}
	}
	return nil
}

// parse reads the flags at the head of args and returns the arguments after
// them. Only --help is reported; the other values are validated and dropped.
func parse(defs []def, args []string) (rest []string, help bool, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) < 2 || a[0] != '-' {
			return args[i:], help, nil
		}
		if a == "--" {
			return args[i+1:], help, nil
		}
		if a[1] != '-' {
			if a == "-h" {
				help = true
				continue
			}
			return nil, false, errors.New("unknown shorthand flag: '" + string(a[1]) + "' in " + a)
		}
		name, val, has := a[2:], "", false
		for k := 0; k < len(name); k++ {
			if name[k] == '=' {
				name, val, has = name[:k], name[k+1:], true
				break
			}
		}
		d := lookup(defs, name)
		if d == nil {
			return args[i+1:], false, errors.New("unknown flag: --" + name)
		}
		if d.kind == kBool {
			if !has {
				val = "true"
			}
			on, perr := strconv.ParseBool(val)
			if perr != nil {
				return nil, false, fmt.Errorf("invalid argument %q for \"--%s\" flag: must be true or false", val, d.name)
			}
			help = help || (on && d.name == "help")
			continue
		}
		if !has {
			if i+1 >= len(args) {
				return nil, false, errors.New("flag needs an argument: --" + d.name)
			}
			i++
			val = args[i]
		}
		switch d.kind {
		case kInt:
			if _, perr := strconv.ParseInt(val, 0, 0); perr != nil {
				return nil, false, fmt.Errorf("invalid argument %q for \"--%s\" flag: must be an integer", val, d.name)
			}
		case kDur:
			if _, perr := time.ParseDuration(val); perr != nil {
				return nil, false, fmt.Errorf("invalid argument %q for \"--%s\" flag: must be a duration like \"30s\" or \"5m\"", val, d.name)
			}
		}
	}
	return nil, help, nil
}

func run(args []string, stderr io.Writer) error {
	rest, help, err := parse(rootDefs[:], args)
	if err != nil {
		return err
	}
	if len(rest) > 0 && rest[0] == "why" {
		rest, help, err = parse(whyDefs[:], rest[1:])
		if err != nil {
			return err
		}
		if help {
			return errors.New("help of a subcommand is not implemented in the minimal variant")
		}
		if len(rest) > 0 {
			return fmt.Errorf("unknown command %q for \"replystamp why\"", rest[0])
		}
		return nil
	}
	if help {
		_, err = io.WriteString(stderr, long+"\n")
	}
	return err
}

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "replystamp: %v\n", err)
		os.Exit(1)
	}
}
