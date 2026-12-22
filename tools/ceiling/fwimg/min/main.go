// Command fwimg-min is the fwimg command line written by hand on the standard
// library alone: a static table of flags per command, one parser loop, the
// --help text embedded as a string, no reflection, no command tree built at run
// time. It is the lower bound of the ceiling measurement (design/ceiling.md),
// not a product: it discards the values it validates, it has no completion
// command and no help for the subcommands. For the paths that are measured
// (--version, --help, info x) and for the errors listed in main_test.go its
// output is the one of fwimg/up byte for byte (TestEquivalence).
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

//go:embed help.txt
var rootHelp string

const (
	kBool uint8 = iota
	kStr
	kInt
	kUint
	kUint8
)

type def struct {
	name  string
	short byte
	kind  uint8
}

var rootDefs = [...]def{
	{"version", 0, kBool},
	{"output", 'o', kStr},
	{"input-target", 'I', kStr},
	{"base", 0, kStr},
	{"output-target", 'O', kStr},
	{"fit-hash", 0, kStr},
	{"fit-external", 0, kBool},
	{"fit-align", 0, kStr},
	{"fit-position", 0, kStr},
	{"fit-add", 0, kStr},
	{"use-vaddr", 0, kBool},
	{"pad", 0, kStr},
	{"max-size", 0, kStr},
	{"load", 0, kStr},
	{"entry", 0, kStr},
	{"name", 0, kStr},
	{"uimage-arch", 0, kStr},
	{"uimage-os", 0, kUint8},
	{"uimage-type", 0, kUint8},
	{"set-start", 0, kStr},
	{"gap-fill", 0, kStr},
	{"pad-to", 0, kStr},
	{"change-start", 0, kStr},
	{"change-addresses", 0, kStr},
	{"adjust-vma", 0, kStr},
	{"only-section", 'j', kStr},
	{"remove-section", 'R', kStr},
	{"crlf", 0, kBool},
	{"ihex-mode", 0, kStr},
	{"srec-addr-len", 0, kStr},
	{"srec-count", 0, kBool},
	{"region", 0, kStr},
	{"gap-warn", 0, kUint},
	{"no-verify", 0, kBool},
	{"time", 0, kStr},
	{"manifest", 0, kStr},
	{"uimage-comp", 0, kStr},
	{"uf2-family", 0, kStr},
	{"verilog-data-width", 0, kInt},
	{"verilog-endian", 0, kStr},
	{"help", 'h', kBool},
}

var infoDefs = [...]def{
	{"input-target", 'I', kStr},
	{"verilog-data-width", 0, kInt},
	{"verilog-endian", 0, kStr},
	{"base", 0, kStr},
	{"use-vaddr", 0, kBool},
	{"max-size", 0, kStr},
	{"json", 0, kBool},
	{"help", 'h', kBool},
}

var verifyDefs = [...]def{
	{"input-target", 'I', kStr},
	{"verilog-data-width", 0, kInt},
	{"verilog-endian", 0, kStr},
	{"base", 0, kStr},
	{"use-vaddr", 0, kBool},
	{"max-size", 0, kStr},
	{"manifest", 0, kStr},
	{"require-hash", 0, kBool},
	{"allow-signatures", 0, kBool},
	{"help", 'h', kBool},
}

func lookupLong(defs []def, name string) *def {
	for i := range defs {
		if defs[i].name == name {
			return &defs[i]
		}
	}
	return nil
}

func lookupShort(defs []def, c byte) *def {
	for i := range defs {
		if defs[i].short == c {
			return &defs[i]
		}
	}
	return nil
}

// check validates a value the way pflag v1.1.0 words its refusals.
func check(d *def, val string) error {
	var err error
	var why string
	switch d.kind {
	case kBool:
		_, err = strconv.ParseBool(val)
		why = "must be true or false"
	case kInt:
		_, err = strconv.ParseInt(val, 0, 0)
		why = "must be an integer"
	case kUint:
		_, err = strconv.ParseUint(val, 0, 0)
		why = "must be a non-negative integer"
	case kUint8:
		_, err = strconv.ParseUint(val, 0, 8)
		why = "must be a non-negative integer"
	}
	if err != nil {
		return fmt.Errorf("invalid argument %q for %s flag: %s", val, label(d), why)
	}
	return nil
}

func label(d *def) string {
	if d.short != 0 {
		return `"-` + string(d.short) + ", --" + d.name + `"`
	}
	return `"--` + d.name + `"`
}

// parse reads args against defs, interspersed like pflag's default. It returns
// the positional arguments and whether --version or --help was given.
func parse(defs []def, args []string) (pos []string, version, help bool, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if len(a) < 2 || a[0] != '-' {
			pos = append(pos, a)
			continue
		}
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			return
		}
		var d *def
		var val string
		var has bool
		if a[1] == '-' {
			name := a[2:]
			if k := strings.IndexByte(name, '='); k >= 0 {
				name, val, has = name[:k], name[k+1:], true
			}
			if d = lookupLong(defs, name); d == nil {
				return nil, false, false, errors.New("unknown flag: --" + name)
			}
			if d.kind == kBool {
				if !has {
					val = "true"
				}
			} else if !has {
				if i+1 >= len(args) {
					return nil, false, false, errors.New("flag needs an argument: --" + d.name)
				}
				i++
				val = args[i]
			}
			if err = check(d, val); err != nil {
				return nil, false, false, err
			}
			if on, _ := strconv.ParseBool(val); d.kind == kBool && on {
				version = version || d.name == "version"
				help = help || d.name == "help"
			}
			continue
		}
		// a cluster of shorthands: -vo file, -ofile, -o=file
		for j := 1; j < len(a); j++ {
			if d = lookupShort(defs, a[j]); d == nil {
				return nil, false, false, errors.New("unknown shorthand flag: '" + string(a[j]) + "' in -" + a[j:])
			}
			if d.kind == kBool {
				help = help || d.name == "help"
				continue
			}
			switch {
			case j+1 < len(a):
				val = a[j+1:]
				if val[0] == '=' {
					val = val[1:]
				}
			case i+1 < len(args):
				i++
				val = args[i]
			default:
				return nil, false, false, errors.New("flag needs an argument: '" + string(a[j]) + "' in -" + string(a[j]))
			}
			// no shorthand flag has a validated kind (they are all string
			// flags besides -h), so there is nothing to check here.
			_ = val
			break
		}
	}
	return
}

// find returns the subcommand the arguments name (the first argument that is
// not a flag nor the value of a root flag) and the arguments without it.
func find(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return "", args
		case len(a) < 2 || a[0] != '-':
			if a == "info" || a == "verify" || a == "help" {
				rest := make([]string, 0, len(args)-1)
				rest = append(rest, args[:i]...)
				return a, append(rest, args[i+1:]...)
			}
			return "", args
		case a[1] == '-':
			if d := lookupLong(rootDefs[:], a[2:]); d != nil && d.kind != kBool {
				i++
			}
		case len(a) == 2:
			if d := lookupShort(rootDefs[:], a[1]); d != nil && d.kind != kBool {
				i++
			}
		}
	}
	return "", args
}

func exactOne(pos []string) error {
	if len(pos) != 1 {
		return fmt.Errorf("accepts 1 arg(s), received %d", len(pos))
	}
	return nil
}

func run(args []string, stdout io.Writer) error {
	sub, args := find(args)
	switch sub {
	case "help":
		_, err := io.WriteString(stdout, rootHelp)
		return err
	case "info", "verify":
		defs := infoDefs[:]
		if sub == "verify" {
			defs = verifyDefs[:]
		}
		pos, _, help, err := parse(defs, args)
		if err != nil {
			return err
		}
		if help {
			return errors.New("help of a subcommand is not implemented in the minimal variant")
		}
		return exactOne(pos)
	}
	pos, version, help, err := parse(rootDefs[:], args)
	if err != nil {
		return err
	}
	if help {
		_, err = io.WriteString(stdout, rootHelp)
		return err
	}
	if version {
		_, err = io.WriteString(stdout, "fwimg dev\n")
		return err
	}
	return exactOne(pos)
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "fwimg: %v\n", err)
		os.Exit(1)
	}
}
