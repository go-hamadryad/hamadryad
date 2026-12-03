// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pflag

import (
	"fmt"
	"strings"
)

// getUnknownFlagsHandling returns the UnknownFlagsHandling value,
// considering deprecated ParseErrorsWhitelist and UnknownFlags field.
func (f *FlagSet) getUnknownFlagsHandling() UnknownFlagsHandling {
	if f.ParseErrorsAllowlist.UnknownFlagsHandling != ErrorOnUnknownFlag {
		return f.ParseErrorsAllowlist.UnknownFlagsHandling
	}
	if f.ParseErrorsAllowlist.UnknownFlags {
		return IgnoreUnknownFlag
	}
	if f.ParseErrorsWhitelist.UnknownFlagsHandling != ErrorOnUnknownFlag {
		return f.ParseErrorsWhitelist.UnknownFlagsHandling
	}
	if f.ParseErrorsWhitelist.UnknownFlags {
		return IgnoreUnknownFlag
	}
	return ErrorOnUnknownFlag
}

// fail returns err, after printing the usage unless errors are only returned.
func (f *FlagSet) fail(err error) error {
	if f.errorHandling != ContinueOnError {
		f.usage()
	}
	return err
}

// usage calls the Usage field of the flag set, or the default usage function;
// for CommandLine it calls the package-level Usage, as upstream does.
func (f *FlagSet) usage() {
	if f == CommandLine {
		Usage()
		return
	}
	if f.Usage == nil {
		defaultUsage(f)
		return
	}
	f.Usage()
}

// stripUnknownFlagValue drops the argument that follows an ignored unknown flag:
//
//	--unknown (args will be empty)
//	--unknown --next-flag ... (args will be --next-flag ...)
//	--unknown arg ... (args will be arg ...)
func stripUnknownFlagValue(args []string) []string {
	if len(args) == 0 {
		return args
	}
	first := args[0]
	if len(first) > 0 && first[0] == '-' {
		return args
	}
	if len(args) > 1 {
		return args[1:]
	}
	return nil
}

// unknownFlagError is used for internal unknown flag handling.
type unknownFlagError struct {
	// UnknownFlags is flags that are unknown and unprocessed.
	// It depends on the context whether this has a prefix like '-' or '--'.
	UnknownFlags string
}

func (e *unknownFlagError) Error() string {
	return fmt.Sprintf("unknown flag: %v", e.UnknownFlags)
}

type parseFunc func(flag *Flag, name, value string) error

func (f *FlagSet) parseLongArg(s string, args []string, fn parseFunc) (a []string, err error) {
	a = args
	name := s[2:]
	if len(name) == 0 || name[0] == '-' || name[0] == '=' {
		err = f.fail(&InvalidSyntaxError{specifiedFlag: s})
		return
	}

	name, val, hasValue := strings.Cut(name, "=")
	flag := f.lookup(string(f.normalizeFlagName(name)))

	if flag == nil {
		unknownFlagsHandling := f.getUnknownFlagsHandling()
		switch {
		case name == "help":
			f.usage()
			return a, ErrHelp
		case unknownFlagsHandling == IgnoreUnknownFlag:
			// --unknown=unknownval arg ...
			// we do not want to lose arg in this case
			if hasValue {
				return a, nil
			}
			return stripUnknownFlagValue(a), nil
		case unknownFlagsHandling == PassUnknownFlagToArgs:
			return a, &unknownFlagError{UnknownFlags: s}
		default:
			err = f.fail(&NotExistError{name: name, kind: kindUnknownFlag})
			return
		}
	}

	var value string
	if hasValue {
		// '--flag=arg'
		value = val
	} else if flag.NoOptDefVal != "" {
		// '--flag' (arg was optional)
		value = flag.NoOptDefVal
	} else if len(a) > 0 {
		// '--flag arg'
		value = a[0]
		a = a[1:]
	} else {
		// '--flag' (arg was required)
		err = f.fail(&ValueRequiredError{flag: flag, specifiedName: name})
		return
	}

	// Pass the name the user actually typed so a deprecation message reports
	// it rather than the canonical name a NormalizeFunc may have mapped it to.
	err = fn(flag, name, value)
	if err != nil {
		err = f.fail(err)
	}
	return
}

func (f *FlagSet) parseSingleShortArg(shorthands string, args []string, fn parseFunc) (outShorts string, outArgs []string, err error) {
	outArgs = args

	if isGotestShorthandFlag(shorthands) {
		return
	}

	outShorts = shorthands[1:]
	c := shorthands[0]

	flag := f.shorthand(c)
	if flag == nil {
		unknownFlagsHandling := f.getUnknownFlagsHandling()

		switch {
		case c == 'h':
			f.usage()
			err = ErrHelp
			return
		case unknownFlagsHandling == IgnoreUnknownFlag:
			// '-f=arg arg ...'
			// we do not want to lose arg in this case
			if len(shorthands) > 2 && shorthands[1] == '=' {
				outShorts = ""
				return
			}
			outArgs = stripUnknownFlagValue(outArgs)
			return
		case unknownFlagsHandling == PassUnknownFlagToArgs:
			// '-f=arg': pass all the argument
			if len(shorthands) > 2 && shorthands[1] == '=' {
				outShorts = ""
				err = &unknownFlagError{UnknownFlags: shorthands}
				return
			}
			// '-fgh': pass only the first switch
			err = &unknownFlagError{UnknownFlags: shorthands[0:1]}
			return
		default:
			err = f.fail(&NotExistError{
				name:                string(c),
				specifiedShorthands: shorthands,
				kind:                kindUnknownShorthand,
			})
			return
		}
	}

	var value string
	if len(shorthands) > 2 && shorthands[1] == '=' {
		// '-f=arg'
		value = shorthands[2:]
		outShorts = ""
	} else if flag.NoOptDefVal != "" {
		// '-f' (arg was optional)
		value = flag.NoOptDefVal
	} else if len(shorthands) > 1 {
		// '-farg'
		value = shorthands[1:]
		outShorts = ""
	} else if len(args) > 0 {
		// '-f arg'
		value = args[0]
		outArgs = args[1:]
	} else {
		// '-f' (arg was required)
		err = f.fail(&ValueRequiredError{
			flag:                flag,
			specifiedName:       string(c),
			specifiedShorthands: shorthands,
		})
		return
	}

	if flag.ShorthandDeprecated != "" {
		_, _ = fmt.Fprintf(f.Output(), "Flag shorthand -%s has been deprecated, %s\n", flag.Shorthand, flag.ShorthandDeprecated)
	}

	err = fn(flag, flag.Name, value)
	if err != nil {
		err = f.fail(err)
	}
	return
}

func (f *FlagSet) parseShortArg(s string, args []string, fn parseFunc) (a []string, err error) {
	a = args
	shorthands := s[1:]
	var errUnknownFlagAll *unknownFlagError

	// "shorthands" can be a series of shorthand letters of flags (e.g. "-vvv").
	for len(shorthands) > 0 {
		shorthands, a, err = f.parseSingleShortArg(shorthands, args, fn)
		if err != nil {
			errUnknownFlag, ok := err.(*unknownFlagError) //nolint:errorlint
			if !ok {
				return
			}
			// f.ParseErrorsAllowlist.UnknownFlagsHandling is PassUnknownFlagToArgs
			if errUnknownFlagAll == nil {
				errUnknownFlagAll = &unknownFlagError{UnknownFlags: "-"}
			}
			errUnknownFlagAll.UnknownFlags += errUnknownFlag.UnknownFlags
			err = nil
		}
	}
	if errUnknownFlagAll != nil {
		err = errUnknownFlagAll
	}
	return
}

func (f *FlagSet) parseArgs(args []string, fn parseFunc) (err error) {
	for len(args) > 0 {
		s := args[0]
		args = args[1:]
		if len(s) == 0 || s[0] != '-' || len(s) == 1 {
			if !f.interspersed {
				f.args = append(f.args, s)
				f.args = append(f.args, args...)
				return nil
			}
			f.args = append(f.args, s)
			continue
		}

		if s[1] == '-' {
			if len(s) == 2 { // "--" terminates the flags
				f.argsLenAtDash = len(f.args)
				f.args = append(f.args, args...)
				break
			}
			args, err = f.parseLongArg(s, args, fn)
		} else {
			args, err = f.parseShortArg(s, args, fn)
		}
		if err != nil {
			errUnknownFlag, ok := err.(*unknownFlagError) //nolint:errorlint
			if !ok {
				return
			}
			// f.ParseErrorsAllowlist.UnknownFlagsHandling is PassUnknownFlagToArgs
			f.args = append(f.args, errUnknownFlag.UnknownFlags)
			err = nil
		}
	}
	return
}

// handle applies the ErrorHandling policy to a parse error.
func (f *FlagSet) handle(err error) error {
	if err == nil {
		return nil
	}
	switch f.errorHandling {
	case ExitOnError:
		if err == ErrHelp { //nolint:errorlint
			osExit(0)
			return nil
		}
		_, _ = fmt.Fprintln(f.Output(), err)
		osExit(2)
		return nil
	case PanicOnError:
		panic(err)
	}
	return err
}

// Parse parses flag definitions from the argument list, which should not
// include the command name.  Must be called after all flags in the FlagSet
// are defined and before flags are accessed by the program.
// The return value will be ErrHelp if -help was set but not defined.
func (f *FlagSet) Parse(arguments []string) error {
	for _, goFlagSet := range f.addedGoFlagSets {
		_ = goFlagSet.Parse(nil)
	}
	f.parsed = true
	f.args = make([]string, 0, len(arguments))

	// An empty argv needs no early return: parseArgs loops over it zero times.
	set := func(_ *Flag, name, value string) error {
		return f.Set(name, value)
	}
	return f.handle(f.parseArgs(arguments, set))
}

// ParseAll parses flag definitions from the argument list, which should not
// include the command name. The arguments for fn are flag and value. Must be
// called after all flags in the FlagSet are defined and before flags are
// accessed by the program. The return value will be ErrHelp if -help was set
// but not defined.
func (f *FlagSet) ParseAll(arguments []string, fn func(flag *Flag, value string) error) error {
	f.parsed = true
	f.args = make([]string, 0, len(arguments))

	set := func(flag *Flag, _, value string) error {
		return fn(flag, value)
	}
	return f.handle(f.parseArgs(arguments, set))
}
