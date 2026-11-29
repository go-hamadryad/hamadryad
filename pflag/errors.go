// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// The error types and their messages follow spf13/pflag v1.1.0 errors.go
// (BSD-3, see LICENSE in this directory): programs match on the text.

package pflag

import "fmt"

type notExistKind int

const (
	// kindNotExist is a lookup (Get*, Mark*) of a name nobody defined.
	kindNotExist notExistKind = iota
	// kindNoSuchFlag is FlagSet.Set / SetAnnotation of an undefined name.
	kindNoSuchFlag
	// kindUnknownFlag is a --long flag met while parsing.
	kindUnknownFlag
	// kindUnknownShorthand is a -s flag met while parsing.
	kindUnknownShorthand
)

// NotExistError is returned when a flag that does not exist is named.
type NotExistError struct {
	name                string
	specifiedShorthands string
	kind                notExistKind
}

// Error implements error.
func (e *NotExistError) Error() string {
	switch e.kind {
	case kindNotExist:
		return fmt.Sprintf("flag %q does not exist", e.name)
	case kindNoSuchFlag:
		return fmt.Sprintf("no such flag -%v", e.name)
	case kindUnknownFlag:
		return fmt.Sprintf("unknown flag: --%s", e.name)
	default:
		return fmt.Sprintf("unknown shorthand flag: %q in -%s", rune(e.name[0]), e.specifiedShorthands)
	}
}

// GetSpecifiedName returns the flag name (without dashes) as it was given.
func (e *NotExistError) GetSpecifiedName() string { return e.name }

// GetSpecifiedShortnames returns the shorthand group the flag appeared in, or
// "" when it was not in one.
func (e *NotExistError) GetSpecifiedShortnames() string { return e.specifiedShorthands }

// ValueRequiredError is returned when a flag needs an argument and has none.
type ValueRequiredError struct {
	flag                *Flag
	specifiedName       string
	specifiedShorthands string
}

// Error implements error.
func (e *ValueRequiredError) Error() string {
	if len(e.specifiedShorthands) > 0 {
		return fmt.Sprintf("flag needs an argument: %q in -%s", rune(e.specifiedName[0]), e.specifiedShorthands)
	}
	return fmt.Sprintf("flag needs an argument: --%s", e.specifiedName)
}

// GetFlag returns the flag for which the error occurred.
func (e *ValueRequiredError) GetFlag() *Flag { return e.flag }

// GetSpecifiedName returns the flag name (without dashes) as it was given.
func (e *ValueRequiredError) GetSpecifiedName() string { return e.specifiedName }

// GetSpecifiedShortnames returns the shorthand group the flag appeared in, or
// "" when it was not in one.
func (e *ValueRequiredError) GetSpecifiedShortnames() string { return e.specifiedShorthands }

// InvalidValueError is returned when a flag's Value refuses its argument.
type InvalidValueError struct {
	flag  *Flag
	value string
	cause error
}

// Error implements error.
func (e *InvalidValueError) Error() string {
	flag := e.flag
	var flagName string
	if flag.Shorthand != "" && flag.ShorthandDeprecated == "" {
		flagName = fmt.Sprintf("-%s, --%s", flag.Shorthand, flag.Name)
	} else {
		flagName = fmt.Sprintf("--%s", flag.Name)
	}
	return fmt.Sprintf("invalid argument %q for %q flag: %v", e.value, flagName, e.cause)
}

// Unwrap implements errors.Unwrap.
func (e *InvalidValueError) Unwrap() error { return e.cause }

// GetFlag returns the flag for which the error occurred.
func (e *InvalidValueError) GetFlag() *Flag { return e.flag }

// GetValue returns the invalid value that was provided.
func (e *InvalidValueError) GetValue() string { return e.value }

// InvalidSyntaxError is returned for a malformed flag such as "---x" or "--=".
type InvalidSyntaxError struct {
	specifiedFlag string
}

// Error implements error.
func (e *InvalidSyntaxError) Error() string {
	return fmt.Sprintf("bad flag syntax: %s", e.specifiedFlag)
}

// GetSpecifiedFlag returns the flag, with its dashes, as it was given.
func (e *InvalidSyntaxError) GetSpecifiedFlag() string { return e.specifiedFlag }
