// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package goflag bridges pflag and the standard library's flag package, after
// spf13/pflag v1.1.0 golangflag.go.
//
// It is a separate package so that pflag, and cobra on top of it, do not
// import the std flag package: a binary that imports flag pays for its
// initialisation (2 allocations and some 53 KB) before main, whether or not it
// uses it. A program that wants the bridge imports this package.
//
// The one difference from upstream is the shape of the calls: upstream's
// methods of *pflag.FlagSet are functions here that take the *pflag.FlagSet
// as their first argument, because a package cannot add methods to a type of
// another. So f.AddGoFlagSet(s) becomes goflag.AddGoFlagSet(f, s), and
// pflag.PFlagFromGoFlag and pflag.ParseSkippedFlags become goflag.PFlagFromGoFlag
// and goflag.ParseSkippedFlags. Behaviour is otherwise the same.
package goflag

import (
	"flag"
	"reflect"
	"strings"
	"time"

	"github.com/go-hamadryad/hamadryad/pflag"
)

// go test flags prefixes
func isGotestFlag(flag string) bool {
	return strings.HasPrefix(flag, "-test.")
}

// flagValueWrapper implements pflag.Value around a flag.Value.  The main
// difference here is the addition of the Type method that returns a string
// name of the type.  As this is generally unknown, we approximate that with
// reflection.
type flagValueWrapper struct {
	inner    flag.Value
	flagType string
}

// We are just copying the boolFlag interface out of goflag as that is what
// they use to decide if a flag should get "true" when no arg is given.
type goBoolFlag interface {
	flag.Value
	IsBoolFlag() bool
}

func wrapFlagValue(v flag.Value) pflag.Value {
	// If the flag.Value happens to also be a pflag.Value, just use it directly.
	if pv, ok := v.(pflag.Value); ok {
		return pv
	}

	pv := &flagValueWrapper{
		inner: v,
	}

	t := reflect.TypeOf(v)
	if t.Kind() == reflect.Interface || t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	pv.flagType = strings.TrimSuffix(t.Name(), "Value")
	return pv
}

func (v *flagValueWrapper) String() string {
	return v.inner.String()
}

func (v *flagValueWrapper) Set(s string) error {
	return v.inner.Set(s)
}

func (v *flagValueWrapper) Type() string {
	return v.flagType
}

// PFlagFromGoFlag will return a *pflag.Flag given a *flag.Flag
// If the *flag.Flag.Name was a single character (ex: `v`) it will be accessiblei
// with both `-v` and `--v` in flags. If the golang flag was more than a single
// character (ex: `verbose`) it will only be accessible via `--verbose`
func PFlagFromGoFlag(goflag *flag.Flag) *pflag.Flag {
	// Remember the default value as a string; it won't change.
	f := &pflag.Flag{
		Name:  goflag.Name,
		Usage: goflag.Usage,
		Value: wrapFlagValue(goflag.Value),
		// Looks like golang flags don't set DefValue correctly  :-(
		// DefValue: goflag.DefValue,
		DefValue: goflag.Value.String(),
	}
	// Ex: if the golang flag was -v, allow both -v and --v to work
	if len(f.Name) == 1 {
		f.Shorthand = f.Name
	}
	if fv, ok := goflag.Value.(goBoolFlag); ok && fv.IsBoolFlag() {
		f.NoOptDefVal = "true"
	}
	return f
}

// AddGoFlag will add the given *flag.Flag to the pflag.FlagSet
func AddGoFlag(f *pflag.FlagSet, goflag *flag.Flag) {
	if f.Lookup(goflag.Name) != nil {
		return
	}
	newflag := PFlagFromGoFlag(goflag)
	f.AddFlag(newflag)
}

// AddGoFlagSet will add the given *flag.FlagSet to the pflag.FlagSet. Parse
// of f then parses newSet with no arguments, as upstream does.
func AddGoFlagSet(f *pflag.FlagSet, newSet *flag.FlagSet) {
	if newSet == nil {
		return
	}
	newSet.VisitAll(func(goflag *flag.Flag) {
		AddGoFlag(f, goflag)
	})
	f.AddGoParser(newSet)
}

// own returns v as a *T when it is the pflag package's own value type of that
// name (upstream type-switches on those unexported types, which another
// package cannot name; their underlying type is T).
func own[T any](v pflag.Value, name string) (*T, bool) {
	t := reflect.TypeOf(v)
	if t == nil || t.Kind() != reflect.Pointer {
		return nil, false
	}
	if e := t.Elem(); e.PkgPath() != reflect.TypeOf(pflag.Flag{}).PkgPath() || e.Name() != name {
		return nil, false
	}
	p, ok := reflect.ValueOf(v).Convert(reflect.TypeOf((*T)(nil))).Interface().(*T)
	return p, ok
}

// CopyToGoFlagSet will add all current flags to the given Go flag set.
// Deprecation remarks get copied into the usage description.
// Whenever possible, a flag gets added for which Go flags shows
// a proper type in the help message.
func CopyToGoFlagSet(f *pflag.FlagSet, newSet *flag.FlagSet) {
	f.VisitAll(func(fl *pflag.Flag) {
		usage := fl.Usage
		if fl.Deprecated != "" {
			usage += " (DEPRECATED: " + fl.Deprecated + ")"
		}

		if p, ok := own[string](fl.Value, "stringValue"); ok {
			newSet.StringVar(p, fl.Name, *p, usage)
		} else if p, ok := own[int](fl.Value, "intValue"); ok {
			newSet.IntVar(p, fl.Name, *p, usage)
		} else if p, ok := own[int64](fl.Value, "int64Value"); ok {
			newSet.Int64Var(p, fl.Name, *p, usage)
		} else if p, ok := own[uint](fl.Value, "uintValue"); ok {
			newSet.UintVar(p, fl.Name, *p, usage)
		} else if p, ok := own[uint64](fl.Value, "uint64Value"); ok {
			newSet.Uint64Var(p, fl.Name, *p, usage)
		} else if p, ok := own[time.Duration](fl.Value, "durationValue"); ok {
			newSet.DurationVar(p, fl.Name, *p, usage)
		} else if p, ok := own[float64](fl.Value, "float64Value"); ok {
			newSet.Float64Var(p, fl.Name, *p, usage)
		} else {
			newSet.Var(fl.Value, fl.Name, usage)
		}
	})
}

// ParseSkippedFlags explicitly Parses go test flags (i.e. the one starting with '-test.') with goflag.Parse(),
// since by default those are skipped by pflag.Parse().
// Typical usage example: `ParseGoTestFlags(os.Args[1:], goflag.CommandLine)`
func ParseSkippedFlags(osArgs []string, goFlagSet *flag.FlagSet) error {
	var skippedFlags []string
	for _, f := range osArgs {
		if isGotestFlag(f) {
			skippedFlags = append(skippedFlags, f)
		}
	}
	return goFlagSet.Parse(skippedFlags)
}
