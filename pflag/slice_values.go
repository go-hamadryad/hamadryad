package pflag

import (
	"strconv"
	"strings"
	"time"
)

// The comma-separated slice flags of upstream int_slice.go, int32_slice.go,
// int64_slice.go, uint_slice.go, float32_slice.go, float64_slice.go,
// duration_slice.go and bool_slice.go. They differ only by the element parser,
// the element printer and the Type name, so one generic Value carries all of
// them; the exported surface stays one function per name, as upstream.

// sliceKind describes one element type.
type sliceKind[T any] struct {
	name   string
	parse  func(string) (T, error)
	format func(T) string
}

type sliceValue[T any] struct {
	value   *[]T
	changed bool
	kind    *sliceKind[T]
}

func newSliceValue[T any](kind *sliceKind[T], val []T, p *[]T) *sliceValue[T] {
	s := &sliceValue[T]{value: p, kind: kind}
	*p = val
	return s
}

// parseAll converts every element of a list, stopping at the first failure.
func (s *sliceValue[T]) parseAll(ss []string) ([]T, error) {
	out := make([]T, len(ss))
	for i, d := range ss {
		v, err := s.kind.parse(d)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// assign stores out: the first Set replaces the default, later ones append.
func (s *sliceValue[T]) assign(out []T) {
	if !s.changed {
		*s.value = out
	} else {
		*s.value = append(*s.value, out...)
	}
	s.changed = true
}

func (s *sliceValue[T]) Set(val string) error {
	out, err := s.parseAll(strings.Split(val, ","))
	if err != nil {
		return err
	}
	s.assign(out)
	return nil
}

func (s *sliceValue[T]) Type() string { return s.kind.name }

func (s *sliceValue[T]) String() string {
	var b strings.Builder
	b.Grow(2 + 4*len(*s.value))
	b.WriteByte('[')
	for i, d := range *s.value {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s.kind.format(d))
	}
	b.WriteByte(']')
	return b.String()
}

func (s *sliceValue[T]) Append(val string) error {
	v, err := s.kind.parse(val)
	if err != nil {
		return err
	}
	*s.value = append(*s.value, v)
	return nil
}

func (s *sliceValue[T]) Replace(val []string) error {
	out, err := s.parseAll(val)
	if err != nil {
		return err
	}
	*s.value = out
	return nil
}

func (s *sliceValue[T]) GetSlice() []string {
	out := make([]string, len(*s.value))
	for i, d := range *s.value {
		out[i] = s.kind.format(d)
	}
	return out
}

// getSliceFlag reads a slice flag back from its printed "[a,b]" text.
func getSliceFlag[T any](f *FlagSet, name string, kind *sliceKind[T]) ([]T, error) {
	val, err := f.getFlagType(name, kind.name)
	if err != nil {
		return []T{}, err
	}
	val = strings.Trim(val, "[]")
	// Empty string would cause a slice with one (empty) entry
	if len(val) == 0 {
		return []T{}, nil
	}
	s := sliceValue[T]{kind: kind}
	out, err := s.parseAll(strings.Split(val, ","))
	if err != nil {
		return []T{}, err
	}
	return out, nil
}

var (
	intSliceKind = sliceKind[int]{"intSlice", strconv.Atoi, strconv.Itoa}

	int32SliceKind = sliceKind[int32]{"int32Slice", func(s string) (int32, error) {
		v, err := strconv.ParseInt(s, 0, 32)
		return int32(v), err
	}, func(v int32) string { return strconv.FormatInt(int64(v), 10) }}

	int64SliceKind = sliceKind[int64]{"int64Slice", func(s string) (int64, error) {
		return strconv.ParseInt(s, 0, 64)
	}, func(v int64) string { return strconv.FormatInt(v, 10) }}

	uintSliceKind = sliceKind[uint]{"uintSlice", func(s string) (uint, error) {
		v, err := strconv.ParseUint(s, 0, 0)
		return uint(v), err
	}, func(v uint) string { return strconv.FormatUint(uint64(v), 10) }}

	// Floats print as %f does, six decimals, as upstream.
	float32SliceKind = sliceKind[float32]{"float32Slice", func(s string) (float32, error) {
		v, err := strconv.ParseFloat(s, 32)
		return float32(v), err
	}, func(v float32) string { return strconv.FormatFloat(float64(v), 'f', 6, 32) }}

	float64SliceKind = sliceKind[float64]{"float64Slice", func(s string) (float64, error) {
		return strconv.ParseFloat(s, 64)
	}, func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }}

	durationSliceKind = sliceKind[time.Duration]{"durationSlice", time.ParseDuration,
		func(v time.Duration) string { return v.String() }}

	boolSliceKind = sliceKind[bool]{"boolSlice", strconv.ParseBool, strconv.FormatBool}
)

// -- boolSlice Value

// boolSliceValue reads its argument as one CSV record with quote characters
// removed and blanks trimmed around each element.
type boolSliceValue struct{ sliceValue[bool] }

var quoteRemover = strings.NewReplacer(`"`, "", `'`, "", "`", "")

// Set converts, and assigns, the comma-separated boolean argument string representation as the []bool value of this flag.
// If Set is called on a flag that already has a []bool assigned, the newly converted values will be appended.
func (s *boolSliceValue) Set(val string) error {
	// Quotes are gone before the CSV reader sees the text, so the only error
	// it can still report is io.EOF, for a text of blank lines, and that is an
	// empty list (FuzzBoolSliceSet holds the claim).
	boolStrSlice, _ := readAsCSV(quoteRemover.Replace(val))
	out := make([]bool, 0, len(boolStrSlice))
	for _, boolStr := range boolStrSlice {
		b, err := strconv.ParseBool(strings.TrimSpace(boolStr))
		if err != nil {
			return err
		}
		out = append(out, b)
	}
	s.assign(out)
	return nil
}

func newBoolSliceValue(val []bool, p *[]bool) *boolSliceValue {
	b := &boolSliceValue{sliceValue[bool]{value: p, kind: &boolSliceKind}}
	*p = val
	return b
}

// GetBoolSlice returns the []bool value of a flag with the given name.
func (f *FlagSet) GetBoolSlice(name string) ([]bool, error) {
	return getSliceFlag(f, name, &boolSliceKind)
}

// BoolSliceVar defines a boolSlice flag with specified name, default value, and usage string.
// The argument p points to a []bool variable in which to store the value of the flag.
func (f *FlagSet) BoolSliceVar(p *[]bool, name string, value []bool, usage string) {
	f.VarP(newBoolSliceValue(value, p), name, "", usage)
}

// BoolSliceVarP is like BoolSliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) BoolSliceVarP(p *[]bool, name, shorthand string, value []bool, usage string) {
	f.VarP(newBoolSliceValue(value, p), name, shorthand, usage)
}

// BoolSlice defines a []bool flag with specified name, default value, and usage string.
// The return value is the address of a []bool variable that stores the value of the flag.
func (f *FlagSet) BoolSlice(name string, value []bool, usage string) *[]bool {
	p := []bool{}
	f.BoolSliceVarP(&p, name, "", value, usage)
	return &p
}

// BoolSliceP is like BoolSlice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) BoolSliceP(name, shorthand string, value []bool, usage string) *[]bool {
	p := []bool{}
	f.BoolSliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- intSlice Value

// GetIntSlice return the []int value of a flag with the given name
func (f *FlagSet) GetIntSlice(name string) ([]int, error) {
	return getSliceFlag(f, name, &intSliceKind)
}

// IntSliceVar defines a intSlice flag with specified name, default value, and usage string.
// The argument p points to a []int variable in which to store the value of the flag.
func (f *FlagSet) IntSliceVar(p *[]int, name string, value []int, usage string) {
	f.VarP(newSliceValue(&intSliceKind, value, p), name, "", usage)
}

// IntSliceVarP is like IntSliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) IntSliceVarP(p *[]int, name, shorthand string, value []int, usage string) {
	f.VarP(newSliceValue(&intSliceKind, value, p), name, shorthand, usage)
}

// IntSlice defines a []int flag with specified name, default value, and usage string.
// The return value is the address of a []int variable that stores the value of the flag.
func (f *FlagSet) IntSlice(name string, value []int, usage string) *[]int {
	p := []int{}
	f.IntSliceVarP(&p, name, "", value, usage)
	return &p
}

// IntSliceP is like IntSlice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) IntSliceP(name, shorthand string, value []int, usage string) *[]int {
	p := []int{}
	f.IntSliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- int32Slice Value

// GetInt32Slice return the []int32 value of a flag with the given name
func (f *FlagSet) GetInt32Slice(name string) ([]int32, error) {
	return getSliceFlag(f, name, &int32SliceKind)
}

// Int32SliceVar defines a int32Slice flag with specified name, default value, and usage string.
// The argument p points to a []int32 variable in which to store the value of the flag.
func (f *FlagSet) Int32SliceVar(p *[]int32, name string, value []int32, usage string) {
	f.VarP(newSliceValue(&int32SliceKind, value, p), name, "", usage)
}

// Int32SliceVarP is like Int32SliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Int32SliceVarP(p *[]int32, name, shorthand string, value []int32, usage string) {
	f.VarP(newSliceValue(&int32SliceKind, value, p), name, shorthand, usage)
}

// Int32Slice defines a []int32 flag with specified name, default value, and usage string.
// The return value is the address of a []int32 variable that stores the value of the flag.
func (f *FlagSet) Int32Slice(name string, value []int32, usage string) *[]int32 {
	p := []int32{}
	f.Int32SliceVarP(&p, name, "", value, usage)
	return &p
}

// Int32SliceP is like Int32Slice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Int32SliceP(name, shorthand string, value []int32, usage string) *[]int32 {
	p := []int32{}
	f.Int32SliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- int64Slice Value

// GetInt64Slice return the []int64 value of a flag with the given name
func (f *FlagSet) GetInt64Slice(name string) ([]int64, error) {
	return getSliceFlag(f, name, &int64SliceKind)
}

// Int64SliceVar defines a int64Slice flag with specified name, default value, and usage string.
// The argument p points to a []int64 variable in which to store the value of the flag.
func (f *FlagSet) Int64SliceVar(p *[]int64, name string, value []int64, usage string) {
	f.VarP(newSliceValue(&int64SliceKind, value, p), name, "", usage)
}

// Int64SliceVarP is like Int64SliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Int64SliceVarP(p *[]int64, name, shorthand string, value []int64, usage string) {
	f.VarP(newSliceValue(&int64SliceKind, value, p), name, shorthand, usage)
}

// Int64Slice defines a []int64 flag with specified name, default value, and usage string.
// The return value is the address of a []int64 variable that stores the value of the flag.
func (f *FlagSet) Int64Slice(name string, value []int64, usage string) *[]int64 {
	p := []int64{}
	f.Int64SliceVarP(&p, name, "", value, usage)
	return &p
}

// Int64SliceP is like Int64Slice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Int64SliceP(name, shorthand string, value []int64, usage string) *[]int64 {
	p := []int64{}
	f.Int64SliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- uintSlice Value

// GetUintSlice returns the []uint value of a flag with the given name.
func (f *FlagSet) GetUintSlice(name string) ([]uint, error) {
	return getSliceFlag(f, name, &uintSliceKind)
}

// UintSliceVar defines a uintSlice flag with specified name, default value, and usage string.
// The argument p points to a []uint variable in which to store the value of the flag.
func (f *FlagSet) UintSliceVar(p *[]uint, name string, value []uint, usage string) {
	f.VarP(newSliceValue(&uintSliceKind, value, p), name, "", usage)
}

// UintSliceVarP is like UintSliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) UintSliceVarP(p *[]uint, name, shorthand string, value []uint, usage string) {
	f.VarP(newSliceValue(&uintSliceKind, value, p), name, shorthand, usage)
}

// UintSlice defines a []uint flag with specified name, default value, and usage string.
// The return value is the address of a []uint variable that stores the value of the flag.
func (f *FlagSet) UintSlice(name string, value []uint, usage string) *[]uint {
	p := []uint{}
	f.UintSliceVarP(&p, name, "", value, usage)
	return &p
}

// UintSliceP is like UintSlice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) UintSliceP(name, shorthand string, value []uint, usage string) *[]uint {
	p := []uint{}
	f.UintSliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- float32Slice Value

// GetFloat32Slice return the []float32 value of a flag with the given name
func (f *FlagSet) GetFloat32Slice(name string) ([]float32, error) {
	return getSliceFlag(f, name, &float32SliceKind)
}

// Float32SliceVar defines a float32Slice flag with specified name, default value, and usage string.
// The argument p points to a []float32 variable in which to store the value of the flag.
func (f *FlagSet) Float32SliceVar(p *[]float32, name string, value []float32, usage string) {
	f.VarP(newSliceValue(&float32SliceKind, value, p), name, "", usage)
}

// Float32SliceVarP is like Float32SliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Float32SliceVarP(p *[]float32, name, shorthand string, value []float32, usage string) {
	f.VarP(newSliceValue(&float32SliceKind, value, p), name, shorthand, usage)
}

// Float32Slice defines a []float32 flag with specified name, default value, and usage string.
// The return value is the address of a []float32 variable that stores the value of the flag.
func (f *FlagSet) Float32Slice(name string, value []float32, usage string) *[]float32 {
	p := []float32{}
	f.Float32SliceVarP(&p, name, "", value, usage)
	return &p
}

// Float32SliceP is like Float32Slice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Float32SliceP(name, shorthand string, value []float32, usage string) *[]float32 {
	p := []float32{}
	f.Float32SliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- float64Slice Value

// GetFloat64Slice return the []float64 value of a flag with the given name
func (f *FlagSet) GetFloat64Slice(name string) ([]float64, error) {
	return getSliceFlag(f, name, &float64SliceKind)
}

// Float64SliceVar defines a float64Slice flag with specified name, default value, and usage string.
// The argument p points to a []float64 variable in which to store the value of the flag.
func (f *FlagSet) Float64SliceVar(p *[]float64, name string, value []float64, usage string) {
	f.VarP(newSliceValue(&float64SliceKind, value, p), name, "", usage)
}

// Float64SliceVarP is like Float64SliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Float64SliceVarP(p *[]float64, name, shorthand string, value []float64, usage string) {
	f.VarP(newSliceValue(&float64SliceKind, value, p), name, shorthand, usage)
}

// Float64Slice defines a []float64 flag with specified name, default value, and usage string.
// The return value is the address of a []float64 variable that stores the value of the flag.
func (f *FlagSet) Float64Slice(name string, value []float64, usage string) *[]float64 {
	p := []float64{}
	f.Float64SliceVarP(&p, name, "", value, usage)
	return &p
}

// Float64SliceP is like Float64Slice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) Float64SliceP(name, shorthand string, value []float64, usage string) *[]float64 {
	p := []float64{}
	f.Float64SliceVarP(&p, name, shorthand, value, usage)
	return &p
}

// -- durationSlice Value

// GetDurationSlice returns the []time.Duration value of a flag with the given name
func (f *FlagSet) GetDurationSlice(name string) ([]time.Duration, error) {
	return getSliceFlag(f, name, &durationSliceKind)
}

// DurationSliceVar defines a durationSlice flag with specified name, default value, and usage string.
// The argument p points to a []time.Duration variable in which to store the value of the flag.
func (f *FlagSet) DurationSliceVar(p *[]time.Duration, name string, value []time.Duration, usage string) {
	f.VarP(newSliceValue(&durationSliceKind, value, p), name, "", usage)
}

// DurationSliceVarP is like DurationSliceVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) DurationSliceVarP(p *[]time.Duration, name, shorthand string, value []time.Duration, usage string) {
	f.VarP(newSliceValue(&durationSliceKind, value, p), name, shorthand, usage)
}

// DurationSlice defines a []time.Duration flag with specified name, default value, and usage string.
// The return value is the address of a []time.Duration variable that stores the value of the flag.
func (f *FlagSet) DurationSlice(name string, value []time.Duration, usage string) *[]time.Duration {
	p := []time.Duration{}
	f.DurationSliceVarP(&p, name, "", value, usage)
	return &p
}

// DurationSliceP is like DurationSlice, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) DurationSliceP(name, shorthand string, value []time.Duration, usage string) *[]time.Duration {
	p := []time.Duration{}
	f.DurationSliceVarP(&p, name, shorthand, value, usage)
	return &p
}
