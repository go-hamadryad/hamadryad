package oracle

// The package-level functions of pflag (CommandLine, String, Parse, ...) are
// reached through clAPI, one adapter per implementation, so that a scenario is
// written once and run against upstream spf13/pflag v1.1.0 and against ours.
//
// CommandLine is global state. clReset swaps in a fresh CommandLine (and the
// package-level Usage) and returns the function that puts the old ones back, so
// that a test leaves the process as it found it; none of these tests is
// parallel.

import (
	"bytes"
	goflag "flag"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	ourgo "github.com/go-hamadryad/hamadryad/pflag/goflag"
	upstream "github.com/spf13/pflag"
)

// clValue is the method set of both pflag.Value interfaces.
type clValue interface {
	String() string
	Set(string) error
	Type() string
}

type clAPI interface {
	Bool(name string, value bool, usage string) *bool
	BoolP(name, shorthand string, value bool, usage string) *bool
	BoolVar(p *bool, name string, value bool, usage string)
	BoolVarP(p *bool, name, shorthand string, value bool, usage string)
	String(name string, value string, usage string) *string
	StringP(name, shorthand string, value string, usage string) *string
	StringVar(p *string, name string, value string, usage string)
	StringVarP(p *string, name, shorthand string, value string, usage string)
	Int(name string, value int, usage string) *int
	IntP(name, shorthand string, value int, usage string) *int
	IntVar(p *int, name string, value int, usage string)
	Uint8P(name, shorthand string, value uint8, usage string) *uint8
	Int64(name string, value int64, usage string) *int64
	Uint(name string, value uint, usage string) *uint
	Uint64(name string, value uint64, usage string) *uint64
	Float64(name string, value float64, usage string) *float64
	Duration(name string, value time.Duration, usage string) *time.Duration
	DurationVarP(p *time.Duration, name, shorthand string, value time.Duration, usage string)
	Count(name string, usage string) *int
	CountP(name, shorthand string, usage string) *int
	StringSliceP(name, shorthand string, value []string, usage string) *[]string
	StringArray(name string, value []string, usage string) *[]string
	Func(name string, usage string, fn func(string) error)
	BoolFuncP(name, shorthand string, usage string, fn func(string) error)
	Var(v clValue, name string, usage string)
	VarP(v clValue, name, shorthand string, usage string)
	StringToString(name string, value map[string]string, usage string) *map[string]string

	Parse()
	// ParseAll calls fn with the name of each flag and its value.
	ParseAll(fn func(name, value string) error)
	Parsed() bool
	Args() []string
	NArg() int
	Arg(i int) string
	NFlag() int
	SetInterspersed(bool)
	Lookup(name string) string
	ShorthandLookup(name string) string
	Set(name, value string) error
	Visit() []string
	VisitAll() []string
	PrintDefaults()
	Usage()
	SetUsage(func())

	AddGoFlag(*goflag.Flag)
	AddGoFlagSet(*goflag.FlagSet)
	CopyToGoFlagSet(*goflag.FlagSet)
	FlagUsages() string
	ArgsLenAtDash() int
	MarkDeprecated(name, msg string) error
	// FlagFromGo describes PFlagFromGoFlag's result.
	FlagFromGo(*goflag.Flag) string
	ParseSkippedFlags(args []string, fs *goflag.FlagSet) error
}

func clDescribe(name, short, usage, def, noopt, typ string, changed, hidden bool, dep, val string) string {
	return fmt.Sprintf("name=%q short=%q usage=%q def=%q noopt=%q type=%q changed=%v hidden=%v dep=%q val=%q",
		name, short, usage, def, noopt, typ, changed, hidden, dep, val)
}

// ---- upstream ----

type upAPI struct{}

func (upAPI) Bool(n string, v bool, u string) *bool { return upstream.Bool(n, v, u) }
func (upAPI) BoolP(n, s string, v bool, u string) *bool {
	return upstream.BoolP(n, s, v, u)
}
func (upAPI) BoolVar(p *bool, n string, v bool, u string) { upstream.BoolVar(p, n, v, u) }
func (upAPI) BoolVarP(p *bool, n, s string, v bool, u string) {
	upstream.BoolVarP(p, n, s, v, u)
}
func (upAPI) String(n, v, u string) *string { return upstream.String(n, v, u) }
func (upAPI) StringP(n, s, v, u string) *string {
	return upstream.StringP(n, s, v, u)
}
func (upAPI) StringVar(p *string, n, v, u string) { upstream.StringVar(p, n, v, u) }
func (upAPI) StringVarP(p *string, n, s, v, u string) {
	upstream.StringVarP(p, n, s, v, u)
}
func (upAPI) Int(n string, v int, u string) *int { return upstream.Int(n, v, u) }
func (upAPI) IntP(n, s string, v int, u string) *int {
	return upstream.IntP(n, s, v, u)
}
func (upAPI) IntVar(p *int, n string, v int, u string)    { upstream.IntVar(p, n, v, u) }
func (upAPI) Int64(n string, v int64, u string) *int64    { return upstream.Int64(n, v, u) }
func (upAPI) Uint(n string, v uint, u string) *uint       { return upstream.Uint(n, v, u) }
func (upAPI) Uint64(n string, v uint64, u string) *uint64 { return upstream.Uint64(n, v, u) }
func (upAPI) Uint8P(n, s string, v uint8, u string) *uint8 {
	return upstream.Uint8P(n, s, v, u)
}
func (upAPI) Float64(n string, v float64, u string) *float64 { return upstream.Float64(n, v, u) }
func (upAPI) Duration(n string, v time.Duration, u string) *time.Duration {
	return upstream.Duration(n, v, u)
}
func (upAPI) DurationVarP(p *time.Duration, n, s string, v time.Duration, u string) {
	upstream.DurationVarP(p, n, s, v, u)
}
func (upAPI) Count(n, u string) *int     { return upstream.Count(n, u) }
func (upAPI) CountP(n, s, u string) *int { return upstream.CountP(n, s, u) }
func (upAPI) StringSliceP(n, s string, v []string, u string) *[]string {
	return upstream.StringSliceP(n, s, v, u)
}
func (upAPI) StringArray(n string, v []string, u string) *[]string {
	return upstream.StringArray(n, v, u)
}
func (upAPI) Func(n, u string, fn func(string) error) { upstream.Func(n, u, fn) }
func (upAPI) BoolFuncP(n, s, u string, fn func(string) error) {
	upstream.BoolFuncP(n, s, u, fn)
}
func (upAPI) Var(v clValue, n, u string)     { upstream.Var(v, n, u) }
func (upAPI) VarP(v clValue, n, s, u string) { upstream.VarP(v, n, s, u) }
func (upAPI) StringToString(n string, v map[string]string, u string) *map[string]string {
	return upstream.StringToString(n, v, u)
}
func (upAPI) Parse() { upstream.Parse() }
func (upAPI) ParseAll(fn func(name, value string) error) {
	upstream.ParseAll(func(f *upstream.Flag, v string) error { return fn(f.Name, v) })
}
func (upAPI) Parsed() bool           { return upstream.Parsed() }
func (upAPI) Args() []string         { return upstream.Args() }
func (upAPI) NArg() int              { return upstream.NArg() }
func (upAPI) Arg(i int) string       { return upstream.Arg(i) }
func (upAPI) NFlag() int             { return upstream.NFlag() }
func (upAPI) SetInterspersed(b bool) { upstream.SetInterspersed(b) }
func (upAPI) Lookup(n string) string {
	return upDescribe(upstream.Lookup(n))
}
func (upAPI) ShorthandLookup(n string) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s = fmt.Sprint("panic: ", r)
		}
	}()
	return upDescribe(upstream.ShorthandLookup(n))
}
func (upAPI) Set(n, v string) error { return upstream.Set(n, v) }
func (upAPI) Visit() (names []string) {
	upstream.Visit(func(f *upstream.Flag) { names = append(names, f.Name) })
	return
}
func (upAPI) VisitAll() (names []string) {
	upstream.VisitAll(func(f *upstream.Flag) { names = append(names, f.Name) })
	return
}
func (upAPI) PrintDefaults()           { upstream.PrintDefaults() }
func (upAPI) Usage()                   { upstream.Usage() }
func (upAPI) SetUsage(fn func())       { upstream.Usage = fn }
func (upAPI) AddGoFlag(f *goflag.Flag) { upstream.CommandLine.AddGoFlag(f) }
func (upAPI) AddGoFlagSet(s *goflag.FlagSet) {
	upstream.CommandLine.AddGoFlagSet(s)
}
func (upAPI) CopyToGoFlagSet(s *goflag.FlagSet) { upstream.CommandLine.CopyToGoFlagSet(s) }
func (upAPI) FlagUsages() string                { return upstream.CommandLine.FlagUsages() }
func (upAPI) ArgsLenAtDash() int                { return upstream.CommandLine.ArgsLenAtDash() }
func (upAPI) MarkDeprecated(n, m string) error  { return upstream.CommandLine.MarkDeprecated(n, m) }
func (upAPI) FlagFromGo(f *goflag.Flag) string  { return upDescribe(upstream.PFlagFromGoFlag(f)) }
func (upAPI) ParseSkippedFlags(a []string, fs *goflag.FlagSet) error {
	return upstream.ParseSkippedFlags(a, fs)
}

func upDescribe(f *upstream.Flag) string {
	if f == nil {
		return "<nil>"
	}
	return clDescribe(f.Name, f.Shorthand, f.Usage, f.DefValue, f.NoOptDefVal, f.Value.Type(), f.Changed, f.Hidden, f.Deprecated, f.Value.String())
}

// ---- ours ----

type ourAPI struct{}

func (ourAPI) Bool(n string, v bool, u string) *bool { return ours.Bool(n, v, u) }
func (ourAPI) BoolP(n, s string, v bool, u string) *bool {
	return ours.BoolP(n, s, v, u)
}
func (ourAPI) BoolVar(p *bool, n string, v bool, u string) { ours.BoolVar(p, n, v, u) }
func (ourAPI) BoolVarP(p *bool, n, s string, v bool, u string) {
	ours.BoolVarP(p, n, s, v, u)
}
func (ourAPI) String(n, v, u string) *string { return ours.String(n, v, u) }
func (ourAPI) StringP(n, s, v, u string) *string {
	return ours.StringP(n, s, v, u)
}
func (ourAPI) StringVar(p *string, n, v, u string) { ours.StringVar(p, n, v, u) }
func (ourAPI) StringVarP(p *string, n, s, v, u string) {
	ours.StringVarP(p, n, s, v, u)
}
func (ourAPI) Int(n string, v int, u string) *int { return ours.Int(n, v, u) }
func (ourAPI) IntP(n, s string, v int, u string) *int {
	return ours.IntP(n, s, v, u)
}
func (ourAPI) IntVar(p *int, n string, v int, u string)    { ours.IntVar(p, n, v, u) }
func (ourAPI) Int64(n string, v int64, u string) *int64    { return ours.Int64(n, v, u) }
func (ourAPI) Uint(n string, v uint, u string) *uint       { return ours.Uint(n, v, u) }
func (ourAPI) Uint64(n string, v uint64, u string) *uint64 { return ours.Uint64(n, v, u) }
func (ourAPI) Uint8P(n, s string, v uint8, u string) *uint8 {
	return ours.Uint8P(n, s, v, u)
}
func (ourAPI) Float64(n string, v float64, u string) *float64 { return ours.Float64(n, v, u) }
func (ourAPI) Duration(n string, v time.Duration, u string) *time.Duration {
	return ours.Duration(n, v, u)
}
func (ourAPI) DurationVarP(p *time.Duration, n, s string, v time.Duration, u string) {
	ours.DurationVarP(p, n, s, v, u)
}
func (ourAPI) Count(n, u string) *int     { return ours.Count(n, u) }
func (ourAPI) CountP(n, s, u string) *int { return ours.CountP(n, s, u) }
func (ourAPI) StringSliceP(n, s string, v []string, u string) *[]string {
	return ours.StringSliceP(n, s, v, u)
}
func (ourAPI) StringArray(n string, v []string, u string) *[]string {
	return ours.StringArray(n, v, u)
}
func (ourAPI) Func(n, u string, fn func(string) error) { ours.Func(n, u, fn) }
func (ourAPI) BoolFuncP(n, s, u string, fn func(string) error) {
	ours.BoolFuncP(n, s, u, fn)
}
func (ourAPI) Var(v clValue, n, u string)     { ours.Var(v, n, u) }
func (ourAPI) VarP(v clValue, n, s, u string) { ours.VarP(v, n, s, u) }
func (ourAPI) StringToString(n string, v map[string]string, u string) *map[string]string {
	return ours.StringToString(n, v, u)
}
func (ourAPI) Parse() { ours.Parse() }
func (ourAPI) ParseAll(fn func(name, value string) error) {
	ours.ParseAll(func(f *ours.Flag, v string) error { return fn(f.Name, v) })
}
func (ourAPI) Parsed() bool           { return ours.Parsed() }
func (ourAPI) Args() []string         { return ours.Args() }
func (ourAPI) NArg() int              { return ours.NArg() }
func (ourAPI) Arg(i int) string       { return ours.Arg(i) }
func (ourAPI) NFlag() int             { return ours.NFlag() }
func (ourAPI) SetInterspersed(b bool) { ours.SetInterspersed(b) }
func (ourAPI) Lookup(n string) string { return ourDescribe(ours.Lookup(n)) }
func (ourAPI) ShorthandLookup(n string) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s = fmt.Sprint("panic: ", r)
		}
	}()
	return ourDescribe(ours.ShorthandLookup(n))
}
func (ourAPI) Set(n, v string) error { return ours.Set(n, v) }
func (ourAPI) Visit() (names []string) {
	ours.Visit(func(f *ours.Flag) { names = append(names, f.Name) })
	return
}
func (ourAPI) VisitAll() (names []string) {
	ours.VisitAll(func(f *ours.Flag) { names = append(names, f.Name) })
	return
}
func (ourAPI) PrintDefaults()           { ours.PrintDefaults() }
func (ourAPI) Usage()                   { ours.Usage() }
func (ourAPI) SetUsage(fn func())       { ours.Usage = fn }
func (ourAPI) AddGoFlag(f *goflag.Flag) { ourgo.AddGoFlag(ours.CommandLine, f) }
func (ourAPI) AddGoFlagSet(s *goflag.FlagSet) {
	ourgo.AddGoFlagSet(ours.CommandLine, s)
}
func (ourAPI) CopyToGoFlagSet(s *goflag.FlagSet) { ourgo.CopyToGoFlagSet(ours.CommandLine, s) }
func (ourAPI) FlagUsages() string                { return ours.CommandLine.FlagUsages() }
func (ourAPI) ArgsLenAtDash() int                { return ours.CommandLine.ArgsLenAtDash() }
func (ourAPI) MarkDeprecated(n, m string) error  { return ours.CommandLine.MarkDeprecated(n, m) }
func (ourAPI) FlagFromGo(f *goflag.Flag) string  { return ourDescribe(ourgo.PFlagFromGoFlag(f)) }
func (ourAPI) ParseSkippedFlags(a []string, fs *goflag.FlagSet) error {
	return ourgo.ParseSkippedFlags(a, fs)
}

func ourDescribe(f *ours.Flag) string {
	if f == nil {
		return "<nil>"
	}
	return clDescribe(f.Name, f.Shorthand, f.Usage, f.DefValue, f.NoOptDefVal, f.Value.Type(), f.Changed, f.Hidden, f.Deprecated, f.Value.String())
}

// ---- isolation ----

type clImpl struct {
	name string
	api  clAPI
	// reset installs a fresh CommandLine (error handling eh, output w) and
	// returns the function that restores the previous CommandLine and Usage.
	reset func(eh int, w io.Writer) (restore func())
}

var clImpls = []clImpl{
	{"upstream", upAPI{}, func(eh int, w io.Writer) func() {
		oldCL, oldUsage := upstream.CommandLine, upstream.Usage
		upstream.CommandLine = upstream.NewFlagSet(os.Args[0], upstream.ErrorHandling(eh))
		upstream.CommandLine.SetOutput(w)
		return func() { upstream.CommandLine, upstream.Usage = oldCL, oldUsage }
	}},
	{"ours", ourAPI{}, func(eh int, w io.Writer) func() {
		oldCL, oldUsage := ours.CommandLine, ours.Usage
		ours.CommandLine = ours.NewFlagSet(os.Args[0], ours.ErrorHandling(eh))
		ours.CommandLine.SetOutput(w)
		return func() { ours.CommandLine, ours.Usage = oldCL, oldUsage }
	}},
}

// clRun runs scenario against both implementations, each on a fresh
// CommandLine and with os.Args = prog + argv, and fails when the transcripts
// differ. It returns the transcript (the upstream one).
func clRun(t *testing.T, eh int, argv []string, scenario func(a clAPI, out *bytes.Buffer) string) string {
	t.Helper()
	var res [2]string
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()
	os.Args = append([]string{"prog"}, argv...)
	for i, im := range clImpls {
		var out bytes.Buffer
		restore := im.reset(eh, &out)
		func() {
			defer restore()
			defer func() {
				if r := recover(); r != nil {
					res[i] = fmt.Sprintf("PANIC %v\n%s", r, out.String())
				}
			}()
			res[i] = scenario(im.api, &out)
		}()
	}
	if res[0] != res[1] {
		t.Errorf("argv %q:\n--- upstream\n%s\n--- ours\n%s", argv, res[0], res[1])
	}
	return res[0]
}

// clTestValue is a pflag.Value that also records what Set received.
type clTestValue struct{ s string }

func (v *clTestValue) String() string     { return v.s }
func (v *clTestValue) Set(s string) error { v.s = strings.ToUpper(s); return nil }
func (v *clTestValue) Type() string       { return "shout" }

// osArgsSet sets os.Args to the program name and args; callers that need the
// old value restore it themselves (clRun does).
func osArgsSet(args ...string) { os.Args = append([]string{"prog"}, args...) }
