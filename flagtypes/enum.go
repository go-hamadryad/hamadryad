package flagtypes

// Enum is a flag value chosen among the named constants of a table. It
// satisfies pflag.Value.
type Enum[E comparable] struct {
	p       *E
	choices []Choice[E]
	typ     string
	mode    Mode
}

// NewEnum returns an Enum that stores into p. Like every pflag XxxVarP it sets
// *p = value, the default. typ is the name Type returns; "" makes Type list the
// canonical names joined by "|", which pflag prints as the flag's varname.
// choices is kept, not copied.
func NewEnum[E comparable](p *E, value E, choices []Choice[E], typ string, mode Mode) *Enum[E] {
	if p == nil {
		panic("flagtypes: NewEnum needs a non-nil pointer")
	}
	*p = value
	return &Enum[E]{p: p, choices: choices, typ: typ, mode: mode}
}

// Set stores the value of the choice whose name or alias is arg. A refused
// argument leaves the value unchanged and returns a *ChoiceError.
func (e *Enum[E]) Set(arg string) error {
	i := find(e.choices, arg, e.mode&FoldCase != 0)
	if i < 0 {
		return &ChoiceError{Arg: arg, Allowed: allowed(e.choices)}
	}
	*e.p = e.choices[i].Value
	return nil
}

// String returns the canonical name of the current value. An unmapped value
// prints "<unknown>", or "" when it is the zero value under NoDefault.
func (e *Enum[E]) String() string {
	if n, ok := canonical(e.choices, *e.p); ok {
		return n
	}
	var zero E
	if *e.p == zero && e.mode&NoDefault != 0 {
		return ""
	}
	return unknown
}

// Type returns typ, else the canonical names joined by "|".
func (e *Enum[E]) Type() string {
	if e.typ != "" {
		return e.typ
	}
	return joinNames(e.choices)
}

// Get returns the current value.
func (e *Enum[E]) Get() E { return *e.p }

// Choices returns the table, not a copy.
func (e *Enum[E]) Choices() []Choice[E] { return e.choices }

// Validate reports the first defect of the table: empty table, a choice with no
// name, an empty name, a name repeated (under FoldCase once folded), two choices
// with the same Value, or a default outside the table (unless NoDefault and
// zero). The constructor does not call it (start-up cost); call it from one
// line of the consumer's tests. Set never depends on it.
func (e *Enum[E]) Validate() error {
	if err := validateChoices(e.choices, e.mode, false); err != nil {
		return err
	}
	if _, ok := canonical(e.choices, *e.p); !ok {
		var zero E
		if !(*e.p == zero && e.mode&NoDefault != 0) {
			return defect("the value is outside the table")
		}
	}
	return nil
}

// Complete returns every name, aliases included, in declaration order, as
// `name` or `name<TAB>Help`; the shell filters by prefix.
func (e *Enum[E]) Complete(toComplete string) (candidatesOut []string, noSpace bool) {
	return candidates(e.choices, "", nil), false
}
