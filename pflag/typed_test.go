package pflag

import (
	"fmt"
	"io"
	"reflect"
	"testing"
	"time"
)

// deref returns what a *T points to.
func deref(p any) any { return reflect.ValueOf(p).Elem().Interface() }

type numRow struct {
	typ  string
	defs func(fs *FlagSet) []any // four flags n0..n3 with defaults 1..4; n1 and n3 have shorthands b and d
	get  func(fs *FlagSet, name string) (any, error)
	good string
	want any
	text string // the text of want
	bad  string // refused by the type's range or syntax
	msg  string // the refusal
}

func numRows() []numRow {
	const intMsg, uintMsg, floatMsg = "must be an integer", "must be a non-negative integer", "must be a number"
	return []numRow{
		{"int8", func(fs *FlagSet) []any {
			var a, b int8
			fs.Int8Var(&a, "n0", 1, "")
			fs.Int8VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Int8("n2", 3, ""), fs.Int8P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetInt8(n) }, "-128", int8(-128), "-128", "128", intMsg},
		{"int16", func(fs *FlagSet) []any {
			var a, b int16
			fs.Int16Var(&a, "n0", 1, "")
			fs.Int16VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Int16("n2", 3, ""), fs.Int16P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetInt16(n) }, "32767", int16(32767), "32767", "32768", intMsg},
		{"int32", func(fs *FlagSet) []any {
			var a, b int32
			fs.Int32Var(&a, "n0", 1, "")
			fs.Int32VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Int32("n2", 3, ""), fs.Int32P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetInt32(n) }, "-0x80000000", int32(-2147483648), "-2147483648", "2147483648", intMsg},
		{"int64", func(fs *FlagSet) []any {
			var a, b int64
			fs.Int64Var(&a, "n0", 1, "")
			fs.Int64VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Int64("n2", 3, ""), fs.Int64P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetInt64(n) }, "9223372036854775807", int64(9223372036854775807), "9223372036854775807", "9223372036854775808", intMsg},
		{"uint", func(fs *FlagSet) []any {
			var a, b uint
			fs.UintVar(&a, "n0", 1, "")
			fs.UintVarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Uint("n2", 3, ""), fs.UintP("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetUint(n) }, "0b101", uint(5), "5", "-1", uintMsg},
		{"uint8", func(fs *FlagSet) []any {
			var a, b uint8
			fs.Uint8Var(&a, "n0", 1, "")
			fs.Uint8VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Uint8("n2", 3, ""), fs.Uint8P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetUint8(n) }, "255", uint8(255), "255", "256", uintMsg},
		{"uint16", func(fs *FlagSet) []any {
			var a, b uint16
			fs.Uint16Var(&a, "n0", 1, "")
			fs.Uint16VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Uint16("n2", 3, ""), fs.Uint16P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetUint16(n) }, "65535", uint16(65535), "65535", "65536", uintMsg},
		{"uint32", func(fs *FlagSet) []any {
			var a, b uint32
			fs.Uint32Var(&a, "n0", 1, "")
			fs.Uint32VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Uint32("n2", 3, ""), fs.Uint32P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetUint32(n) }, "4294967295", uint32(4294967295), "4294967295", "4294967296", uintMsg},
		{"uint64", func(fs *FlagSet) []any {
			var a, b uint64
			fs.Uint64Var(&a, "n0", 1, "")
			fs.Uint64VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Uint64("n2", 3, ""), fs.Uint64P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetUint64(n) }, "18446744073709551615", uint64(18446744073709551615), "18446744073709551615", "18446744073709551616", uintMsg},
		{"float32", func(fs *FlagSet) []any {
			var a, b float32
			fs.Float32Var(&a, "n0", 1, "")
			fs.Float32VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Float32("n2", 3, ""), fs.Float32P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetFloat32(n) }, "0.1", float32(0.1), "0.1", "1e39", floatMsg},
		{"float64", func(fs *FlagSet) []any {
			var a, b float64
			fs.Float64Var(&a, "n0", 1, "")
			fs.Float64VarP(&b, "n1", "b", 2, "")
			return []any{&a, &b, fs.Float64("n2", 3, ""), fs.Float64P("n3", "d", 4, "")}
		}, func(fs *FlagSet, n string) (any, error) { return fs.GetFloat64(n) }, "1e300", float64(1e300), "1e+300", "1e400", floatMsg},
	}
}

func TestNumericFlags(t *testing.T) {
	for _, r := range numRows() {
		fs := quiet()
		ptrs := r.defs(fs)
		for i, p := range ptrs {
			f := fs.Lookup(fmt.Sprintf("n%d", i))
			if f == nil || fmt.Sprint(deref(p)) != fmt.Sprint(i+1) || f.DefValue != fmt.Sprint(i+1) || f.Value.Type() != r.typ ||
				f.Shorthand != []string{"", "b", "", "d"}[i] || f.NoOptDefVal != "" {
				t.Errorf("%s: flag %d = %+v, value %v", r.typ, i, f, deref(p))
			}
		}
		if err := fs.Parse([]string{"--n0=" + r.good, "-b", r.good}); err != nil {
			t.Errorf("%s: Parse(%q) = %v", r.typ, r.good, err)
		}
		if deref(ptrs[0]) != r.want || deref(ptrs[1]) != r.want || fs.Lookup("n0").Value.String() != r.text {
			t.Errorf("%s: parsed %v %v, text %q, want %v %q", r.typ, deref(ptrs[0]), deref(ptrs[1]), fs.Lookup("n0").Value.String(), r.want, r.text)
		}
		if got, err := r.get(fs, "n0"); err != nil || got != r.want {
			t.Errorf("%s: Get = %v, %v, want %v", r.typ, got, err, r.want)
		}
		// a refused text names the type's rule and leaves the value as it was
		wantErr(t, r.typ+" bad", fs.Set("n2", r.bad), fmt.Sprintf(`invalid argument %q for "--n2" flag: %s`, r.bad, r.msg))
		wantErr(t, r.typ+" word", fs.Set("n2", "word"), `invalid argument "word" for "--n2" flag: `+r.msg)
		if fmt.Sprint(deref(ptrs[2])) != "3" {
			t.Errorf("%s: a refused Set changed the value to %v", r.typ, deref(ptrs[2]))
		}
		// getters refuse a flag of another type, a missing flag, and a Value whose text is not a number
		fs.String("str", "s", "")
		got, err := r.get(fs, "str")
		wantErr(t, r.typ+" wrong type", err, "trying to get "+r.typ+" value of flag of type string")
		if fmt.Sprint(got) != "0" {
			t.Errorf("%s: Get of the wrong type = %v", r.typ, got)
		}
		_, err = r.get(fs, "nope")
		wantErr(t, r.typ+" missing", err, `flag "nope" does not exist`)
		fs.Var(&typeNamed{plainValue{s: r.bad}, r.typ}, "liar", "")
		if got, err := r.get(fs, "liar"); err == nil || fmt.Sprint(got) != "0" {
			t.Errorf("%s: Get of unparsable text = %v, %v", r.typ, got, err)
		}
	}
}

type sliceRow struct {
	typ   string
	flag  func(fs *FlagSet, name string, def string) any // defines name with the default parsed from def
	get   func(fs *FlagSet, name string) (any, error)
	set   string // a first Set
	set2  string // a second one, appended
	want1 any
	want2 any
	text  string // the text after both
	bad   string // refused by the element parser
	elems []string
	empty any
}

func sliceRows() []sliceRow {
	return []sliceRow{
		{"intSlice", func(fs *FlagSet, n, _ string) any { return fs.IntSlice(n, []int{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetIntSlice(n) },
			"1,16", "-3", []int{1, 16}, []int{1, 16, -3}, "[1,16,-3]", "1,x", []string{"1", "16", "-3"}, []int{}},
		{"int32Slice", func(fs *FlagSet, n, _ string) any { return fs.Int32SliceP(n, "", []int32{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetInt32Slice(n) },
			"2147483647,-2", "0x3", []int32{2147483647, -2}, []int32{2147483647, -2, 3}, "[2147483647,-2,3]", "2147483648", []string{"2147483647", "-2", "3"}, []int32{}},
		{"int64Slice", func(fs *FlagSet, n, _ string) any { return fs.Int64Slice(n, []int64{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetInt64Slice(n) },
			"9223372036854775807", "-1,2", []int64{9223372036854775807}, []int64{9223372036854775807, -1, 2}, "[9223372036854775807,-1,2]", "9223372036854775808", []string{"9223372036854775807", "-1", "2"}, []int64{}},
		{"uintSlice", func(fs *FlagSet, n, _ string) any { return fs.UintSlice(n, []uint{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetUintSlice(n) },
			"0b11,4", "5", []uint{3, 4}, []uint{3, 4, 5}, "[3,4,5]", "-1", []string{"3", "4", "5"}, []uint{}},
		{"float32Slice", func(fs *FlagSet, n, _ string) any { return fs.Float32Slice(n, []float32{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetFloat32Slice(n) },
			"1.5,0.1", "-2", []float32{1.5, 0.1}, []float32{1.5, 0.1, -2}, "[1.500000,0.100000,-2.000000]", "1e39", []string{"1.500000", "0.100000", "-2.000000"}, []float32{}},
		{"float64Slice", func(fs *FlagSet, n, _ string) any { return fs.Float64Slice(n, []float64{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetFloat64Slice(n) },
			"1.5,2e10", "-2", []float64{1.5, 2e10}, []float64{1.5, 2e10, -2}, "[1.500000,20000000000.000000,-2.000000]", "1e400", []string{"1.500000", "20000000000.000000", "-2.000000"}, []float64{}},
		{"durationSlice", func(fs *FlagSet, n, _ string) any { return fs.DurationSlice(n, []time.Duration{9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetDurationSlice(n) },
			"1s,2m", "1h", []time.Duration{time.Second, 2 * time.Minute}, []time.Duration{time.Second, 2 * time.Minute, time.Hour}, "[1s,2m0s,1h0m0s]", "5", []string{"1s", "2m0s", "1h0m0s"}, []time.Duration{}},
		{"boolSlice", func(fs *FlagSet, n, _ string) any { return fs.BoolSlice(n, []bool{true}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetBoolSlice(n) },
			"t, false", "0", []bool{true, false}, []bool{true, false, false}, "[true,false,false]", "x", []string{"true", "false", "false"}, []bool{}},
	}
}

func TestSliceFlags(t *testing.T) {
	for _, r := range sliceRows() {
		fs := quiet()
		p := r.flag(fs, "s", "")
		f := fs.Lookup("s")
		if f.Value.Type() != r.typ || f.Shorthand != "" || f.NoOptDefVal != "" {
			t.Errorf("%s: flag = %+v", r.typ, f)
		}
		if got, err := r.get(fs, "s"); err != nil || fmt.Sprint(got) != fmt.Sprint(deref(p)) {
			t.Errorf("%s: Get of the default = %v, %v, want %v", r.typ, got, err, deref(p))
		}
		// the first Set replaces the default, the next ones append
		if err := f.Value.Set(r.set); err != nil || !reflect.DeepEqual(deref(p), r.want1) {
			t.Errorf("%s: Set(%q) = %v, value %v, want %v", r.typ, r.set, err, deref(p), r.want1)
		}
		if err := f.Value.Set(r.set2); err != nil || !reflect.DeepEqual(deref(p), r.want2) {
			t.Errorf("%s: Set(%q) = %v, value %v, want %v", r.typ, r.set2, err, deref(p), r.want2)
		}
		if f.Value.String() != r.text {
			t.Errorf("%s: String = %q, want %q", r.typ, f.Value.String(), r.text)
		}
		if got, err := r.get(fs, "s"); err != nil || !reflect.DeepEqual(got, r.want2) {
			t.Errorf("%s: Get = %v, %v, want %v", r.typ, got, err, r.want2)
		}
		before := fmt.Sprint(deref(p))
		if err := f.Value.Set(r.bad); err == nil || fmt.Sprint(deref(p)) != before {
			t.Errorf("%s: Set(%q) = %v, value %v", r.typ, r.bad, err, deref(p))
		}
		sv := f.Value.(SliceValue)
		if r.elems != nil {
			wantStrings(t, r.typ+" GetSlice", sv.GetSlice(), r.elems...)
			if err := sv.Replace(r.elems); err != nil || !reflect.DeepEqual(deref(p), r.want2) {
				t.Errorf("%s: Replace(%q) = %v, value %v", r.typ, r.elems, err, deref(p))
			}
			if err := sv.Append(r.elems[0]); err != nil || reflect.ValueOf(deref(p)).Len() != 4 {
				t.Errorf("%s: Append = %v, value %v", r.typ, err, deref(p))
			}
		}
		// a refused Replace or Append keeps the value
		before = fmt.Sprint(deref(p))
		if err := sv.Replace([]string{r.bad}); err == nil || fmt.Sprint(deref(p)) != before {
			t.Errorf("%s: Replace(%q) = %v, value %v", r.typ, r.bad, err, deref(p))
		}
		if err := sv.Append(r.bad); err == nil || fmt.Sprint(deref(p)) != before {
			t.Errorf("%s: Append(%q) = %v, value %v", r.typ, r.bad, err, deref(p))
		}
		// an empty slice prints as [] and reads back empty, not as one empty element
		if err := sv.Replace(nil); err != nil || f.Value.String() != "[]" {
			t.Errorf("%s: empty = %v, %q", r.typ, err, f.Value.String())
		}
		if got, err := r.get(fs, "s"); err != nil || !reflect.DeepEqual(got, r.empty) {
			t.Errorf("%s: Get of an empty slice = %#v, %v", r.typ, got, err)
		}
		// getters refuse another type, a missing flag, and unparsable text
		fs.String("str", "s", "")
		got, err := r.get(fs, "str")
		wantErr(t, r.typ+" wrong type", err, "trying to get "+r.typ+" value of flag of type string")
		if !reflect.DeepEqual(got, r.empty) {
			t.Errorf("%s: Get of the wrong type = %#v", r.typ, got)
		}
		_, err = r.get(fs, "nope")
		wantErr(t, r.typ+" missing", err, `flag "nope" does not exist`)
		fs.Var(&typeNamed{plainValue{s: "[" + r.bad + "]"}, r.typ}, "liar", "")
		if got, err := r.get(fs, "liar"); err == nil || !reflect.DeepEqual(got, r.empty) {
			t.Errorf("%s: Get of unparsable text = %#v, %v", r.typ, got, err)
		}
	}
}

func TestSliceFlagForms(t *testing.T) {
	fs := quiet()
	// each flag has its own variable: the default text is read at first use,
	// so two flags sharing one variable would both show the later default
	var a, a2 []int
	var b, b2 []int32
	fs.IntSliceVar(&a, "a", []int{1}, "")
	fs.IntSliceVarP(&a2, "a2", "x", []int{2}, "")
	fs.Int32SliceVar(&b, "b", []int32{3}, "")
	fs.Int32SliceVarP(&b2, "b2", "y", []int32{4}, "")
	var i64, i64b []int64
	fs.Int64SliceVar(&i64, "c", []int64{5}, "")
	fs.Int64SliceVarP(&i64b, "c2", "z", []int64{6}, "")
	var u, ub []uint
	fs.UintSliceVar(&u, "d", []uint{7}, "")
	fs.UintSliceVarP(&ub, "d2", "w", []uint{8}, "")
	var f32, f32b []float32
	fs.Float32SliceVar(&f32, "e", []float32{1}, "")
	fs.Float32SliceVarP(&f32b, "e2", "v", []float32{2}, "")
	var f64, f64b []float64
	fs.Float64SliceVar(&f64, "f", []float64{1}, "")
	fs.Float64SliceVarP(&f64b, "f2", "u", []float64{2}, "")
	var d, db []time.Duration
	fs.DurationSliceVar(&d, "g", []time.Duration{1}, "")
	fs.DurationSliceVarP(&db, "g2", "t", []time.Duration{2}, "")
	var bl, blb []bool
	fs.BoolSliceVar(&bl, "h", []bool{true}, "")
	fs.BoolSliceVarP(&blb, "h2", "s", []bool{false}, "")
	fs.IntSliceP("p", "p", []int{3}, "")
	fs.Int32SliceP("q", "q", []int32{3}, "")
	fs.Int64SliceP("r", "r", []int64{3}, "")
	fs.UintSliceP("k", "k", []uint{3}, "")
	fs.Float32SliceP("l", "l", []float32{3}, "")
	fs.Float64SliceP("m", "m", []float64{3}, "")
	fs.DurationSliceP("n", "n", []time.Duration{3}, "")
	fs.BoolSliceP("o", "o", []bool{true}, "")
	want := map[string]string{"a": "[1]", "a2": "[2]", "b": "[3]", "b2": "[4]", "c": "[5]", "c2": "[6]", "d": "[7]", "d2": "[8]",
		"e": "[1.000000]", "e2": "[2.000000]", "f": "[1.000000]", "f2": "[2.000000]", "g": "[1ns]", "g2": "[2ns]", "h": "[true]", "h2": "[false]",
		"p": "[3]", "q": "[3]", "r": "[3]", "k": "[3]", "l": "[3.000000]", "m": "[3.000000]", "n": "[3ns]", "o": "[true]"}
	for name, text := range want {
		fl := fs.Lookup(name)
		if fl == nil || fl.DefValue != text {
			t.Errorf("flag %s = %+v, want default %s", name, fl, text)
		}
	}
	for _, sh := range []string{"x", "y", "z", "w", "v", "u", "t", "s", "p", "q", "r", "k", "l", "m", "n", "o"} {
		if fs.ShorthandLookup(sh) == nil {
			t.Errorf("shorthand %s not registered", sh)
		}
	}
	if err := fs.Parse([]string{"-x", "5", "-p", "6", "-o", "false", "--h=t,f"}); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(a2) != "[5]" || fmt.Sprint(a) != "[1]" {
		t.Errorf("a2 = %v, a = %v", a2, a)
	}
}

func TestBoolSliceCSV(t *testing.T) {
	fresh := quiet()
	q := fresh.BoolSlice("b", nil, "")
	if err := fresh.Set("b", `"true",'f'`); err != nil || fmt.Sprint(*q) != "[true false]" {
		t.Errorf("quotes: %v, %v", err, *q)
	}
	if err := fresh.Set("b", "\n"); err != nil || fmt.Sprint(*q) != "[true false]" {
		t.Errorf("a blank line must add nothing: %v, %v", err, *q)
	}
	if err := fresh.Set("b", "t, f"); err != nil || fmt.Sprint(*q) != "[true false true false]" {
		t.Errorf("blanks: %v, %v", err, *q)
	}
	// a stray quote cannot reach the CSV reader: it is removed first
	if err := fresh.Set("b", "t,f\"\"x\"y"); err == nil || fmt.Sprint(*q) != "[true false true false]" {
		t.Errorf("a quote inside a word: %v, %v", err, *q)
	}
	if err := fresh.Set("b", "t,\n,f,,"); err == nil {
		t.Errorf("a blank element was accepted")
	}
}

// FuzzBoolSliceSet holds the claim boolSliceValue.Set relies on: once quote
// characters are removed, the CSV reader reports nothing but the end of input.
func FuzzBoolSliceSet(f *testing.F) {
	for _, s := range []string{"", "\n", "t,f", `"a`, "a\"b", "'", "`", "\r\n", "a,\"b\nc\"", "\x00", "\xff,\xfe", " , ", "t\n\nf", "#", "\\.", "a\rb"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if _, err := readAsCSV(quoteRemover.Replace(s)); err != nil && err != io.EOF {
			t.Fatalf("readAsCSV(%q) = %v", s, err)
		}
		var p []bool
		_ = newBoolSliceValue(nil, &p).Set(s) // must not panic
	})
}

type mapRow struct {
	typ   string
	flag  func(fs *FlagSet) any
	get   func(fs *FlagSet, name string) (any, error)
	set   string
	want1 any
	set2  string
	want2 any
	text  string
	bad   string // refused by the value parser
}

func mapRows() []mapRow {
	return []mapRow{
		{"stringToInt", func(fs *FlagSet) any { return fs.StringToInt("m", map[string]int{"d": 9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetStringToInt(n) },
			"a=1,b=2", map[string]int{"a": 1, "b": 2}, "c=3", map[string]int{"a": 1, "b": 2, "c": 3}, "[a=1,b=2,c=3]", "a=x"},
		{"stringToInt64", func(fs *FlagSet) any { return fs.StringToInt64("m", map[string]int64{"d": 9}, "") },
			func(fs *FlagSet, n string) (any, error) { return fs.GetStringToInt64(n) },
			"a=9223372036854775807", map[string]int64{"a": 9223372036854775807}, "b=-1", map[string]int64{"a": 9223372036854775807, "b": -1}, "[a=9223372036854775807,b=-1]", "a=9223372036854775808"},
	}
}

func TestStringToNumberFlags(t *testing.T) {
	for _, r := range mapRows() {
		fs := quiet()
		p := r.flag(fs)
		f := fs.Lookup("m")
		if f.Value.Type() != r.typ || f.DefValue != "[d=9]" {
			t.Errorf("%s: flag = %+v", r.typ, f)
		}
		if err := f.Value.Set(r.set); err != nil || !reflect.DeepEqual(deref(p), r.want1) {
			t.Errorf("%s: Set = %v, value %v", r.typ, err, deref(p))
		}
		if err := f.Value.Set(r.set2); err != nil || !reflect.DeepEqual(deref(p), r.want2) || f.Value.String() != r.text {
			t.Errorf("%s: second Set = %v, value %v, text %q", r.typ, err, deref(p), f.Value.String())
		}
		if got, err := r.get(fs, "m"); err != nil || !reflect.DeepEqual(got, r.want2) {
			t.Errorf("%s: Get = %v, %v", r.typ, got, err)
		}
		// a panic here is an assertion failure of its own: the guard must refuse, not crash
		for _, c := range [][2]string{{"a", "a"}, {"", ""}, {"a=1,b", "b"}} {
			var err error
			if v := panics(func() { err = f.Value.Set(c[0]) }); v != nil {
				t.Errorf("%s: Set(%q) panicked: %v", r.typ, c[0], v)
				continue
			}
			wantErr(t, r.typ+" no key=value in "+c[0], err, c[1]+" must be formatted as key=value")
		}
		if err := f.Value.Set(r.bad); err == nil || !reflect.DeepEqual(deref(p), r.want2) {
			t.Errorf("%s: Set(%q) = %v, value %v", r.typ, r.bad, err, deref(p))
		}
		// a value with an equal sign of its own keeps it for the parser to refuse
		if err := f.Value.Set("a=1=2"); err == nil {
			t.Errorf("%s: a=1=2 accepted", r.typ)
		}
		got, err := r.get(fs, "nope")
		wantErr(t, r.typ+" missing", err, `flag "nope" does not exist`)
		if fmt.Sprint(got) != "map[]" {
			t.Errorf("%s: Get of a missing flag = %v", r.typ, got)
		}
		fs.String("str", "s", "")
		_, err = r.get(fs, "str")
		wantErr(t, r.typ+" wrong type", err, "trying to get "+r.typ+" value of flag of type string")
		fs.Var(&typeNamed{plainValue{s: "[" + r.bad + "]"}, r.typ}, "liar", "")
		if got, err := r.get(fs, "liar"); err == nil || fmt.Sprint(got) != "map[]" {
			t.Errorf("%s: Get of unparsable text = %v, %v", r.typ, got, err)
		}
		fs.Var(&typeNamed{plainValue{s: "[]"}, r.typ}, "blank", "")
		if got, err := r.get(fs, "blank"); err != nil || fmt.Sprint(got) != "map[]" || got == nil {
			t.Errorf("%s: Get of [] = %#v, %v", r.typ, got, err)
		}
	}
}

func TestStringToNumberForms(t *testing.T) {
	fs := quiet()
	var a, a2 map[string]int
	fs.StringToIntVar(&a, "a", map[string]int{"k": 1}, "")
	fs.StringToIntVarP(&a2, "b", "x", map[string]int{"k": 2}, "")
	fs.StringToIntP("c", "y", map[string]int{"k": 3}, "")
	var b, b2 map[string]int64
	fs.StringToInt64Var(&b, "d", map[string]int64{"k": 4}, "")
	fs.StringToInt64VarP(&b2, "e", "z", map[string]int64{"k": 5}, "")
	fs.StringToInt64P("f", "w", map[string]int64{"k": 6}, "")
	for i, name := range []string{"a", "b", "c", "d", "e", "f"} {
		if fl := fs.Lookup(name); fl == nil || fl.DefValue != fmt.Sprintf("[k=%d]", i+1) {
			t.Errorf("flag %s = %+v", name, fl)
		}
	}
	for _, sh := range []string{"x", "y", "z", "w"} {
		if fs.ShorthandLookup(sh) == nil {
			t.Errorf("shorthand %s not registered", sh)
		}
	}
	// the text lists the pairs in key order
	m := map[string]int{}
	fs2 := quiet()
	fs2.StringToIntVar(&m, "m", map[string]int{"b": 2, "a": 1, "c": 3}, "")
	if got := fs2.Lookup("m").Value.String(); got != "[a=1,b=2,c=3]" {
		t.Errorf("String = %q", got)
	}
}

func TestStringToStringFlag(t *testing.T) {
	fs := quiet()
	p := fs.StringToString("m", map[string]string{"d": "9"}, "")
	var q map[string]string
	fs.StringToStringVar(&q, "n", map[string]string{"e": "1"}, "")
	var r map[string]string
	fs.StringToStringVarP(&r, "o", "x", nil, "")
	fs.StringToStringP("s", "y", map[string]string{"z": ""}, "")
	f := fs.Lookup("m")
	if f.Value.Type() != "stringToString" || f.DefValue != "[d=9]" || fs.Lookup("n").DefValue != "[e=1]" || fs.Lookup("o").DefValue != "[]" ||
		fs.Lookup("o").Shorthand != "x" || fs.Lookup("s").Shorthand != "y" || fs.Lookup("s").DefValue != "[z=]" {
		t.Errorf("flags: %+v %+v", f, fs.Lookup("o"))
	}
	for _, c := range []struct {
		in   string
		want string
		err  string
	}{
		{"a=1", "map[a:1]", ""},
		{"a=1,2", "map[a:1,2]", ""},
		{`"a=1"`, "map[a:1]", ""},
		{"a=1,b=2", "map[a:1 b:2]", ""},
		{"a=b=c", "map[a:b=c]", ""},
		{`"a=first,second=value"`, "map[a:first,second=value]", ""},
		{"a=1,b=2=3", "map[a:1 b:2=3]", ""},
		{"x", "", "x must be formatted as key=value"},
		{"", "", " must be formatted as key=value"},
		{"a=1,b=2,c", "", "c must be formatted as key=value"},
		{"a=1\nb=2,c=3", "", "must be a single CSV record; quote fields containing newlines"},
		{`a=1,b="x`, "", `parse error on line 1, column 7: bare " in non-quoted-field`},
		{"a=1,b=2\n", "map[a:1 b:2]", ""},
	} {
		fs := quiet()
		p := fs.StringToString("m", map[string]string{"d": "9"}, "")
		var err error
		if v := panics(func() { err = fs.Set("m", c.in) }); v != nil {
			t.Errorf("Set(%q) panicked: %v", c.in, v)
			continue
		}
		if c.err != "" {
			if got := errText(err); got != `invalid argument `+fmt.Sprintf("%q", c.in)+` for "--m" flag: `+c.err {
				t.Errorf("Set(%q) error %q", c.in, got)
			}
			if fmt.Sprint(*p) != "map[d:9]" {
				t.Errorf("Set(%q) changed the map to %v", c.in, *p)
			}
			continue
		}
		if err != nil || fmt.Sprint(*p) != c.want {
			t.Errorf("Set(%q) = %v, value %v, want %s", c.in, err, *p, c.want)
		}
	}
	// the default is cleared by the first Set only, later Sets add or replace
	if err := fs.Set("m", "a=1"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Set("m", "b=2,a=3"); err != nil || fmt.Sprint(*p) != "map[a:3 b:2]" {
		t.Errorf("second Set = %v, %v", err, *p)
	}
	if got := f.Value.String(); got != "[a=3,b=2]" {
		t.Errorf("String = %q", got)
	}
	// a map with a comma or quote in a value is quoted like a CSV field, in key order
	fq := quiet()
	fq.StringToString("m", map[string]string{"b": "x,y", "a": `q"r`, "c": "z"}, "")
	if got := fq.Lookup("m").Value.String(); got != `["a=q""r","b=x,y",c=z]` {
		t.Errorf("String = %q", got)
	}
	// a nil map is made on the first Set
	if err := fs.Set("o", "k=v"); err != nil || fmt.Sprint(r) != "map[k:v]" {
		t.Errorf("Set on a nil map = %v, %v", err, r)
	}
	if got, err := fs.GetStringToString("m"); err != nil || fmt.Sprint(got) != "map[a:3 b:2]" {
		t.Errorf("Get = %v, %v", got, err)
	}
	fs.String("str", "", "")
	for _, name := range []string{"nope", "str"} {
		var got map[string]string
		var err error
		if v := panics(func() { got, err = fs.GetStringToString(name) }); v != nil {
			t.Errorf("Get of %q panicked: %v", name, v)
			continue
		}
		if err == nil || got == nil || len(got) != 0 {
			t.Errorf("Get of %q = %#v, %v", name, got, err)
		}
	}
	// a Value that claims the type without being one is a programming error, as upstream
	fs.Var(&typeNamed{plainValue{}, "stringToString"}, "liar", "")
	if v := panics(func() { _, _ = fs.GetStringToString("liar") }); v == nil {
		t.Errorf("no panic for a foreign Value")
	}
	_ = q
}
