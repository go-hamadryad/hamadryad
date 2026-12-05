// Package flagtypes holds flag value types for command-line programs: Enum and
// EnumSlice (a value chosen among named constants) and Union (a value of one of
// several typed forms, such as "auto" or a number of bytes).
//
// The values satisfy pflag.Value (and, for EnumSlice, pflag.SliceValue)
// structurally, so one value serves hamadryad's pflag, the drop-in modules and
// upstream spf13/pflag. The package imports neither flag package nor cobra:
// Completion adapts a value to cobra's CompletionFunc for any cobra.
//
// Start-up cost is part of the contract. A table of Choice or Form is a
// package-level composite literal of constants, laid out as static data by the
// compiler; the package has no init function, no package-level variable that
// needs code, and no reflection or regular expression. Constructors allocate
// one value; Set on a scalar enum does not allocate.
package flagtypes

import "strconv"

// Choice is one allowed value of an Enum or EnumSlice. Names[0] is canonical
// (it is what String, help and error text print); the others are aliases,
// accepted and completed.
type Choice[E comparable] struct {
	Value E
	Names []string
	Help  string // completion description; "" for none
}

// Mode holds the options of an Enum or EnumSlice.
type Mode uint8

const (
	// FoldCase matches names ASCII case-insensitively ('A'-'Z' fold to
	// 'a'-'z'; nothing else folds). thediveo/enumflag folds with Unicode
	// ToLower instead, which lets U+212A (KELVIN SIGN) and U+0130 (LATIN
	// CAPITAL LETTER I WITH DOT ABOVE) match "k" and "i"; flagtypes refuses
	// them. That is the one intended divergence from enumflag.
	FoldCase Mode = 1 << iota
	// NoDefault makes an unmapped zero value print "" (so help shows no
	// "(default ...)") instead of "<unknown>".
	NoDefault
)

const unknown = "<unknown>"

// ChoiceError is the cause Set returns for an argument that names no choice.
// pflag wraps it as `invalid argument "x" for "--f" flag: <cause>` and its
// Unwrap reaches it through errors.As.
type ChoiceError struct {
	Arg string
	// Allowed lists each choice's names, canonical first, in declaration order.
	Allowed [][]string
	// Element is true when Arg is one element of a comma-separated list
	// (EnumSlice): the text then starts with the quoted element.
	Element bool
}

// Error reads `must be one of ext4, xfs, vfat/fat32`, or, for an element,
// `"ntfs" must be one of ...`.
func (e *ChoiceError) Error() string {
	var b []byte
	if e.Element {
		b = strconv.AppendQuote(b, e.Arg)
		b = append(b, ' ')
	}
	if len(e.Allowed) == 0 {
		b = append(b, "no value is allowed"...)
		return string(b)
	}
	b = append(b, "must be one of "...)
	for i, names := range e.Allowed {
		if i > 0 {
			b = append(b, ", "...)
		}
		for j, n := range names {
			if j > 0 {
				b = append(b, '/')
			}
			b = append(b, n...)
		}
	}
	return string(b)
}

// allowed builds the error's table; only the error path calls it.
func allowed[E comparable](cs []Choice[E]) [][]string {
	out := make([][]string, len(cs))
	for i := range cs {
		out[i] = cs[i].Names
	}
	return out
}

// lower folds one ASCII letter.
func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// equal reports whether name and arg are the same string, folding ASCII case
// when fold is set. It does not allocate.
func equal(name, arg string, fold bool) bool {
	if !fold {
		return name == arg
	}
	if len(name) != len(arg) {
		return false
	}
	for i := 0; i < len(name); i++ {
		if lower(name[i]) != lower(arg[i]) {
			return false
		}
	}
	return true
}

// find returns the index of the first choice one of whose names matches arg,
// else -1.
func find[E comparable](cs []Choice[E], arg string, fold bool) int {
	for i := range cs {
		for _, n := range cs[i].Names {
			if equal(n, arg, fold) {
				return i
			}
		}
	}
	return -1
}

// canonical returns the canonical name of the first choice holding v, else "".
func canonical[E comparable](cs []Choice[E], v E) (string, bool) {
	for i := range cs {
		if cs[i].Value == v && len(cs[i].Names) > 0 {
			return cs[i].Names[0], true
		}
	}
	return "", false
}

// joinNames returns the canonical names joined by "|" (for Type).
func joinNames[E comparable](cs []Choice[E]) string {
	var b []byte
	for i := range cs {
		if len(cs[i].Names) == 0 {
			continue
		}
		if len(b) > 0 {
			b = append(b, '|')
		}
		b = append(b, cs[i].Names[0]...)
	}
	return string(b)
}

// candidates lists every name of cs, aliases included, in declaration order,
// as `name` or `name<TAB>Help`. skip, when not nil, is called with each name
// and drops those it reports true for.
func candidates[E comparable](cs []Choice[E], prefix string, skip func(name string) bool) []string {
	n := 0
	for i := range cs {
		n += len(cs[i].Names)
	}
	out := make([]string, 0, n)
	for i := range cs {
		for _, name := range cs[i].Names {
			if skip != nil && skip(name) {
				continue
			}
			if cs[i].Help != "" {
				out = append(out, prefix+name+"\t"+cs[i].Help)
			} else {
				out = append(out, prefix+name)
			}
		}
	}
	return out
}

// errorf-free defect text for Validate.
type defect string

func (d defect) Error() string { return "flagtypes: " + string(d) }

// validateChoices reports the first defect of a choice table.
func validateChoices[E comparable](cs []Choice[E], mode Mode, slice bool) error {
	if len(cs) == 0 {
		return defect("empty table")
	}
	fold := mode&FoldCase != 0
	for i := range cs {
		if len(cs[i].Names) == 0 {
			return defect("choice " + strconv.Itoa(i) + " has no name")
		}
		for _, n := range cs[i].Names {
			if n == "" {
				return defect("choice " + strconv.Itoa(i) + " has an empty name")
			}
			if slice {
				for k := 0; k < len(n); k++ {
					if n[k] == ',' {
						return defect("name " + strconv.Quote(n) + " holds a comma")
					}
				}
			}
		}
		for j := 0; j < i; j++ {
			if cs[j].Value == cs[i].Value {
				return defect("choices " + strconv.Itoa(j) + " and " + strconv.Itoa(i) + " have the same value")
			}
		}
		for k, n := range cs[i].Names {
			// A name repeated within this choice, or in an earlier one.
			for j := 0; j <= i; j++ {
				for l, m := range cs[j].Names {
					if j == i && l >= k {
						break
					}
					if equal(m, n, fold) {
						return defect("name " + strconv.Quote(n) + " is repeated")
					}
				}
			}
		}
	}
	return nil
}
