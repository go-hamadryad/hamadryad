package pflag

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The key=value map flags of upstream string_to_int.go, string_to_int64.go and
// string_to_string.go.

// mapKind describes the value type of a map[string]T flag with comma-separated
// key=value pairs.
type mapKind[T any] struct {
	name   string
	parse  func(string) (T, error)
	format func(T) string
}

type mapValue[T any] struct {
	value   *map[string]T
	changed bool
	kind    *mapKind[T]
}

func newMapValue[T any](kind *mapKind[T], val map[string]T, p *map[string]T) *mapValue[T] {
	m := &mapValue[T]{value: p, kind: kind}
	*p = val
	return m
}

// parseAll reads "a=1,b=2" (without brackets).
func (m *mapValue[T]) parseAll(val string) (map[string]T, error) {
	ss := strings.Split(val, ",")
	out := make(map[string]T, len(ss))
	for _, pair := range ss {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			return nil, fmt.Errorf("%s must be formatted as key=value", pair)
		}
		v, err := m.kind.parse(kv[1])
		if err != nil {
			return nil, err
		}
		out[kv[0]] = v
	}
	return out, nil
}

// Format: a=1,b=2
func (m *mapValue[T]) Set(val string) error {
	out, err := m.parseAll(val)
	if err != nil {
		return err
	}
	if !m.changed {
		*m.value = out
	} else {
		for k, v := range out {
			(*m.value)[k] = v
		}
	}
	m.changed = true
	return nil
}

func (m *mapValue[T]) Type() string { return m.kind.name }

// String lists the pairs in key order, where upstream follows the map's random
// iteration order; a single pair prints the same.
func (m *mapValue[T]) String() string {
	keys := make([]string, 0, len(*m.value))
	for k := range *m.value {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('[')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(m.kind.format((*m.value)[k]))
	}
	b.WriteByte(']')
	return b.String()
}

func getMapFlag[T any](f *FlagSet, name string, kind *mapKind[T]) (map[string]T, error) {
	val, err := f.getFlagType(name, kind.name)
	if err != nil {
		return map[string]T{}, err
	}
	val = strings.Trim(val, "[]")
	// An empty string would cause an empty map
	if len(val) == 0 {
		return map[string]T{}, nil
	}
	m := mapValue[T]{kind: kind}
	out, err := m.parseAll(val)
	if err != nil {
		return map[string]T{}, err
	}
	return out, nil
}

var (
	stringToIntKind = mapKind[int]{"stringToInt", strconv.Atoi, strconv.Itoa}

	stringToInt64Kind = mapKind[int64]{"stringToInt64", func(s string) (int64, error) {
		return strconv.ParseInt(s, 10, 64)
	}, func(v int64) string { return strconv.FormatInt(v, 10) }}
)

// GetStringToInt return the map[string]int value of a flag with the given name
func (f *FlagSet) GetStringToInt(name string) (map[string]int, error) {
	return getMapFlag(f, name, &stringToIntKind)
}

// StringToIntVar defines a string flag with specified name, default value, and usage string.
// The argument p points to a map[string]int variable in which to store the values of the multiple flags.
// The value of each argument will not try to be separated by comma
func (f *FlagSet) StringToIntVar(p *map[string]int, name string, value map[string]int, usage string) {
	f.VarP(newMapValue(&stringToIntKind, value, p), name, "", usage)
}

// StringToIntVarP is like StringToIntVar, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) StringToIntVarP(p *map[string]int, name, shorthand string, value map[string]int, usage string) {
	f.VarP(newMapValue(&stringToIntKind, value, p), name, shorthand, usage)
}

// StringToInt defines a string flag with specified name, default value, and usage string.
// The return value is the address of a map[string]int variable that stores the value of the flag.
// The value of each argument will not try to be separated by comma
func (f *FlagSet) StringToInt(name string, value map[string]int, usage string) *map[string]int {
	p := map[string]int{}
	f.StringToIntVarP(&p, name, "", value, usage)
	return &p
}

// StringToIntP is like StringToInt, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) StringToIntP(name, shorthand string, value map[string]int, usage string) *map[string]int {
	p := map[string]int{}
	f.StringToIntVarP(&p, name, shorthand, value, usage)
	return &p
}

// GetStringToInt64 return the map[string]int64 value of a flag with the given name
func (f *FlagSet) GetStringToInt64(name string) (map[string]int64, error) {
	return getMapFlag(f, name, &stringToInt64Kind)
}

// StringToInt64Var defines a string flag with specified name, default value, and usage string.
// The argument p point64s to a map[string]int64 variable in which to store the values of the multiple flags.
// The value of each argument will not try to be separated by comma
func (f *FlagSet) StringToInt64Var(p *map[string]int64, name string, value map[string]int64, usage string) {
	f.VarP(newMapValue(&stringToInt64Kind, value, p), name, "", usage)
}

// StringToInt64VarP is like StringToInt64Var, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) StringToInt64VarP(p *map[string]int64, name, shorthand string, value map[string]int64, usage string) {
	f.VarP(newMapValue(&stringToInt64Kind, value, p), name, shorthand, usage)
}

// StringToInt64 defines a string flag with specified name, default value, and usage string.
// The return value is the address of a map[string]int64 variable that stores the value of the flag.
// The value of each argument will not try to be separated by comma
func (f *FlagSet) StringToInt64(name string, value map[string]int64, usage string) *map[string]int64 {
	p := map[string]int64{}
	f.StringToInt64VarP(&p, name, "", value, usage)
	return &p
}

// StringToInt64P is like StringToInt64, but accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) StringToInt64P(name, shorthand string, value map[string]int64, usage string) *map[string]int64 {
	p := map[string]int64{}
	f.StringToInt64VarP(&p, name, shorthand, value, usage)
	return &p
}

// -- stringToString Value
type stringToStringValue struct {
	value   *map[string]string
	changed bool
}

func newStringToStringValue(val map[string]string, p *map[string]string) *stringToStringValue {
	ssv := new(stringToStringValue)
	ssv.value = p
	*ssv.value = val
	return ssv
}

// Set updates the flag value from the given string, adding additional mappings or updating existing ones.
func (s *stringToStringValue) Set(val string) error {
	var ss []string
	n := strings.Count(val, "=")
	switch n {
	case 0:
		return fmt.Errorf("%s must be formatted as key=value", val)
	case 1:
		ss = append(ss, strings.Trim(val, `"`))
	default:
		r := csv.NewReader(strings.NewReader(val))
		var err error
		ss, err = r.Read()
		if err != nil {
			return err
		}
		if _, err := r.Read(); err != io.EOF { //nolint:errorlint // same comparison as upstream
			return fmt.Errorf("must be a single CSV record; quote fields containing newlines")
		}
	}

	out := make(map[string]string, len(ss))
	for _, pair := range ss {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			return fmt.Errorf("%s must be formatted as key=value", pair)
		}
		out[kv[0]] = kv[1]
	}

	// clear out any default flag values
	if !s.changed {
		for k := range *s.value {
			delete(*s.value, k)
		}
	}

	if *s.value == nil {
		*s.value = make(map[string]string, len(out))
	}
	for k, v := range out {
		(*s.value)[k] = v
	}
	s.changed = true
	return nil
}

func (s *stringToStringValue) Type() string { return "stringToString" }

// kStartsWithSpace reports whether the record "k=..." starts with a space;
// an empty key leaves "=" first (DecodeRuneInString yields RuneError, not a space).
func kStartsWithSpace(k string) bool {
	r, _ := utf8.DecodeRuneInString(k)
	return unicode.IsSpace(r)
}

func (s *stringToStringValue) String() string {
	keys := make([]string, 0, len(*s.value))
	for k := range *s.value {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	n := 2
	for _, k := range keys {
		n += len(k) + len((*s.value)[k]) + 2
	}
	var b strings.Builder
	b.Grow(n)
	b.WriteByte('[')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		v := (*s.value)[k]
		// The record k=v is quoted like any CSV field; it holds an "=", so it
		// is never the literal \. and only k can make it start with a space.
		if strings.ContainsAny(k, ",\"\r\n") || strings.ContainsAny(v, ",\"\r\n") || kStartsWithSpace(k) {
			writeQuoted(&b, k, "=", v)
			continue
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(v)
	}
	b.WriteByte(']')
	return b.String()
}

// GetStringToString return the map value of a flag with the given name from f. The returned map shares memory with the
// internal flag value.
func (f *FlagSet) GetStringToString(name string) (map[string]string, error) {
	val, err := f.getFlagValue(name, "stringToString")
	if err != nil {
		return map[string]string{}, err
	}
	fv, ok := val.(*stringToStringValue)
	if !ok {
		panic(fmt.Errorf("illegal state: unspected internal type for stringToString flag '%s'", name))
	}
	return *fv.value, nil
}

// StringToString defines a map flag with specified name, default value, and usage string.
//
// StringToString flags are used to pass key=value pairs to applications. The same flag can be provided more than once
// with all key=value pairs being merged into a final map. Multiple key=value pairs may be provided in a single arg,
// separated by commas. A few simple examples include:
//
//	--arg a=1           -> map[string]string{ "a": "1" }
//	--arg a=1 --arg b=2 -> map[string]string{ "a": "1", "b": "2" }
//	--arg a=1,b=2       -> map[string]string{ "a": "1", "b": "2" }
//	--arg=a=1           -> map[string]string{ "a": "1" }
//
// As a special case, a single key=value pair whose value contains a comma will be interpreted as shown below:
//
//	--arg a=1,2         -> map[string]string{ "a": "1,2" }
//
// Arguments containing multiple '=' characters are parsed as one CSV record.
// Quote the entire key=value field to preserve commas, quotes, or newlines in its value.
func (f *FlagSet) StringToString(name string, value map[string]string, usage string) *map[string]string {
	p := map[string]string{}
	f.StringToStringVarP(&p, name, "", value, usage)
	return &p
}

// StringToStringP is like StringToString, but also accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) StringToStringP(name, shorthand string, value map[string]string, usage string) *map[string]string {
	p := map[string]string{}
	f.StringToStringVarP(&p, name, shorthand, value, usage)
	return &p
}

// StringToStringVar is like StringToString, but also accepts a map pointer argument p which is updated with
// the parsed key-value pairs.
func (f *FlagSet) StringToStringVar(p *map[string]string, name string, value map[string]string, usage string) {
	f.VarP(newStringToStringValue(value, p), name, "", usage)
}

// StringToStringVarP is like StringToStringVar, but also accepts a shorthand letter that can be used after a single dash.
func (f *FlagSet) StringToStringVarP(p *map[string]string, name, shorthand string, value map[string]string, usage string) {
	f.VarP(newStringToStringValue(value, p), name, shorthand, usage)
}
