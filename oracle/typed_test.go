package oracle

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

// tset is the part of a FlagSet that defines and reads the typed flags, spelled
// with builtin types only so upstream and ours satisfy it unchanged.
type tset interface {
	Int8P(name, shorthand string, value int8, usage string) *int8
	Int16P(name, shorthand string, value int16, usage string) *int16
	Int32P(name, shorthand string, value int32, usage string) *int32
	Int64P(name, shorthand string, value int64, usage string) *int64
	UintP(name, shorthand string, value uint, usage string) *uint
	Uint8P(name, shorthand string, value uint8, usage string) *uint8
	Uint16P(name, shorthand string, value uint16, usage string) *uint16
	Uint32P(name, shorthand string, value uint32, usage string) *uint32
	Uint64P(name, shorthand string, value uint64, usage string) *uint64
	Float32P(name, shorthand string, value float32, usage string) *float32
	Float64P(name, shorthand string, value float64, usage string) *float64
	IntSliceP(name, shorthand string, value []int, usage string) *[]int
	Int32SliceP(name, shorthand string, value []int32, usage string) *[]int32
	Int64SliceP(name, shorthand string, value []int64, usage string) *[]int64
	UintSliceP(name, shorthand string, value []uint, usage string) *[]uint
	Float32SliceP(name, shorthand string, value []float32, usage string) *[]float32
	Float64SliceP(name, shorthand string, value []float64, usage string) *[]float64
	DurationSliceP(name, shorthand string, value []time.Duration, usage string) *[]time.Duration
	BoolSliceP(name, shorthand string, value []bool, usage string) *[]bool
	StringToIntP(name, shorthand string, value map[string]int, usage string) *map[string]int
	StringToInt64P(name, shorthand string, value map[string]int64, usage string) *map[string]int64
	StringToStringP(name, shorthand string, value map[string]string, usage string) *map[string]string

	GetInt8(name string) (int8, error)
	GetInt16(name string) (int16, error)
	GetInt32(name string) (int32, error)
	GetInt64(name string) (int64, error)
	GetUint(name string) (uint, error)
	GetUint8(name string) (uint8, error)
	GetUint16(name string) (uint16, error)
	GetUint32(name string) (uint32, error)
	GetUint64(name string) (uint64, error)
	GetFloat32(name string) (float32, error)
	GetFloat64(name string) (float64, error)
	GetIntSlice(name string) ([]int, error)
	GetInt32Slice(name string) ([]int32, error)
	GetInt64Slice(name string) ([]int64, error)
	GetUintSlice(name string) ([]uint, error)
	GetFloat32Slice(name string) ([]float32, error)
	GetFloat64Slice(name string) ([]float64, error)
	GetDurationSlice(name string) ([]time.Duration, error)
	GetBoolSlice(name string) ([]bool, error)
	GetStringToInt(name string) (map[string]int, error)
	GetStringToInt64(name string) (map[string]int64, error)
	GetStringToString(name string) (map[string]string, error)

	Parse(arguments []string) error
	SetOutput(w io.Writer)
	Set(name, value string) error
	FlagUsages() string
}

type valueOps interface {
	String() string
	Type() string
}

// sliceOps is what a slice Value offers beyond Value.
type sliceOps interface {
	valueOps
	Append(string) error
	Replace([]string) error
	GetSlice() []string
}

type timpl struct {
	name string
	new  func() tset
	// value returns the Value of a flag.
	value func(fs tset, name string) any
}

var timpls = []timpl{
	{"upstream", func() tset { return upstream.NewFlagSet("t", upstream.ContinueOnError) },
		func(fs tset, name string) any {
			if f := fs.(*upstream.FlagSet).Lookup(name); f != nil {
				return f.Value
			}
			return nil
		}},
	{"ours", func() tset { return ours.NewFlagSet("t", ours.ContinueOnError) },
		func(fs tset, name string) any {
			if f := fs.(*ours.FlagSet).Lookup(name); f != nil {
				return f.Value
			}
			return nil
		}},
}

// typedFlags maps every flag name to its Go type's getter name, for the
// cross-type getter matrix.
var typedFlags = []string{"i8", "i16", "i32", "i64", "u", "u8", "u16", "u32", "u64", "f32", "f64",
	"isl", "i32sl", "i64sl", "usl", "f32sl", "f64sl", "dsl", "bsl", "s2i", "s2i64", "s2s"}

func define(fs tset) {
	fs.Int8P("i8", "a", -8, "an int8")
	fs.Int16P("i16", "", 16, "an int16")
	fs.Int32P("i32", "", -32, "an int32")
	fs.Int64P("i64", "", 64, "an int64")
	fs.UintP("u", "", 1, "a uint")
	fs.Uint8P("u8", "", 8, "a uint8")
	fs.Uint16P("u16", "", 16, "a uint16")
	fs.Uint32P("u32", "", 32, "a uint32")
	fs.Uint64P("u64", "", 64, "a uint64")
	fs.Float32P("f32", "", 1.5, "a float32")
	fs.Float64P("f64", "", -2.25, "a float64")
	fs.IntSliceP("isl", "", []int{1, 2}, "ints")
	fs.Int32SliceP("i32sl", "", []int32{-3}, "int32s")
	fs.Int64SliceP("i64sl", "", nil, "int64s")
	fs.UintSliceP("usl", "", []uint{4, 5, 6}, "uints")
	fs.Float32SliceP("f32sl", "", []float32{0.5}, "float32s")
	fs.Float64SliceP("f64sl", "", []float64{1, 2.5}, "float64s")
	fs.DurationSliceP("dsl", "", []time.Duration{time.Second, 90 * time.Minute}, "durations")
	fs.BoolSliceP("bsl", "", []bool{true, false}, "bools")
	fs.StringToIntP("s2i", "", map[string]int{"a": 1}, "string to int")
	fs.StringToInt64P("s2i64", "", map[string]int64{"b": 2}, "string to int64")
	fs.StringToStringP("s2s", "", map[string]string{"c": "x,y"}, "string to string")
}

// getters renders every typed getter on one flag name.
func getters(fs tset, name string) string {
	var w strings.Builder
	add := func(kind string, v any, err error) {
		e := "<nil>"
		if err != nil {
			e = err.Error()
		}
		fmt.Fprintf(&w, "%s=%#v/%s ", kind, v, e)
	}
	{
		v, err := fs.GetInt8(name)
		add("i8", v, err)
	}
	{
		v, err := fs.GetInt16(name)
		add("i16", v, err)
	}
	{
		v, err := fs.GetInt32(name)
		add("i32", v, err)
	}
	{
		v, err := fs.GetInt64(name)
		add("i64", v, err)
	}
	{
		v, err := fs.GetUint(name)
		add("u", v, err)
	}
	{
		v, err := fs.GetUint8(name)
		add("u8", v, err)
	}
	{
		v, err := fs.GetUint16(name)
		add("u16", v, err)
	}
	{
		v, err := fs.GetUint32(name)
		add("u32", v, err)
	}
	{
		v, err := fs.GetUint64(name)
		add("u64", v, err)
	}
	{
		v, err := fs.GetFloat32(name)
		add("f32", v, err)
	}
	{
		v, err := fs.GetFloat64(name)
		add("f64", v, err)
	}
	{
		v, err := fs.GetIntSlice(name)
		add("isl", v, err)
	}
	{
		v, err := fs.GetInt32Slice(name)
		add("i32sl", v, err)
	}
	{
		v, err := fs.GetInt64Slice(name)
		add("i64sl", v, err)
	}
	{
		v, err := fs.GetUintSlice(name)
		add("usl", v, err)
	}
	{
		v, err := fs.GetFloat32Slice(name)
		add("f32sl", v, err)
	}
	{
		v, err := fs.GetFloat64Slice(name)
		add("f64sl", v, err)
	}
	{
		v, err := fs.GetDurationSlice(name)
		add("dsl", v, err)
	}
	{
		v, err := fs.GetBoolSlice(name)
		add("bsl", v, err)
	}
	{
		v, err := fs.GetStringToInt(name)
		add("s2i", v, err)
	}
	{
		v, err := fs.GetStringToInt64(name)
		add("s2i64", v, err)
	}
	{
		v, err := fs.GetStringToString(name)
		add("s2s", v, err)
	}
	return w.String()
}

// runTyped defines every typed flag, parses argv, and dumps what an
// application can observe, including the Value methods of slice flags.
func runTyped(im timpl, argv []string, ops []string) string {
	fs := im.new()
	var out bytes.Buffer
	fs.SetOutput(&out)
	define(fs)
	var w strings.Builder
	err := fs.Parse(argv)
	fmt.Fprintf(&w, "err=%s\n", errText(err))
	for _, name := range append(typedFlags, "nope") {
		fmt.Fprintf(&w, "%s: %s\n", name, getters(fs, name))
		v := im.value(fs, name)
		if v == nil {
			continue
		}
		s := v.(valueOps)
		// a map's text lists its pairs in random order upstream; two or more
		// pairs cannot be compared as text, their Get* results above are.
		if strings.HasPrefix(name, "s2") && strings.Count(s.String(), "=") > 1 && name != "s2s" {
			fmt.Fprintf(&w, "  type=%s\n", s.Type())
			continue
		}
		fmt.Fprintf(&w, "  type=%s string=%s\n", s.Type(), s.String())
	}
	for _, op := range ops {
		name, val, _ := strings.Cut(op, "=")
		s, ok := im.value(fs, name).(sliceOps)
		if !ok {
			continue
		}
		e1 := s.Append(val)
		e2 := s.Replace(strings.Split(val, ";"))
		fmt.Fprintf(&w, "ops %s: %s %s %q %s\n", name, errText(e1), errText(e2), s.GetSlice(), s.String())
	}
	fmt.Fprintf(&w, "set %s %s\n", errText(fs.Set("i8", "1")), errText(fs.Set("nope", "1")))
	fmt.Fprintf(&w, "usages=\n%soutput=%q\n", fs.FlagUsages(), out.String())
	return w.String()
}

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

var intValues = []string{"0", "1", "-1", "7", "127", "128", "-128", "-129", "255", "256", "32767", "32768", "-32768",
	"65535", "65536", "2147483647", "2147483648", "-2147483648", "-2147483649", "4294967295", "4294967296",
	"9223372036854775807", "9223372036854775808", "-9223372036854775808", "18446744073709551615", "18446744073709551616",
	"0x7f", "0X7F", "0b11", "0o17", "017", "1_0", "abc", "", "1.5", " 1", "+3", "--1", "1e3"}

var floatValues = []string{"0", "1.5", "-0", "1e3", "1e39", "-1e39", "1e400", "NaN", "inf", "-Inf", "0x1p-2", "abc", "",
	"3.4028235e38", "3.4028236e38", "1e-50", "1e-400", "0.1", "16777217", "1_0", " 1"}

var sliceInts = []string{"1,2", "1", "", "1,", ",1", "1,x", "0x10,3", "-1", "1,2,3", "128,129", "4294967296", "-1,2",
	"9223372036854775808", "1 ,2", "[1]", "1_0", "07", "+5"}

var sliceFloats = []string{"1,2", "1.5", "", "1,", "x", "1e39", "1e400", "NaN,inf", "0.1,0.2,0.30000000000000004", "-0",
	"16777217", "123456.7891"}

var sliceDurations = []string{"1s,2m", "1s", "x", "", "1h,", "5", "1.5h", "-2s", "1us,1µs,1ns", "9999999h", "1s;2s"}

var sliceBools = []string{"true,false", "t,f", "true, false", `"true",false`, `'t'`, "", "x", "true,", "1,0", `"unterminated`,
	"TRUE,False", "true false", "yes", " T ", "t\nf", "`1`,0", ",", "true,,false"}

var mapValues = []string{"a=1", "a=1,b=2", "a=b=c", `"a=1,b"`, "a", "", "a=", "=", "=1", "a=x", "a=1,a=2", "a=1,b",
	"a=1\nb=2", `a="x"`, `"a=x"`, "a=1,", ",a=1", "a=9223372036854775808", "a=-1", "a=0x10", "a=1_0", `"a=1","b=2"`,
	"a=1\"", "k=v,k2=v2", `a=1,"b=2,c=3"`, `"a=1,b"=2`}

func typedCases() (argvs [][]string, ops []string) {
	for _, f := range []string{"i8", "i16", "i32", "i64", "u", "u8", "u16", "u32", "u64"} {
		for _, v := range intValues {
			argvs = append(argvs, []string{"--" + f + "=" + v})
		}
		argvs = append(argvs, []string{"--" + f}, []string{"--" + f, "5"}, []string{"--" + f + "=1", "--" + f + "=2"})
	}
	for _, f := range []string{"f32", "f64"} {
		for _, v := range floatValues {
			argvs = append(argvs, []string{"--" + f + "=" + v})
		}
		argvs = append(argvs, []string{"--" + f}, []string{"--" + f, "5.5"})
	}
	argvs = append(argvs, []string{"-a", "5"}, []string{"-a5"}, []string{"-a=5"}, []string{"-a", "200"}, []string{"-a"})
	add := func(f string, vals []string) {
		for _, v := range vals {
			argvs = append(argvs, []string{"--" + f + "=" + v})
			ops = append(ops, f+"="+v)
		}
		argvs = append(argvs,
			[]string{"--" + f}, []string{"--" + f, vals[0]},
			[]string{"--" + f + "=" + vals[0], "--" + f + "=" + vals[1]},
			[]string{"--" + f + "=" + vals[1], "--" + f + "=" + vals[0], "--" + f + "=" + vals[0]})
	}
	add("isl", sliceInts)
	add("i32sl", sliceInts)
	add("i64sl", sliceInts)
	add("usl", sliceInts)
	add("f32sl", sliceFloats)
	add("f64sl", sliceFloats)
	add("dsl", sliceDurations)
	add("bsl", sliceBools)
	add("s2i", mapValues)
	add("s2i64", mapValues)
	add("s2s", mapValues)
	// several flags in one argv
	argvs = append(argvs,
		[]string{"--i8=1", "--u8=2", "--isl=3,4", "--s2s=k=v", "--bsl=t", "--dsl=1s", "--f64=2"},
		[]string{"--i8=1", "--u8=-2", "--isl=3,4"},
	)
	return argvs, ops
}

func TestDifferentialTyped(t *testing.T) {
	argvs, ops := typedCases()
	for _, argv := range argvs {
		// the ops of the flags the argv names, plus a failing one, keep a dump short
		var mine []string
		for _, op := range ops {
			name, _, _ := strings.Cut(op, "=")
			for _, a := range argv {
				if strings.HasPrefix(a, "--"+name) {
					mine = append(mine, op)
					break
				}
			}
		}
		want := runTyped(timpls[0], argv, mine)
		got := runTyped(timpls[1], argv, mine)
		if got != want {
			t.Errorf("argv=%q\n--- upstream\n%s--- ours\n%s", argv, want, got)
		}
	}
}

// TestDifferentialTypedOps runs the slice Value methods on every value, from
// the default state, without a parse in between.
func TestDifferentialTypedOps(t *testing.T) {
	_, ops := typedCases()
	for _, op := range ops {
		want := runTyped(timpls[0], nil, []string{op, op})
		got := runTyped(timpls[1], nil, []string{op, op})
		if got != want {
			t.Errorf("op=%q\n--- upstream\n%s--- ours\n%s", op, want, got)
		}
	}
}

// TestDifferentialTypedControl proves the dump tells two runs apart.
func TestDifferentialTypedControl(t *testing.T) {
	for _, im := range timpls {
		a := runTyped(im, []string{"--i8=5"}, nil)
		b := runTyped(im, []string{"--i8=6"}, nil)
		c := runTyped(im, []string{"--s2s=k=v"}, []string{"isl=3"})
		if a == b || !strings.Contains(a, "i8=5/<nil>") || !strings.Contains(c, "map[string]string{\"k\":\"v\"}") ||
			!strings.Contains(c, "ops isl") || !strings.Contains(a, "trying to get int8 value of flag of type int16") {
			t.Errorf("%s: the dump does not show the parse result:\n%s\n%s", im.name, a, c)
		}
	}
	keys := append([]string{}, typedFlags...)
	sort.Strings(keys)
	if len(keys) != 22 {
		t.Errorf("flag list changed: %d", len(keys))
	}
}
