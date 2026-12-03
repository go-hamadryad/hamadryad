package oracle

import (
	"net"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

// zset is the part of a FlagSet that defines the typed flags whose default text
// decides whether help prints "(default ...)". Builtin and standard types only.
type zset interface {
	FlagUsages() string

	Bool(name string, value bool, usage string) *bool
	Count(name string, usage string) *int
	String(name string, value string, usage string) *string
	Int(name string, value int, usage string) *int
	Int8(name string, value int8, usage string) *int8
	Int16(name string, value int16, usage string) *int16
	Int32(name string, value int32, usage string) *int32
	Int64(name string, value int64, usage string) *int64
	Uint(name string, value uint, usage string) *uint
	Uint8(name string, value uint8, usage string) *uint8
	Uint16(name string, value uint16, usage string) *uint16
	Uint32(name string, value uint32, usage string) *uint32
	Uint64(name string, value uint64, usage string) *uint64
	Float32(name string, value float32, usage string) *float32
	Float64(name string, value float64, usage string) *float64
	Duration(name string, value time.Duration, usage string) *time.Duration

	StringSlice(name string, value []string, usage string) *[]string
	StringArray(name string, value []string, usage string) *[]string
	IntSlice(name string, value []int, usage string) *[]int
	Int32Slice(name string, value []int32, usage string) *[]int32
	Int64Slice(name string, value []int64, usage string) *[]int64
	UintSlice(name string, value []uint, usage string) *[]uint
	Float32Slice(name string, value []float32, usage string) *[]float32
	Float64Slice(name string, value []float64, usage string) *[]float64
	DurationSlice(name string, value []time.Duration, usage string) *[]time.Duration
	BoolSlice(name string, value []bool, usage string) *[]bool
	StringToInt(name string, value map[string]int, usage string) *map[string]int
	StringToInt64(name string, value map[string]int64, usage string) *map[string]int64
	StringToString(name string, value map[string]string, usage string) *map[string]string

	IP(name string, value net.IP, usage string) *net.IP
	IPMask(name string, value net.IPMask, usage string) *net.IPMask
	IPNet(name string, value net.IPNet, usage string) *net.IPNet
	IPSlice(name string, value []net.IP, usage string) *[]net.IP
	IPNetSlice(name string, value []net.IPNet, usage string) *[]net.IPNet
	BytesHex(name string, value []byte, usage string) *[]byte
	BytesBase64(name string, value []byte, usage string) *[]byte
}

// zcase defines one flag; mode 0 gives it the zero value, 1 a non-nil empty
// one, 2 a non-zero one.
type zcase struct {
	name string
	def  func(fs zset, mode int)
}

func pick[T any](mode int, empty, full T, zero T) T {
	switch mode {
	case 1:
		return empty
	case 2:
		return full
	}
	return zero
}

var zcases = []zcase{
	{"bool", func(fs zset, m int) { fs.Bool("x", m == 2, "u") }},
	{"count", func(fs zset, m int) { fs.Count("x", "u") }},
	{"string", func(fs zset, m int) { fs.String("x", pick(m, "", "s", ""), "u") }},
	{"int", func(fs zset, m int) { fs.Int("x", pick(m, 0, 3, 0), "u") }},
	{"int8", func(fs zset, m int) { fs.Int8("x", pick[int8](m, 0, 3, 0), "u") }},
	{"int16", func(fs zset, m int) { fs.Int16("x", pick[int16](m, 0, 3, 0), "u") }},
	{"int32", func(fs zset, m int) { fs.Int32("x", pick[int32](m, 0, 3, 0), "u") }},
	{"int64", func(fs zset, m int) { fs.Int64("x", pick[int64](m, 0, 3, 0), "u") }},
	{"uint", func(fs zset, m int) { fs.Uint("x", pick[uint](m, 0, 3, 0), "u") }},
	{"uint8", func(fs zset, m int) { fs.Uint8("x", pick[uint8](m, 0, 3, 0), "u") }},
	{"uint16", func(fs zset, m int) { fs.Uint16("x", pick[uint16](m, 0, 3, 0), "u") }},
	{"uint32", func(fs zset, m int) { fs.Uint32("x", pick[uint32](m, 0, 3, 0), "u") }},
	{"uint64", func(fs zset, m int) { fs.Uint64("x", pick[uint64](m, 0, 3, 0), "u") }},
	{"float32", func(fs zset, m int) { fs.Float32("x", pick[float32](m, 0, 1.5, 0), "u") }},
	{"float64", func(fs zset, m int) { fs.Float64("x", pick[float64](m, 0, 1.5, 0), "u") }},
	{"duration", func(fs zset, m int) { fs.Duration("x", pick[time.Duration](m, 0, time.Second, 0), "u") }},

	{"stringSlice", func(fs zset, m int) { fs.StringSlice("x", pick(m, []string{}, []string{"a", "b"}, nil), "u") }},
	{"stringArray", func(fs zset, m int) { fs.StringArray("x", pick(m, []string{}, []string{"a", "b"}, nil), "u") }},
	{"intSlice", func(fs zset, m int) { fs.IntSlice("x", pick(m, []int{}, []int{1, 2}, nil), "u") }},
	{"int32Slice", func(fs zset, m int) { fs.Int32Slice("x", pick(m, []int32{}, []int32{1, 2}, nil), "u") }},
	{"int64Slice", func(fs zset, m int) { fs.Int64Slice("x", pick(m, []int64{}, []int64{1, 2}, nil), "u") }},
	{"uintSlice", func(fs zset, m int) { fs.UintSlice("x", pick(m, []uint{}, []uint{1, 2}, nil), "u") }},
	{"float32Slice", func(fs zset, m int) { fs.Float32Slice("x", pick(m, []float32{}, []float32{1, 2}, nil), "u") }},
	{"float64Slice", func(fs zset, m int) { fs.Float64Slice("x", pick(m, []float64{}, []float64{1, 2}, nil), "u") }},
	{"durationSlice", func(fs zset, m int) {
		fs.DurationSlice("x", pick(m, []time.Duration{}, []time.Duration{time.Second}, nil), "u")
	}},
	{"boolSlice", func(fs zset, m int) { fs.BoolSlice("x", pick(m, []bool{}, []bool{true, false}, nil), "u") }},
	{"stringToInt", func(fs zset, m int) {
		fs.StringToInt("x", pick(m, map[string]int{}, map[string]int{"a": 1}, nil), "u")
	}},
	{"stringToInt64", func(fs zset, m int) {
		fs.StringToInt64("x", pick(m, map[string]int64{}, map[string]int64{"a": 1}, nil), "u")
	}},
	{"stringToString", func(fs zset, m int) {
		fs.StringToString("x", pick(m, map[string]string{}, map[string]string{"a": "b"}, nil), "u")
	}},

	{"ip", func(fs zset, m int) { fs.IP("x", pick(m, net.IP{}, net.ParseIP("1.2.3.4"), nil), "u") }},
	{"ipMask", func(fs zset, m int) { fs.IPMask("x", pick(m, net.IPMask{}, net.CIDRMask(8, 32), nil), "u") }},
	{"ipNet", func(fs zset, m int) {
		_, n, _ := net.ParseCIDR("10.0.0.0/8")
		fs.IPNet("x", pick(m, net.IPNet{}, *n, net.IPNet{}), "u")
	}},
	{"ipSlice", func(fs zset, m int) { fs.IPSlice("x", pick(m, []net.IP{}, []net.IP{net.ParseIP("1.2.3.4")}, nil), "u") }},
	{"ipNetSlice", func(fs zset, m int) {
		_, n, _ := net.ParseCIDR("10.0.0.0/8")
		fs.IPNetSlice("x", pick(m, []net.IPNet{}, []net.IPNet{*n}, nil), "u")
	}},
	{"bytesHex", func(fs zset, m int) { fs.BytesHex("x", pick(m, []byte{}, []byte{0xde, 0xad}, nil), "u") }},
	{"bytesBase64", func(fs zset, m int) { fs.BytesBase64("x", pick(m, []byte{}, []byte("hi"), nil), "u") }},
}

// TestDifferentialEditedDefValue overwrites Flag.DefValue (as help placeholders
// do) with each candidate text and compares help for every type against
// upstream, so every case of defaultIsZeroValue is exercised, not only the
// natural defaults.
func TestDifferentialEditedDefValue(t *testing.T) {
	for _, c := range zcases {
		for mode := 0; mode < 3; mode++ {
			for _, dv := range []string{"", "0", "false", "<nil>", "[]", "0s", "x", "natural"} {
				up := upstream.NewFlagSet("t", upstream.ContinueOnError)
				c.def(up, mode)
				us := ours.NewFlagSet("t", ours.ContinueOnError)
				c.def(us, mode)
				if dv != "natural" {
					up.Lookup("x").DefValue = dv
					us.Lookup("x").DefValue = dv
				}
				if got, want := us.FlagUsages(), up.FlagUsages(); got != want {
					t.Errorf("%s mode %d DefValue=%q:\n ours     %q\n upstream %q", c.name, mode, dv, got, want)
				}
			}
		}
	}
}

// TestDifferentialZeroDefaultUsage pins, for every typed flag, that help hides
// "(default ...)" for a zero, empty and nil default exactly when upstream does.
func TestDifferentialZeroDefaultUsage(t *testing.T) {
	for _, c := range zcases {
		for mode, label := range []string{"zero", "empty", "non-zero"} {
			up := upstream.NewFlagSet("t", upstream.ContinueOnError)
			c.def(up, mode)
			us := ours.NewFlagSet("t", ours.ContinueOnError)
			c.def(us, mode)
			if got, want := us.FlagUsages(), up.FlagUsages(); got != want {
				t.Errorf("%s %s default:\n ours     %q\n upstream %q", c.name, label, got, want)
			}
		}
	}
}
