// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pflag is a substitute for spf13/pflag v1.1.0: the same exported
// names and behaviour (POSIX/GNU-style --flags, shorthands, interspersed
// arguments), rewritten for start-up cost. It follows flag.go, errors.go and
// the typed value files of that release; the module's oracle/ tests run the
// same argument lists through both and compare.
//
// The CommandLine set, its package-level functions (commandline.go and the
// generated commandline_gen.go) are in, as upstream has them. The std flag
// bridge is not in this package, which does not import std flag (every binary
// would pay for its initialisation): it is package pflag/goflag.
package pflag

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrHelp is the error returned if the flag -help is invoked but no such flag is defined.
var ErrHelp = errors.New("pflag: help requested")

// osExit is replaced by tests: ExitOnError calls it.
var osExit = os.Exit

// ErrorHandling defines how to handle flag parsing errors.
type ErrorHandling int

const (
	// ContinueOnError will return an err from Parse() if an error is found
	ContinueOnError ErrorHandling = iota
	// ExitOnError will call os.Exit(2) if an error is found when parsing
	ExitOnError
	// PanicOnError will panic() if an error is found when parsing flags
	PanicOnError
)

// UnknownFlagsHandling decides how to handle unknown flags
type UnknownFlagsHandling int

const (
	// ErrorOnUnknownFlag will return an error if an unknown flag is found
	ErrorOnUnknownFlag UnknownFlagsHandling = iota
	// IgnoreUnknownFlag will ignore unknown flags and continue parsing rest of the flags
	IgnoreUnknownFlag
	// PassUnknownFlagToArgs will treat unknown flags as non-flag arguments.
	// Combined shorthand flags mixed with known ones and unknown ones results
	// combined flags only with unknown ones.
	// E.g. -fghi results -gh if only `f` and `i` are known.
	PassUnknownFlagToArgs
)

// ParseErrorsAllowlist defines the parsing errors that can be ignored
type ParseErrorsAllowlist struct {
	// UnknownFlags will ignore unknown flags errors and continue parsing rest of the flags
	// Deprecated: Use UnknownFlagsHandling instead
	UnknownFlags bool

	// UnknownFlagsHandling decides how to handle unknown flags. Defaults to ErrorOnUnknownFlag.
	UnknownFlagsHandling UnknownFlagsHandling
}

// ParseErrorsWhitelist defines the parsing errors that can be ignored.
//
// Deprecated: use [ParseErrorsAllowlist] instead.
type ParseErrorsWhitelist = ParseErrorsAllowlist

// NormalizedName is a flag name that has been normalized according to rules
// for the FlagSet (e.g. making '-' and '_' equivalent).
type NormalizedName string

// indexThreshold is the number of flags above which Lookup builds a map; at
// or below it a scan of the flags is faster than hashing and allocates nothing.
const indexThreshold = 8

// A FlagSet represents a set of defined flags.
type FlagSet struct {
	// Usage is the function called when an error occurs while parsing flags.
	// The field is a function (not a method) that may be changed to point to
	// a custom error handler.
	Usage func()

	// SortFlags is used to indicate, if user wants to have sorted flags in
	// help/usage messages.
	SortFlags bool

	// ParseErrorsAllowlist is used to configure an allowlist of errors
	ParseErrorsAllowlist ParseErrorsAllowlist

	// ParseErrorsWhitelist is used to configure an allowlist of errors.
	//
	// Deprecated: use [FlagSet.ParseErrorsAllowlist] instead.
	ParseErrorsWhitelist ParseErrorsAllowlist

	name          string
	parsed        bool
	planTried     bool             // usePlan has run
	formal        []entry          // definition order
	index         map[string]*Flag // by registered name; while nil, the names of formal are distinct
	sortedFormal  []*entry         // nil when stale
	actual        []entry          // set order, each flag once
	sortedActual  []*entry         // nil when stale
	args          []string         // arguments after flags
	argsLenAtDash int              // len(args) when a '--' was located when parsing, or -1 if no --
	errorHandling ErrorHandling
	output        io.Writer // nil means stderr; use Output() accessor
	interspersed  bool      // allow interspersed option/non-option args

	normalizeNameFunc func(f *FlagSet, name string) NormalizedName

	addedGoFlagSets []interface{ Parse([]string) error } // Parse parses each with no arguments
}

// An entry is a flag under the name one set registered it with: Name hides
// Flag.Name. The two are kept apart because sets share flags (AddFlagSet): a
// set that normalizes names renames the flag, and the others still know it by
// theirs.
type entry struct {
	Name string
	*Flag
}

// A Flag represents the state of a flag.
type Flag struct {
	Name                string              // name as it appears on command line
	Shorthand           string              // one-letter abbreviated flag
	Usage               string              // help message
	Value               Value               // value as set
	DefValue            string              // default value (as text); for usage message
	Changed             bool                // If the user set the value (or if left to default)
	NoOptDefVal         string              // default value (as text); if the flag is on the command line without any options
	Deprecated          string              // If this flag is deprecated, this string is the new or now thing to use
	Hidden              bool                // used by cobra.Command to allow flags to be hidden from help/usage text
	ShorthandDeprecated string              // If the shorthand of this flag is deprecated, this string is the new or now thing to use
	Annotations         map[string][]string // used by cobra.Command bash autocomple code

	// The default as the definer received it, typed and not yet formatted
	// (defKind != defNone). Every path that hands the Flag to a caller, or
	// that lets the Value change, goes through resolveDefault first. It is
	// kept apart from the variable the Value points to, which a caller may
	// write, or share between flags, before the text is first read.
	defKind uint8
	defBits uint64 // signed and unsigned integers, bool, durations, floats
	defStr  string // string flags
}

// Default kinds: how defBits/defStr are turned into DefValue text.
const (
	defNone uint8 = iota
	defString
	defBool
	defSigned
	defUnsigned
	defFloat32
	defFloat64
	defDuration
)

// captureDefault records the default of a scalar Value (the variable holds it
// at the moment of definition, as upstream formats it then). Any other Value,
// whose String can depend on state this package cannot see, is formatted now.
func (flag *Flag) captureDefault() {
	switch v := flag.Value.(type) {
	case *stringValue:
		flag.defKind, flag.defStr = defString, string(*v)
	case *boolValue:
		flag.defKind = defBool
		if *v {
			flag.defBits = 1
		}
	case *intValue:
		flag.defKind, flag.defBits = defSigned, uint64(*v)
	case *countValue:
		flag.defKind, flag.defBits = defSigned, uint64(*v)
	case *int8Value:
		flag.defKind, flag.defBits = defSigned, uint64(*v)
	case *int16Value:
		flag.defKind, flag.defBits = defSigned, uint64(*v)
	case *int32Value:
		flag.defKind, flag.defBits = defSigned, uint64(*v)
	case *int64Value:
		flag.defKind, flag.defBits = defSigned, uint64(*v)
	case *uintValue:
		flag.defKind, flag.defBits = defUnsigned, uint64(*v)
	case *uint8Value:
		flag.defKind, flag.defBits = defUnsigned, uint64(*v)
	case *uint16Value:
		flag.defKind, flag.defBits = defUnsigned, uint64(*v)
	case *uint32Value:
		flag.defKind, flag.defBits = defUnsigned, uint64(*v)
	case *uint64Value:
		flag.defKind, flag.defBits = defUnsigned, uint64(*v)
	case *float32Value:
		flag.defKind, flag.defBits = defFloat32, math.Float64bits(float64(*v))
	case *float64Value:
		flag.defKind, flag.defBits = defFloat64, math.Float64bits(float64(*v))
	case *durationValue:
		flag.defKind, flag.defBits = defDuration, uint64(*v)
	default:
		flag.DefValue = flag.Value.String()
	}
}

// resolveDefault formats DefValue from the captured default, once.
func (flag *Flag) resolveDefault() *Flag {
	switch flag.defKind {
	case defNone:
		return flag
	case defString:
		flag.DefValue = flag.defStr
	case defBool:
		flag.DefValue = strconv.FormatBool(flag.defBits != 0)
	case defSigned:
		flag.DefValue = strconv.FormatInt(int64(flag.defBits), 10)
	case defUnsigned:
		flag.DefValue = strconv.FormatUint(flag.defBits, 10)
	case defFloat32:
		flag.DefValue = strconv.FormatFloat(math.Float64frombits(flag.defBits), 'g', -1, 32)
	case defFloat64:
		flag.DefValue = strconv.FormatFloat(math.Float64frombits(flag.defBits), 'g', -1, 64)
	case defDuration:
		flag.DefValue = time.Duration(flag.defBits).String()
	}
	flag.defKind, flag.defBits, flag.defStr = defNone, 0, ""
	return flag
}

// Value is the interface to the dynamic value stored in a flag.
// (The default value is represented as a string.)
type Value interface {
	String() string
	Set(string) error
	Type() string
}

// SliceValue is a secondary interface to all flags which hold a list
// of values.  This allows full control over the value of list flags,
// and avoids complicated marshalling and unmarshalling to csv.
type SliceValue interface {
	// Append adds the specified value to the end of the flag value list.
	Append(string) error
	// Replace will fully overwrite any data currently in the flag value list.
	Replace([]string) error
	// GetSlice returns the flag value list as an array of strings.
	GetSlice() []string
}

// sortByName orders entries by registered name. It sorts pointers because every
// pointer type shares one compiled copy of the sort.
func sortByName(entries []*entry) {
	slices.SortFunc(entries, func(a, b *entry) int { return strings.Compare(a.Name, b.Name) })
}

// NewFlagSet returns a new, empty flag set with the specified name,
// error handling property and SortFlags set to true.
func NewFlagSet(name string, errorHandling ErrorHandling) *FlagSet {
	return &FlagSet{
		name:          name,
		errorHandling: errorHandling,
		argsLenAtDash: -1,
		interspersed:  true,
		SortFlags:     true,
	}
}

// Init sets the name and error handling property for a flag set.
// By default, the zero FlagSet uses an empty name and the
// ContinueOnError error handling policy.
func (f *FlagSet) Init(name string, errorHandling ErrorHandling) {
	f.name = name
	f.errorHandling = errorHandling
	f.argsLenAtDash = -1
}

// SetInterspersed sets whether to support interspersed option/non-option arguments.
func (f *FlagSet) SetInterspersed(interspersed bool) {
	f.interspersed = interspersed
}

// Name returns the name of the flag set.
func (f *FlagSet) Name() string { return f.name }

// Output returns the destination for usage and error messages. os.Stderr is returned if
// output was not set or was set to nil.
func (f *FlagSet) Output() io.Writer {
	if f.output == nil {
		return os.Stderr
	}
	return f.output
}

// SetOutput sets the destination for usage and error messages.
// If output is nil, os.Stderr is used.
func (f *FlagSet) SetOutput(output io.Writer) {
	f.output = output
}

// SetNormalizeFunc allows you to add a function which can translate flag names.
// Flags added to the FlagSet will be translated and then when anything tries to
// look up the flag that will also be translated. So it would be possible to create
// a flag named "getURL" and have it translated to "geturl".  A user could then pass
// "--getUrl" which may also be translated to "geturl" and everything will work.
func (f *FlagSet) SetNormalizeFunc(n func(f *FlagSet, name string) NormalizedName) {
	f.normalizeNameFunc = n
	f.sortedFormal = nil
	f.sortedActual = nil
	for i := range f.formal {
		e := &f.formal[i]
		if f.shadowed(*e) {
			continue
		}
		name := string(f.normalizeFlagName(e.Flag.Name))
		if name == e.Name {
			continue
		}
		// Two flags may end up under one name: the renamed one takes it, and
		// only the index can say so.
		f.buildIndex()
		f.index[e.Name] = nil // reads as absent; delete would link more of the map code
		f.index[name] = e.Flag
		for j := range f.actual {
			if f.actual[j] == *e {
				f.actual[j].Name = name
			}
		}
		e.Name, e.Flag.Name = name, name
	}
}

// shadowed reports whether another flag of the set was renamed to e's name:
// Lookup and the sorted VisitAll no longer reach e.
func (f *FlagSet) shadowed(e entry) bool {
	return f.index != nil && f.index[e.Name] != e.Flag
}

// buildIndex makes the map of the flags by registered name, once.
func (f *FlagSet) buildIndex() {
	if f.index != nil {
		return
	}
	f.index = make(map[string]*Flag, len(f.formal))
	for _, e := range f.formal {
		f.index[e.Name] = e.Flag
	}
}

// GetNormalizeFunc returns the previously set NormalizeFunc of a function which
// does no translation, if not set previously.
func (f *FlagSet) GetNormalizeFunc() func(f *FlagSet, name string) NormalizedName {
	if f.normalizeNameFunc != nil {
		return f.normalizeNameFunc
	}
	return func(_ *FlagSet, name string) NormalizedName { return NormalizedName(name) }
}

func (f *FlagSet) normalizeFlagName(name string) NormalizedName {
	if f.normalizeNameFunc == nil {
		return NormalizedName(name)
	}
	return f.normalizeNameFunc(f, name)
}

// VisitAll visits the flags in lexicographical order or
// in primordial order if f.SortFlags is false, calling fn for each.
// It visits all flags, even those not set.
func (f *FlagSet) VisitAll(fn func(*Flag)) {
	if !f.SortFlags {
		visit(f.formal, fn)
		return
	}
	if f.sortedFormal == nil {
		f.sortedFormal = make([]*entry, 0, len(f.formal))
		for i := range f.formal {
			if e := &f.formal[i]; !f.shadowed(*e) {
				f.sortedFormal = append(f.sortedFormal, e)
			}
		}
		sortByName(f.sortedFormal)
		// A flag the set knew by two names may now have one. Entries of one
		// name that are not shadowed are all the flag the index holds.
		f.sortedFormal = slices.CompactFunc(f.sortedFormal, func(a, b *entry) bool { return a.Name == b.Name })
	}
	visitSorted(f.sortedFormal, fn)
}

// visit calls fn for each flag of list.
func visit(list []entry, fn func(*Flag)) {
	for _, e := range list {
		fn(e.resolveDefault())
	}
}

// visitSorted is visit for a name-ordered list.
func visitSorted(list []*entry, fn func(*Flag)) {
	for _, e := range list {
		fn(e.resolveDefault())
	}
}

// Visit visits the flags in lexicographical order or
// in primordial order if f.SortFlags is false, calling fn for each.
// It visits only those flags that have been set.
func (f *FlagSet) Visit(fn func(*Flag)) {
	if !f.SortFlags {
		visit(f.actual, fn)
		return
	}
	if f.sortedActual == nil {
		f.sortedActual = make([]*entry, len(f.actual))
		for i := range f.actual {
			f.sortedActual[i] = &f.actual[i]
		}
		sortByName(f.sortedActual)
	}
	visitSorted(f.sortedActual, fn)
}

// HasFlags returns a bool to indicate if the FlagSet has any flags defined.
func (f *FlagSet) HasFlags() bool { return len(f.formal) > 0 }

// HasAvailableFlags returns a bool to indicate if the FlagSet has any flags
// that are not hidden.
func (f *FlagSet) HasAvailableFlags() bool {
	for _, flag := range f.formal {
		if f.shadowed(flag) {
			continue
		}
		if !flag.Hidden {
			return true
		}
	}
	return false
}

// Lookup returns the Flag structure of the named flag, returning nil if none exists.
func (f *FlagSet) Lookup(name string) *Flag {
	return f.lookup(string(f.normalizeFlagName(name)))
}

// lookup finds a flag by its already normalized name.
func (f *FlagSet) lookup(name string) *Flag {
	if f.index == nil {
		if len(f.formal) <= indexThreshold {
			for _, flag := range f.formal {
				if flag.Name == name {
					return flag.resolveDefault()
				}
			}
			return nil
		}
		f.buildIndex()
	}
	if flag := f.index[name]; flag != nil {
		return flag.resolveDefault()
	}
	return nil
}

// ShorthandLookup returns the Flag structure of the short handed flag,
// returning nil if none exists.
// It panics, if len(name) > 1.
func (f *FlagSet) ShorthandLookup(name string) *Flag {
	if name == "" {
		return nil
	}
	if len(name) > 1 {
		msg := fmt.Sprintf("can not look up shorthand which is more than one ASCII character: %q", name)
		_, _ = fmt.Fprint(f.Output(), msg)
		panic(msg)
	}
	return f.shorthand(name[0])
}

// shorthand finds the flag whose one-letter shorthand is c.
func (f *FlagSet) shorthand(c byte) *Flag {
	for _, flag := range f.formal {
		if flag.Shorthand != "" && flag.Shorthand[0] == c {
			return flag.resolveDefault()
		}
	}
	return nil
}

// getFlagType looks the flag up and checks that its type is ftype; it returns
// the flag's current value as text.
func (f *FlagSet) getFlagType(name string, ftype string) (string, error) {
	v, err := f.getFlagValue(name, ftype)
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// getFlagValue is the lookup and type check every getter shares; getters that
// read the Value itself, rather than its text, stop here.
func (f *FlagSet) getFlagValue(name string, ftype string) (Value, error) {
	flag := f.Lookup(name)
	if flag == nil {
		return nil, &NotExistError{name: name, kind: kindNotExist}
	}
	if flag.Value.Type() != ftype {
		return nil, fmt.Errorf("trying to get %s value of flag of type %s", ftype, flag.Value.Type())
	}
	return flag.Value, nil
}

// ArgsLenAtDash will return the length of f.Args at the moment when a -- was
// found during arg parsing. This allows your program to know which args were
// before the -- and which came after.
func (f *FlagSet) ArgsLenAtDash() int { return f.argsLenAtDash }

// MarkDeprecated indicated that a flag is deprecated in your program. It will
// continue to function but will not show up in help or usage messages. Using
// this flag will also print the given usageMessage.
func (f *FlagSet) MarkDeprecated(name string, usageMessage string) error {
	flag := f.Lookup(name)
	if flag == nil {
		return &NotExistError{name: name, kind: kindNotExist}
	}
	if usageMessage == "" {
		return fmt.Errorf("deprecated message for flag %q must be set", name)
	}
	flag.Deprecated = usageMessage
	flag.Hidden = true
	return nil
}

// MarkShorthandDeprecated will mark the shorthand of a flag deprecated in your
// program. It will continue to function but will not show up in help or usage
// messages. Using this flag will also print the given usageMessage.
func (f *FlagSet) MarkShorthandDeprecated(name string, usageMessage string) error {
	flag := f.Lookup(name)
	if flag == nil {
		return &NotExistError{name: name, kind: kindNotExist}
	}
	if usageMessage == "" {
		return fmt.Errorf("deprecated message for flag %q must be set", name)
	}
	flag.ShorthandDeprecated = usageMessage
	return nil
}

// MarkHidden sets a flag to 'hidden' in your program. It will continue to
// function but will not show up in help or usage messages.
func (f *FlagSet) MarkHidden(name string) error {
	flag := f.Lookup(name)
	if flag == nil {
		return &NotExistError{name: name, kind: kindNotExist}
	}
	flag.Hidden = true
	return nil
}

// Set sets the value of the named flag.
func (f *FlagSet) Set(name, value string) error {
	normalized := string(f.normalizeFlagName(name))
	flag := f.lookup(normalized)
	if flag == nil {
		return &NotExistError{name: name, kind: kindNoSuchFlag}
	}

	err := flag.Value.Set(value)
	if err != nil {
		return &InvalidValueError{flag: flag, value: value, cause: err}
	}

	if !flag.Changed {
		f.markActual(entry{normalized, flag})
		flag.Changed = true
	}

	if flag.Deprecated != "" {
		_, _ = fmt.Fprintf(f.Output(), "Flag --%s has been deprecated, %s\n", name, flag.Deprecated)
	}
	return nil
}

// markActual records flag as set, once under each name.
func (f *FlagSet) markActual(flag entry) {
	for _, a := range f.actual {
		if a == flag {
			return
		}
	}
	f.actual = append(f.actual, flag)
	f.sortedActual = nil
}

// SetAnnotation allows one to set arbitrary annotations on a flag in the FlagSet.
// This is sometimes used by spf13/cobra programs which want to generate additional
// bash completion information.
func (f *FlagSet) SetAnnotation(name, key string, values []string) error {
	flag := f.Lookup(name)
	if flag == nil {
		return &NotExistError{name: name, kind: kindNoSuchFlag}
	}
	if flag.Annotations == nil {
		flag.Annotations = map[string][]string{}
	}
	flag.Annotations[key] = values
	return nil
}

// Changed returns true if the flag was explicitly set during Parse() and false
// otherwise
func (f *FlagSet) Changed(name string) bool {
	flag := f.Lookup(name)
	// If a flag doesn't exist, it wasn't changed....
	if flag == nil {
		return false
	}
	return flag.Changed
}

// NFlag returns the number of flags that have been set.
func (f *FlagSet) NFlag() int { return len(f.actual) }

// Arg returns the i'th argument.  Arg(0) is the first remaining argument
// after flags have been processed.
func (f *FlagSet) Arg(i int) string {
	if i < 0 || i >= len(f.args) {
		return ""
	}
	return f.args[i]
}

// NArg is the number of arguments remaining after flags have been processed.
func (f *FlagSet) NArg() int { return len(f.args) }

// Args returns the non-flag arguments.
func (f *FlagSet) Args() []string { return f.args }

// Parsed reports whether f.Parse has been called.
func (f *FlagSet) Parsed() bool { return f.parsed }

// Var defines a flag with the specified name and usage string. The type and
// value of the flag are represented by the first argument, of type Value, which
// typically holds a user-defined implementation of Value. For instance, the
// caller could create a flag that turns a comma-separated string into a slice
// of strings by giving the slice the methods of Value; in particular, Set would
// decompose the comma-separated string into the slice.
func (f *FlagSet) Var(value Value, name string, usage string) {
	f.VarP(value, name, "", usage)
}

// VarPF is like VarP, but returns the flag created
func (f *FlagSet) VarPF(value Value, name, shorthand, usage string) *Flag {
	return f.varP(value, name, shorthand, usage).resolveDefault()
}

// VarP is like Var, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) VarP(value Value, name, shorthand, usage string) {
	f.varP(value, name, shorthand, usage)
}

// varP defines the flag and leaves its default text to be formatted at first
// use (the default is the Value's text as it stands until then; it won't
// change afterwards).
func (f *FlagSet) varP(value Value, name, shorthand, usage string) *Flag {
	flag := new(Flag)
	*flag = Flag{
		Name:      name,
		Shorthand: shorthand,
		Usage:     usage,
		Value:     value,
	}
	flag.captureDefault()                   // Value.String() first, as upstream does
	normalized := f.normalizeFlagName(name) // once: a normalize func may be arbitrary code
	if !f.planTried {
		f.usePlan(normalized)
	}
	f.addFlag(flag, normalized)
	return flag
}

// AddFlag will add the flag to the FlagSet
func (f *FlagSet) AddFlag(flag *Flag) {
	f.addFlag(flag, f.normalizeFlagName(flag.Name))
}

// addFlag adds flag under its already normalized name.
func (f *FlagSet) addFlag(flag *Flag, normalizedFlagName NormalizedName) {
	if f.lookup(string(normalizedFlagName)) != nil {
		msg := fmt.Sprintf("%s flag redefined: %s", f.name, flag.Name)
		_, _ = fmt.Fprintln(f.Output(), msg)
		panic(msg) // Happens only if flags are declared with identical names
	}

	flag.Name = string(normalizedFlagName)
	if flag.NoOptDefVal == "" && isNoOptBoolValue(flag.Value) {
		flag.NoOptDefVal = "true"
	}

	if len(flag.Shorthand) > 1 {
		f.formalAppend(flag)
		msg := fmt.Sprintf("%q shorthand is more than one ASCII character", flag.Shorthand)
		_, _ = fmt.Fprint(f.Output(), msg)
		panic(msg)
	}
	if flag.Shorthand != "" {
		c := flag.Shorthand[0]
		if used := f.shorthand(c); used != nil {
			f.formalAppend(flag)
			msg := fmt.Sprintf("unable to redefine %q shorthand in %q flagset: it's already used for %q flag", c, f.name, used.Name)
			_, _ = fmt.Fprint(f.Output(), msg)
			panic(msg)
		}
	}
	f.formalAppend(flag)
}

// formalAppend stores flag in definition order (and in the index if built).
func (f *FlagSet) formalAppend(flag *Flag) {
	f.formal = append(f.formal, entry{flag.Name, flag})
	f.sortedFormal = nil
	if f.index != nil {
		f.index[flag.Name] = flag
	}
}

// AddFlagSet adds one FlagSet to another. If a flag is already present in f
// the flag from newSet will be ignored.
func (f *FlagSet) AddFlagSet(newSet *FlagSet) {
	if newSet == nil {
		return
	}
	newSet.VisitAll(func(flag *Flag) {
		if f.Lookup(flag.Name) == nil {
			f.AddFlag(flag)
		}
	})
}

// isGotestShorthandFlag reports a "-test.xxx" argument, which belongs to go test.
func isGotestShorthandFlag(flag string) bool {
	return strings.HasPrefix(flag, "test.")
}
