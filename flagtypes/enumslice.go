package flagtypes

import "strings"

// EnumSlice is a flag value holding a list of choices, given as one
// comma-separated argument and/or by repeating the flag. It satisfies
// pflag.Value and pflag.SliceValue.
//
// Duplicates follow thediveo/enumflag v2.2.1 (value_slice.go:41-67): the first
// Set replaces the default with the list as given, duplicates kept; every later
// Set merges, adding only the values not already present (so duplicates inside
// a later Set are dropped too).
type EnumSlice[E comparable] struct {
	p       *[]E
	choices []Choice[E]
	typ     string
	mode    Mode
	changed bool
}

// NewEnumSlice returns an EnumSlice that stores into p, with *p = value as the
// default. See NewEnum for typ and the table.
func NewEnumSlice[E comparable](p *[]E, value []E, choices []Choice[E], typ string, mode Mode) *EnumSlice[E] {
	if p == nil {
		panic("flagtypes: NewEnumSlice needs a non-nil pointer")
	}
	*p = value
	return &EnumSlice[E]{p: p, choices: choices, typ: typ, mode: mode}
}

func (s *EnumSlice[E]) fold() bool { return s.mode&FoldCase != 0 }

// resolve turns a comma-separated argument into values, all or nothing. No
// trimming and no CSV quoting: names never hold commas.
func (s *EnumSlice[E]) resolve(arg string) ([]E, error) {
	commas := strings.Count(arg, ",")
	vals := make([]E, 0, commas+1)
	rest := arg
	// A counted loop: the number of elements is fixed up front, so no
	// condition decides when to stop.
	for n := 0; n <= commas; n++ {
		el := rest
		if i := strings.IndexByte(rest, ','); i >= 0 {
			el = rest[:i]
			rest = rest[i+1:]
		}
		k := find(s.choices, el, s.fold())
		if k < 0 {
			return nil, &ChoiceError{Arg: el, Allowed: allowed(s.choices), Element: true}
		}
		vals = append(vals, s.choices[k].Value)
	}
	return vals, nil
}

// merge appends the values of vals that *p does not hold yet.
func (s *EnumSlice[E]) merge(vals []E) {
	for _, v := range vals {
		if !has(*s.p, v) {
			*s.p = append(*s.p, v)
		}
	}
}

func has[E comparable](list []E, v E) bool {
	for i := range list {
		if list[i] == v {
			return true
		}
	}
	return false
}

// Set resolves every element before writing: a refused argument leaves the
// value, and the replace-then-merge state, untouched.
func (s *EnumSlice[E]) Set(arg string) error {
	vals, err := s.resolve(arg)
	if err != nil {
		return err
	}
	if !s.changed {
		*s.p = vals
		s.changed = true
		return nil
	}
	s.merge(vals)
	return nil
}

// String returns "[a,b]" with canonical names; an empty list is "[]".
func (s *EnumSlice[E]) String() string {
	if len(*s.p) == 0 {
		return "[]"
	}
	var b []byte
	b = append(b, '[')
	for i, v := range *s.p {
		if i > 0 {
			b = append(b, ',')
		}
		n, ok := canonical(s.choices, v)
		if !ok {
			n = unknown
		}
		b = append(b, n...)
	}
	b = append(b, ']')
	return string(b)
}

// Type returns typ, else the canonical names joined by "|" followed by "[,...]".
func (s *EnumSlice[E]) Type() string {
	if s.typ != "" {
		return s.typ
	}
	return joinNames(s.choices) + "[,...]"
}

// Get returns the current list.
func (s *EnumSlice[E]) Get() []E { return *s.p }

// Choices returns the table, not a copy.
func (s *EnumSlice[E]) Choices() []Choice[E] { return s.choices }

// Append adds one name (pflag.SliceValue), unless its value is already present.
// It does not end the "first Set replaces the default" state, as pflag's own
// slices.
func (s *EnumSlice[E]) Append(name string) error {
	k := find(s.choices, name, s.fold())
	if k < 0 {
		return &ChoiceError{Arg: name, Allowed: allowed(s.choices), Element: true}
	}
	s.merge([]E{s.choices[k].Value})
	return nil
}

// Replace sets the list to names (pflag.SliceValue), all or nothing, duplicates
// kept as in a first Set.
func (s *EnumSlice[E]) Replace(names []string) error {
	vals := make([]E, 0, len(names))
	for _, n := range names {
		k := find(s.choices, n, s.fold())
		if k < 0 {
			return &ChoiceError{Arg: n, Allowed: allowed(s.choices), Element: true}
		}
		vals = append(vals, s.choices[k].Value)
	}
	*s.p = vals
	return nil
}

// GetSlice returns the canonical names of the current list (pflag.SliceValue).
func (s *EnumSlice[E]) GetSlice() []string {
	out := make([]string, 0, len(*s.p))
	for _, v := range *s.p {
		n, ok := canonical(s.choices, v)
		if !ok {
			n = unknown
		}
		out = append(out, n)
	}
	return out
}

// Validate is Enum.Validate for a slice: it also refuses a name holding a comma,
// and checks every element of the current list against the table.
func (s *EnumSlice[E]) Validate() error {
	if err := validateChoices(s.choices, s.mode, true); err != nil {
		return err
	}
	for _, v := range *s.p {
		if _, ok := canonical(s.choices, v); !ok {
			return defect("the value is outside the table")
		}
	}
	return nil
}

// Complete keeps the text up to the last comma as a prefix, drops the names
// already listed, and asks the shell not to add a space (enumflag's rule).
func (s *EnumSlice[E]) Complete(toComplete string) (candidatesOut []string, noSpace bool) {
	prefix, given := "", ""
	if i := strings.LastIndexByte(toComplete, ','); i >= 0 {
		prefix = toComplete[:i+1]
		given = toComplete[:i]
	}
	skip := func(name string) bool {
		if given == "" && prefix == "" {
			return false
		}
		rest := given
		for n := strings.Count(given, ","); n >= 0; n-- {
			el := rest
			if i := strings.IndexByte(rest, ','); i >= 0 {
				el = rest[:i]
				rest = rest[i+1:]
			}
			if el == name {
				return true
			}
		}
		return false
	}
	return candidates(s.choices, prefix, skip), true
}
