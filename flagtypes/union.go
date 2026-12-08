package flagtypes

import (
	"errors"
	"strconv"
	"strings"
)

// errString is a constant-style error value that does not need fmt.
type errString string

func (e errString) Error() string { return string(e) }

// SkipError is the type of Skip.
type SkipError string

func (e SkipError) Error() string { return string(e) }

// Skip is what a Form's Parse returns when the argument is not of its form, so
// the next form is tried. It is a constant of a string type implementing error
// (errors.New would be a call run by package init). Only the bare value means
// "not my form": Set compares with ==, so the union fails closed. A Parse that
// wraps it with context, fmt.Errorf("braced GUID %s: %w", arg, Skip), has
// recognised the argument and refuses it (`invalid value "arg"`, the sentinel
// text never shown); it is never passed on to a looser form. Any other error
// refuses the argument.
const Skip SkipError = "flagtypes: not this form"

// Form is one accepted shape of a Union.
//
// Forms are tried in declaration order, and the first whose Parse does not
// return Skip decides: put the widest form (the one that accepts anything)
// LAST. A form that recognises its shape but finds it invalid must return a
// real error, never Skip: the argument is then refused, and is never passed
// down to a looser form (an out-of-range index must not become a name).
type Form[T any] struct {
	Name string // help, Type(), error: "index", "uuid", "name", "auto"
	// Prefix is an optional explicit selector such as "name:". An argument
	// starting with it goes to this form only, prefix removed; if the form then
	// returns Skip the argument is refused. "" means none.
	Prefix string
	// Parse converts arg. A top-level func keeps the table static data.
	Parse func(arg string) (T, error)
	// Values are literal completion candidates ("auto"); optional.
	Values []string
	Help   string // completion description; "" for none
}

// FormError is the cause Set returns for an argument no form accepts.
// pflag wraps it as `invalid argument "x" for "--f" flag: <cause>`, and its
// Unwrap reaches it through errors.As.
type FormError struct {
	// Form is the name of the form that refused the argument; "" when every
	// form skipped it.
	Form    string
	Arg     string
	Err     error    // the form's error; nil when every form skipped
	Allowed []string // form names, declaration order
}

// Error reads `index: <cause>` when a form refused, `must be one of uuid,
// index, name` when every form skipped.
func (e *FormError) Error() string {
	if e.Form != "" {
		return e.Form + ": " + e.Err.Error()
	}
	return "must be one of " + strings.Join(e.Allowed, ", ")
}

// Unwrap returns the form's error.
func (e *FormError) Unwrap() error { return e.Err }

// Union is a flag value of one of several typed forms. T is chosen by the
// caller: a sealed interface (type switch) or a struct with a kind field. The
// parsed value lands in *p, and Which tells the form. It satisfies pflag.Value.
type Union[T any] struct {
	p     *T
	forms []Form[T]
	// typ is the name Type returns; "" makes Type list the form names.
	typ string
	// text is what String returns until a Set succeeds (NewUnion's valueText).
	text  string
	which int
}

// NewUnion returns a Union that stores into p, with *p = value as the default.
// The arguments follow NewEnum's order: p, value, table, typ, then the one
// extra. typ is the name Type returns, shown in help as the flag's value
// placeholder; "" makes Type list the form names joined by "|". valueText is
// what String returns until a Set succeeds (the DefValue help shows), e.g.
// "auto"; a union cannot print an arbitrary T. forms is kept, not copied.
//
// typ comes before valueText and both are strings, so a swap compiles and is
// not detected: keep the order p, value, forms, typ, valueText.
//
// pflag hides a default whose text is "0" from the help (its zero-value rule),
// so a union whose default is the index 0 shows no "(default 0)".
func NewUnion[T any](p *T, value T, forms []Form[T], typ string, valueText string) *Union[T] {
	if p == nil {
		panic("flagtypes: NewUnion needs a non-nil pointer")
	}
	*p = value
	return &Union[T]{p: p, forms: forms, typ: typ, text: valueText, which: -1}
}

func (u *Union[T]) names() []string {
	out := make([]string, len(u.forms))
	for i := range u.forms {
		out[i] = u.forms[i].Name
	}
	return out
}

func (u *Union[T]) accept(i int, v T, arg string) {
	*u.p = v
	u.which = i
	u.text = arg
}

// Set parses arg. A prefixed argument goes to the form owning the prefix only;
// otherwise the forms are tried in order. A refused argument leaves the value,
// Which and String untouched.
func (u *Union[T]) Set(arg string) error {
	i, v, err := u.resolve(arg)
	if err != nil {
		return err
	}
	u.accept(i, v, arg)
	return nil
}

// resolve is Set without the store: the index of the form that accepts arg and
// its value, or the refusal.
func (u *Union[T]) resolve(arg string) (int, T, error) {
	var zero T
	for i := range u.forms {
		f := &u.forms[i]
		if f.Prefix == "" || !strings.HasPrefix(arg, f.Prefix) {
			continue
		}
		rest := arg[len(f.Prefix):]
		v, err := f.Parse(rest)
		if errors.Is(err, Skip) {
			// The prefix selected this form and it declined: a real refusal,
			// never the sentinel. FormError.Error names the form once.
			err = errString("invalid value " + strconv.Quote(rest))
		}
		if err != nil {
			return -1, zero, &FormError{Form: f.Name, Arg: arg, Err: err, Allowed: u.names()}
		}
		return i, v, nil
	}
	for i := range u.forms {
		v, err := u.forms[i].Parse(arg)
		if err == Skip { // bare only: a wrapped Skip is a refusal, see Skip
			continue
		}
		if errors.Is(err, Skip) {
			err = errString("invalid value " + strconv.Quote(arg)) // never leak the sentinel
		}
		if err != nil {
			return -1, zero, &FormError{Form: u.forms[i].Name, Arg: arg, Err: err, Allowed: u.names()}
		}
		return i, v, nil
	}
	return -1, zero, &FormError{Arg: arg, Allowed: u.names()}
}

// String returns valueText until a Set succeeds, then the accepted argument as
// given.
func (u *Union[T]) String() string { return u.text }

// Type returns typ, else the form names joined by "|".
func (u *Union[T]) Type() string {
	if u.typ != "" {
		return u.typ
	}
	return strings.Join(u.names(), "|")
}

// Get returns the current value.
func (u *Union[T]) Get() T { return *u.p }

// Which returns the index, in declaration order, into the forms table of the
// form that accepted the last argument, -1 while the default stands.
func (u *Union[T]) Which() int { return u.which }

// Form returns the form that accepted the last argument, nil while the default
// stands.
func (u *Union[T]) Form() *Form[T] {
	if u.which < 0 {
		return nil
	}
	return &u.forms[u.which]
}

// Validate reports the first defect of the table: no form, a form with no Name
// or no Parse, a repeated Name, a repeated Prefix, or a Prefix that starts with
// an earlier one (it could never be reached). It runs no Parse and does not
// look at valueText, which is display text and need not parse ("none"). It is
// not called by the constructor; call it from one line of the consumer's tests.
func (u *Union[T]) Validate() error {
	if len(u.forms) == 0 {
		return defect("no form")
	}
	for i := range u.forms {
		f := &u.forms[i]
		if f.Name == "" {
			return defect("a form has no name")
		}
		if f.Parse == nil {
			return defect("form " + f.Name + " has no Parse")
		}
		for j := 0; j < i; j++ {
			g := &u.forms[j]
			if g.Name == f.Name {
				return defect("form name " + f.Name + " is repeated")
			}
			if f.Prefix != "" && g.Prefix != "" && strings.HasPrefix(f.Prefix, g.Prefix) {
				return defect("prefix " + f.Prefix + " is unreachable behind " + g.Prefix)
			}
		}
	}
	return nil
}

// Complete returns each form's Values, then each Prefix, as `text` or
// `text<TAB>Help`; the shell filters by prefix. noSpace is true when only
// prefixes match toComplete (the user is expected to go on typing after them).
// The flag applies to the whole candidate list: a single NoSpace directive is
// returned for all of them, so in a mixed list, where a prefix and a value both
// match, noSpace is false and a completed prefix gets a trailing space.
func (u *Union[T]) Complete(toComplete string) (candidatesOut []string, noSpace bool) {
	n := 0
	for i := range u.forms {
		n += len(u.forms[i].Values)
		if u.forms[i].Prefix != "" {
			n++
		}
	}
	out := make([]string, 0, n)
	value, prefix := false, false
	for i := range u.forms {
		f := &u.forms[i]
		for _, v := range f.Values {
			out = append(out, withHelp(v, f.Help))
			if strings.HasPrefix(v, toComplete) {
				value = true
			}
		}
	}
	for i := range u.forms {
		f := &u.forms[i]
		if f.Prefix == "" {
			continue
		}
		out = append(out, withHelp(f.Prefix, f.Help))
		if strings.HasPrefix(f.Prefix, toComplete) {
			prefix = true
		}
	}
	return out, prefix && !value
}

func withHelp(text, help string) string {
	if help == "" {
		return text
	}
	return text + "\t" + help
}
