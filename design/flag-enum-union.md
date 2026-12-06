# Enum and union flag types (design, implemented as package flagtypes)

Request: session localhost-d8, 2026-12-05. First consumer: go-diskimages/diskimage
`exec` (`--filesystem` as an enum, `--size auto|<bytes>`,
`--part <index>|<GPT name>|<UUID>`). Prior art: `priorart --repo
go-hamadryad/hamadryad "enum"` clean on 2026-12-05; the tracker has only the
generic value-type ports (#6, #31).

Goal: two flag value types, as ADDITIONS. The drop-in surface (`pflag/`,
`cobra/`, and the generated `dropin/` modules) does not change by one byte.

## Bibliography (opened)

- thediveo/enumflag **v2.2.1** (latest tag on 2026-12-05, read with
  `ghget repos/thediveo/enumflag/tags`; source from the module cache,
  origin hash bb23fe67):
  - `flag.go:53-57` `EnumFlagValue[E comparable]` = value + type name + mapper;
    `flag.go:80,94,116` `New`, `NewWithoutDefault`, `NewSlice` take
    `(flag *E, typename string, mapping EnumIdentifiers[E], sensitivity)`;
    the current `*flag` is the default (no default parameter).
  - `flag.go:145` `Type()` returns the caller's type name: enumflag never puts
    the allowed set in `--help`.
  - `flag.go:153-156` `RegisterCompletion(cmd *cobra.Command, name, help)`:
    the package imports `github.com/spf13/cobra` (`go.mod:8`), so it is bound
    to upstream cobra's `*Command` type.
  - `mapper.go:30` `EnumIdentifiers[E] map[E][]string`, first name canonical;
    `mapper.go:56-84` `ValueOf`: case folding with `strings.ToLower` on every
    comparison, lookup by ranging over the MAP (if two values share a name the
    winner is random), error `must be 'a', 'b'/'alias'` (groups sorted
    as strings).
  - `value_scalar.go:58-67` `String()`: canonical name, `""` for an unmapped
    zero under `NewWithoutDefault`, else `<unknown>`.
  - `value_slice.go:41-67` slice `Set`: `strings.Split(val, ",")`, first Set
    replaces the default, later Sets MERGE with de-duplication;
    `value_slice.go:71-81` `String()` = `[a,b]`. It has no `Append`, `Replace`,
    `GetSlice`: it is not a `pflag.SliceValue`.
  - `value_scalar.go:73-89`, `value_slice.go:84-114`: completions are built at
    REGISTRATION by ranging over the map (order random), `name+"\t"+help` per
    name; the slice completer keeps the text up to the last comma, drops names
    already given, and returns `NoFileComp|NoSpace`.
- Our pflag (this tree): `pflag/flag.go:229-233` `Value`, `pflag/flag.go:238-245`
  `SliceValue`, `pflag/flag.go:123-144` `Flag`; `pflag/flag.go:161-201`
  `captureDefault` calls `Value.String()` at registration for any value it does
  not know (`:199`); `pflag/usage.go:45-87` `UnquoteUsage` takes the varname
  from a back-quoted word of the usage, else from `Value.Type()`;
  `pflag/usage.go:168-245` `FlagUsagesWrapped` (default quoted only for type
  `string`, `[=NoOptDefVal]` for other types at `:205-206`, the left column is
  as wide as the widest flag line, `:213`); `pflag/parse.go:116-131` a flag with
  `NoOptDefVal` given without `=` receives that text through `Set`;
  `pflag/errors.go:86-95` `invalid argument %q for %q flag: %v`, with `Unwrap`.
- Upstream pflag v1.1.0 (module cache): `flag.go:213` `Flag`, `flag.go:229`
  `Value`, `flag.go:238` `SliceValue`, `flag.go:652-668` `UnquoteUsage`
  (same rule), `errors.go:112` same error text; `func.go:16,21` `Func`/`FuncP`
  and `text.go:63,68` `TextVar`/`TextVarP`: the only "parse it yourself"
  hooks, neither typed per form.
- cobra v1.10.2 upstream: `completions.go:139` `CompletionFunc = func(cmd
  *Command, args []string, toComplete string) ([]Completion,
  ShellCompDirective)`, `completions.go:170` `RegisterFlagCompletionFunc`,
  `completions.go:445` a flag stays proposed after use when its value is a
  `SliceValue` (or its Type contains `Slice`/`Array`/`stringTo`). Ours: the same
  at `cobra/completions.go:141,172,447-451`; directives `cobra/completions.go:47-68`
  (`Error=1`, `NoSpace=2`, `NoFileComp=4`, a wire protocol printed to the
  shell scripts as `:N`).
- `tools/clistart/cmd/shimgen/main.go:172-200` `subPackages`: EVERY
  sub-directory of `pflag/` or `cobra/` holding Go sources is carried into the
  drop-in module. This decides where the new package lives (below).

### A "union" flag plugin for pflag

None found. Searched 2026-12-05 (three web queries: "golang pflag union flag
type multiple typed forms library", "github spf13 pflag "union" value flag go
package", "golang cobra flag sum type / oneof / variant"); every result was
pflag itself, its forks (e.g. https://pkg.go.dev/github.com/thaJeztah/pflag,
https://github.com/zulucmd/zflag, which only adds a `Func` type), or advice to
write a custom `Value`. There is no reference implementation to follow, so the
union below is our design, with no oracle; the user's « flags de type union »
names the need, not a library.

## Where the code lives

**Package `github.com/go-hamadryad/hamadryad/flagtypes`, at the repository
root, importing neither hamadryad's `pflag` nor `cobra`.**

- Not under `pflag/` or `cobra/`: shimgen would carry it into `dropin/pflag`
  (`subPackages`, above) and the drop-in module would change.
- No import of either flag package: `pflag.Value` and `pflag.SliceValue` are
  interfaces, satisfied structurally, so one value type serves hamadryad's
  `pflag`, the drop-in, AND upstream `spf13/pflag` (the first consumer's go.mod
  requires `github.com/spf13/cobra v1.10.2` today). The cobra completion adapter
  is generic over the command type, so it needs no cobra import either.
- Imports: `strings` only (error text, comma split). No `fmt`, `reflect`,
  `regexp`, `unicode`; no package-level `var` that needs init code.

## Enum

```go
// Choice is one allowed value. Names[0] is canonical (help, String, error);
// the others are aliases, accepted and completed.
type Choice[E comparable] struct {
	Value E
	Names []string
	Help  string // completion description; "" for none
}

type Mode uint8

const (
	FoldCase  Mode = 1 << iota // ASCII case-insensitive matching
	NoDefault                  // an unmapped zero value prints "" (no "(default …)")
	Unique                     // slice: drop a value already present (enumflag's merge)
)

type Enum[E comparable] struct{ /* p *E; choices []Choice[E]; typ string; mode Mode */ }

func NewEnum[E comparable](p *E, value E, choices []Choice[E], typ string, mode Mode) *Enum[E]
func (e *Enum[E]) Set(arg string) error
func (e *Enum[E]) String() string
func (e *Enum[E]) Type() string
func (e *Enum[E]) Get() E                // == *p
func (e *Enum[E]) Choices() []Choice[E]  // the table, not a copy
func (e *Enum[E]) Validate() error       // for a test, see below
func (e *Enum[E]) Complete(toComplete string) (candidates []string, noSpace bool)

type EnumSlice[E comparable] struct{ /* p *[]E; choices; typ; mode; changed bool */ }

func NewEnumSlice[E comparable](p *[]E, value []E, choices []Choice[E], typ string, mode Mode) *EnumSlice[E]
func (s *EnumSlice[E]) Set(arg string) error
func (s *EnumSlice[E]) String() string
func (s *EnumSlice[E]) Type() string
func (s *EnumSlice[E]) Get() []E
func (s *EnumSlice[E]) Append(name string) error      // pflag.SliceValue
func (s *EnumSlice[E]) Replace(names []string) error  // pflag.SliceValue
func (s *EnumSlice[E]) GetSlice() []string            // pflag.SliceValue, canonical names
func (s *EnumSlice[E]) Choices() []Choice[E]
func (s *EnumSlice[E]) Validate() error
func (s *EnumSlice[E]) Complete(toComplete string) (candidates []string, noSpace bool)
```

Use (the table is a package-level composite literal of constants, which the gc
compiler lays out as static data: no init code, no allocation):

```go
var filesystems = []flagtypes.Choice[FS]{
	{FSExt4, []string{"ext4"}, "Linux ext4"},
	{FSXFS, []string{"xfs"}, ""},
	{FSVFAT, []string{"vfat", "fat32"}, "FAT32, for the ESP"},
}

fsFlag := flagtypes.NewEnum(&opts.fs, FSExt4, filesystems, "", 0)
cmd.Flags().VarP(fsFlag, "filesystem", "t", "filesystem to create")
```

Decisions:

- **Constructor sets `*p = value`**, like every pflag `XxxVarP` (enumflag takes
  the current `*p`; the test oracle wraps that difference).
- **Matching**: linear scan in declaration order, first match wins. Tables are
  small (the consumer's largest is ~15); a scan beats a map below ~30 entries
  and costs no build step. Duplicate names are therefore deterministic (the
  earlier one wins), where enumflag's map range is random; `Validate` reports
  them.
- **Case**: sensitive unless `FoldCase`. Folding is ASCII only (`'A'-'Z'` to
  `'a'-'z'`, byte loop, no allocation). enumflag uses Unicode `ToLower`, which
  lets `"K"` (U+212A KELVIN SIGN) match a name `"k"`; ours refuses it. This is the
  one intended divergence; the differential test asserts it is the only one.
- **Aliases**: `Names[1:]`, accepted, completed, shown in the error, not in
  `Type()`.
- **`Validate()`**: empty table, a choice with no name, an empty name, a name
  repeated (exactly, or under `FoldCase` once folded), a name holding `,` (slice),
  two choices with the same `Value`, a default outside the table (unless
  `NoDefault` and zero). It is NOT run by the constructor (start-up cost); the
  documented use is one line in the consumer's tests. Set never depends on it:
  an invalid table is still deterministic.

### Error text

Wrapped by pflag as `invalid argument %q for %q flag: %v` (`pflag/errors.go:94`),
so the cause names only the allowed set:

```
invalid argument "btrfs" for "-t, --filesystem" flag: must be one of ext4, xfs, vfat/fat32
invalid argument "ext4,ntfs" for "--fs" flag: "ntfs" must be one of ext4, xfs, vfat/fat32
```

Declaration order (the author's, the same as help and completion), canonical
name then aliases joined by `/` (enumflag's grouping, without its quotes and
its string sort). Slice: the refused element is quoted first. The cause is an
exported `*ChoiceError{Arg string; Allowed [][]string}` so `errors.As` through
pflag's `Unwrap` reaches it. The text is built only on the error path.

### Type() and help

`Type()` returns `typ` when it is not empty, else the canonical names joined by
`|` (scalar: `ext4|xfs|vfat`; slice: `ext4|xfs|vfat[,...]`), computed per call
(it is read at help, completion and `Get*` time only, never at registration).
pflag's own rule then prints it as the varname:

```
  -t, --filesystem ext4|xfs|vfat   filesystem to create (default ext4)
```

Nothing in pflag changes, so no other flag's help changes, with one caveat that
is upstream behaviour: the left column is as wide as the widest flag
(`pflag/usage.go:213`), so a long set widens it for every flag. For a long set,
pass a short `typ` (`"fs"`) or a back-quoted name in the usage
(`UnquoteUsage` prefers it), and write the set into the usage text if it must
still show. No usage-building helper in v1: it would allocate at registration.

The default is shown without quotes (pflag quotes only type `string`);
`NoDefault` + zero prints nothing, as enumflag.

### String, DefValue, NoOptDefVal, SliceValue

- `String()` scalar: canonical name of `*p`, else `""` (NoDefault and zero),
  else `<unknown>` — enumflag's three outputs, no allocation (it returns a
  string from the table). pflag calls it at registration for `DefValue`
  (`pflag/flag.go:199`).
- `String()` slice: `[a,b]` (enumflag and pflag `stringSlice` agree); an empty
  slice returns the constant `[]`, so registration does not allocate for it.
- `NoOptDefVal` needs no support: pflag hands its text to `Set`
  (`pflag/parse.go:120-122`), so `--color` alone with `NoOptDefVal = "always"`
  works and an invalid one fails with the same error; help shows `[=always]`
  (`pflag/usage.go:205-206`).
- Slice `Set`: split on `,` (no CSV quoting, no trimming: enumflag's rule; names
  never hold commas, `Validate` enforces it). All elements are resolved before
  `*p` is written: a refused argument leaves `*p` untouched. First `Set`
  replaces the default, later ones append (pflag semantics); `Unique` drops
  values already present (enumflag semantics, used by the differential test).
- `Append`, `Replace` validate their names with the same lookup, `Replace` is
  atomic; `GetSlice` returns canonical names. Implementing `SliceValue` makes
  cobra keep proposing the flag after it was given (`cobra/completions.go:447`),
  which enumflag's slice does not get.

## Union

Go has no sum type; the union is generic over a caller type `T`, chosen by the
caller: a sealed interface (type switch) or a struct with a kind field. The
parsed value lands in `*p` as a `T`, and `Which()` tells the form; nothing is
re-parsed.

```go
// Form is one accepted shape. Parse returns Skip when arg is not of this form
// (try the next); any other error refuses the argument, naming this form.
type Form[T any] struct {
	Name   string                      // help, Type(), error: "index", "uuid", "name", "auto"
	Prefix string                      // optional explicit selector, e.g. "name:"; "" = none
	Parse  func(arg string) (T, error) // a top-level func keeps the table static
	Values []string                    // literal candidates for completion ("auto"); optional
	Help   string
}

// Skip is a CONSTANT of a string type implementing error (not errors.New, which
// would be a call run by package init). Set recognises it with errors.Is, so
// fmt.Errorf("%w", Skip) still means "not my form".
type SkipError string
func (e SkipError) Error() string { return string(e) }
const Skip SkipError = "flagtypes: not this form"

type Union[T any] struct{ /* p *T; forms []Form[T]; typ, text string; which int */ }

func NewUnion[T any](p *T, value T, forms []Form[T], typ string, valueText string) *Union[T]
func (u *Union[T]) Set(arg string) error
func (u *Union[T]) String() string    // valueText, then the last accepted arg as given
func (u *Union[T]) Type() string      // typ, else form names joined by "|"
func (u *Union[T]) Get() T
func (u *Union[T]) Which() int        // index in forms; -1 while the default stands
func (u *Union[T]) Form() *Form[T]    // nil while the default stands
func (u *Union[T]) Validate() error
func (u *Union[T]) Complete(toComplete string) (candidates []string, noSpace bool)
```

`--part`, with `T` a sealed interface:

```go
type PartRef interface{ isPartRef() }
type PartIndex int
type PartUUID [16]byte
type PartName string

var partForms = []flagtypes.Form[PartRef]{
	{Name: "uuid", Prefix: "uuid:", Parse: parsePartUUID},   // 8-4-4-4-12 hex only
	{Name: "index", Prefix: "index:", Parse: parsePartIndex}, // decimal digits only
	{Name: "name", Prefix: "name:", Parse: parsePartName},    // anything else, ≤ 36 UTF-16 units
}
```

`--size auto|<bytes>`: `{Name: "auto", Values: []string{"auto"}, Parse:
parseAuto}` then `{Name: "bytes", Parse: parseBytes}`.

Decisions:

- **Precedence**: forms are tried in declaration order; the first that does not
  return `Skip` decides. A form that recognises its shape but finds it invalid
  (index `99999999999999999999`, overflow) returns a real error and the
  argument is REFUSED, never passed down to a looser form: an out-of-range index
  silently becoming a GPT name is the bug this rule prevents.
- **Ambiguity** (a GPT name `1`, an index `1`): the order is the policy (index
  before name), and `Prefix` is the escape: an argument starting with a form's
  `Prefix` goes to that form only, prefix removed (`--part name:1`). Prefixes
  are matched case-sensitively, before the ordered scan; a prefixed form that
  returns `Skip` is an error (`name:` with an invalid name). No form may claim
  everything before another one: `Validate` cannot prove that, so the doc of
  `Form` says to put the widest form last, and the tests of the consumer check
  its own table.
- **Errors**: `must be one of uuid, index, name` when every form skipped;
  `index: <cause>` when a form refused; both wrapped by pflag as above, with an
  exported `*FormError{Form string; Arg string; Err error}` (`Unwrap` → `Err`).
- **Type()**: `typ`, else `uuid|index|name` / `auto|bytes`, so help reads
  `--size auto|bytes`.
- **String/DefValue**: a union cannot print an arbitrary `T`, so the caller gives
  `valueText` (DefValue, e.g. `"auto"`); after a Set, `String()` returns the
  argument as given (no allocation, the arg string is kept). `Which()` is -1 until
  a Set.
- **NoOptDefVal**: as for the enum, it is just text handed to `Set`.
- **No slice union in v1** (open question 3); the type would be `UnionSlice[T]`
  with the enum slice's splitting rules.
- **Setting `*p`**: only after a form accepted; a refused argument leaves `*p`,
  `which` and the text untouched. Storing an interface `T` may box (one
  allocation per accepted Set, parse time, not registration).

## Completion

```go
type Completer interface {
	Complete(toComplete string) (candidates []string, noSpace bool)
}

// Completion adapts a Completer to cobra's CompletionFunc for any cobra:
//   cmd.RegisterFlagCompletionFunc("filesystem",
//       flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](fsFlag))
func Completion[C any, D ~int](c Completer) func(C, []string, string) ([]string, D)
```

The returned type is identical to `cobra.CompletionFunc` (`Completion` is an
alias of `string`, `cobra/completions.go:138-141`) for hamadryad's cobra, the
drop-in and upstream, with no cobra import. It returns `D(4)` (NoFileComp), or
`D(4|2)` when `noSpace`; the values are the shell protocol, and a test in
`oracle/` compares them with both cobras' constants. Both type parameters are
explicit (Go cannot infer `C`, `D` from the argument).

- Candidates are computed at completion time, not at registration (enumflag
  builds them at registration, `value_scalar.go:73-85`): every name, aliases
  included, in declaration order, `name\tHelp` when Help is set; the shells
  filter by prefix themselves.
- Slice: enumflag's rule (keep the text up to the last comma as a prefix, drop
  names already listed, `noSpace = true`).
- Union: each form's `Values`, then each `Prefix` (with `noSpace` when only
  prefixes match). Dynamic candidates (GPT names read from an image) stay the
  consumer's own CompletionFunc, which can call `u.Complete` for the static part.

## Start-up cost (by design; to be measured)

| per flag, registration | flagtypes | enumflag v2.2.1 |
|---|---|---|
| value table | static data, 0 allocs, no init code | `map[E][]string` literal: built by code (package init or call site), ≥ 1 map alloc + each `[]string` |
| value constructor | 1 (`*Enum`) | 2 (`*EnumFlagValue` `flag.go:106`, `*enumScalar` `:107`) |
| `DefValue` (`String()` at `captureDefault`) | 0 | 0 scalar; slice builds `[...]` (`value_slice.go:72-80`) |
| completion registration | 1 (closure) + cobra's map insert | closure + completions slice growth + `name+"\t"+help` per name |
| reflection / regexp / init | none | none / none / the map literal if package-level |

Parse: enum scalar `Set` 0 allocations (scan + ASCII fold); enumflag 0 on
lowercase input, `ToLower` allocations otherwise. Slice: 1 (result) vs Split +
result.

## Test plan

1. Unit tables per type: canonical, alias, fold on/off, refused (error text
   golden, `errors.As` to `*ChoiceError`/`*FormError`), `String`/`DefValue`/
   `NoDefault`/`<unknown>`, `NoOptDefVal` through a real `FlagSet.Parse`,
   slice replace-then-append, `Unique`, atomic refusal (`*p` unchanged),
   `Append`/`Replace`/`GetSlice`, `Validate` (each defect class has a case),
   union precedence, prefix escape (`name:1`), refusal-without-fallthrough
   (overflowing index), `Which`.
2. Help goldens: a `FlagSet` with an enum, a slice, a union and ordinary flags;
   the ordinary flags' lines are byte-equal to the same set without the new
   flags but for the column width (asserts no other help changes).
3. `oracle/` (module that already requires spf13 cobra/pflag): the same values
   registered on upstream `spf13/pflag` v1.1.0 and on hamadryad's pflag, parse
   results and help byte-equal; `__complete` output through both cobras;
   directive constants equal to both cobras'.
4. Differential, enumflag v2.2.1 as oracle (`oracle/`, its go.mod already has
   cobra v1.10.2, which enumflag requires): random tables (unique ASCII names,
   1-20 choices, 0-3 aliases), random args (table names mutated: case, prefix,
   suffix, empty, comma lists, non-ASCII). Compared: accept/refuse, resulting
   value, `String()`, `Unique` slice results vs enumflag's merge, completion
   candidates as SETS (enumflag's order is random). Only allowed divergence:
   non-ASCII letters under fold (asserted to be the sole class).
5. Fuzz (corpus committed under `flagtypes/testdata/fuzz`): `FuzzEnumSet`,
   `FuzzEnumSliceSet`, `FuzzUnionSet`, `FuzzComplete`: no panic; on error `*p`
   unchanged; on success `Set(String())` round-trips (enum) and the value is in
   the table; error text length bounded by arg + table size.
6. Gates: `go list -deps ./flagtypes` holds no `reflect`, `regexp`, `fmt`,
   hamadryad `pflag`/`cobra`; `go tool nm` of a test binary shows no
   `flagtypes.init` function; `TestDropInModulesAreUpToDate` stays green WITHOUT
   regenerating (`dropin/` unchanged) and `git diff --stat origin/main --
   dropin pflag cobra` is empty in the PR's CI.

## Measurement plan

- Registration allocations, `testing.AllocsPerRun`, `GOMAXPROCS=1 GOGC=off`:
  constructor + `VarP` + completion registration, tables of 3 and 20 choices,
  flagtypes vs enumflag (map literal at package level AND at the call site, the
  two ways enumflag is used). Allocation counts are exact, reported as a table
  in the PR.
- Before-`main` allocations: a two-flag program through the existing start-up
  harness (`tools/clistart`, as `TestDropInStartupAllocsEqualImportPath`):
  flagtypes must add 0 before `main`; enumflag's package-level map is measured
  for comparison.
- `Set` ns/op and allocs/op vs enumflag (scalar, fold, slice of 4), interleaved
  rounds, single core, deferred if the 1-min load is above ~8. Slower than
  enumflag on any row = open defect.
- Binary size of the two-flag program, flagtypes vs enumflag (which links
  upstream cobra).

## Open questions (decided 2026-12-05)

1. Package `flagtypes` at the repository root: yes.
2. No strict-ambiguity mode. Forms are ordered; a form that recognises its
   shape but finds it invalid refuses and never falls through; a `name:`
   prefix forces a form.
3. No slice union for now.
4. FoldCase folds ASCII only. This diverges from enumflag on U+212A (KELVIN
   SIGN) and U+0130; the differential test counts these as an EXPECTED
   difference (`TestExpectedDifferenceKelvin`, `TestDifferentialScalar`).
5. Slice duplicates copy enumflag v2.2.1 exactly (`value_slice.go:53-66`): the
   first Set replaces the default and keeps its duplicates; later Sets append
   only values not already present. enumflag has no option for the other
   behaviour, so there is no `Unique` mode (it is dropped from this design).

### Review follow-ups (documented behaviours)

- `NewUnion` takes the arguments in `NewEnum`'s order: `p, value, table, typ`,
  then the one extra (`valueText`; `mode` for the enums).
- When a prefix matches and its form returns `Skip`, `Set` refuses with a real
  error, `uuid: invalid value "ESP"` (the form name once, from `FormError`);
  the sentinel is never wrapped, so `errors.Is(err, Skip)` is false.
- `Set` tests a form's error with `errors.Is(err, Skip)`, not `==`. A Parse
  that adds context with `%w` (`fmt.Errorf("x: %w", Skip)`) therefore still
  falls through instead of leaking `flagtypes: not this form` as a refusal;
  one that flattens it with `%v` or `%s` has dropped the sentinel and refuses.
  `errors.Is` on a comparable error value does not allocate (matching `Set`: 0).
- `Validate` also refuses a non-empty `valueText` that no form accepts (run as
  `Set` would, without storing). `typ` and `valueText` are adjacent strings
  that keep `NewEnum`'s order, so a swap compiles; the swap puts a type name
  such as `size` in `valueText`, which no form accepts, and the consumer's one
  `Validate` test line reports it. It cannot see a swap when the table has a
  catch-all last form (a GPT name accepts any text), nor when `typ` was empty
  and `valueText` read as a form (`"auto"` swapped to `typ` and `valueText`
  empty is skipped as "no default text").
  It is a test-time check like the other table defects, so `NewUnion` stays
  allocation-for-allocation as before.
- `Completion[C, D]` keeps both type parameters explicit: they occur only in
  the result, so Go cannot infer them, and the package must not import cobra.
- `Which()` is an index into the forms table, in declaration order.
- `Union.Complete` returns one `noSpace` for the whole candidate list, which
  becomes one `NoSpace` directive: it is true only when every match is a prefix.
- A union default whose text is `"0"` is hidden in help: that is pflag's
  zero-value rule (`DefValue "0"` prints no `(default 0)`).

## Implemented

Package `flagtypes`, tests in `flagtypes/`, and the oracle (differential tests
against enumflag v2.2.1, upstream pflag v1.1.0, cobra v1.10.2, allocation
counts) in the nested module `flagtypes/internal/oracle` instead of the
`oracle/` path named above, so the root `go.mod` gains no dependency.

Measured with `testing.AllocsPerRun`, `GOMAXPROCS=1 GOGC=off`, constructor +
`Var` + completion registration, minus an empty command (exact counts):

| choices | flagtypes enum / slice | enumflag enum (package map) / slice | enumflag enum (map at call site) |
|---------|------------------------|-------------------------------------|----------------------------------|
| 3       | 6 / 6                  | 13 / 14                             | 15                               |
| 20      | 6 / 6                  | 33 / 34                             | 40                               |

`Set` on a hit: 0 allocations (enumflag: 0). Allocations before `main`
(minimum of 3 runs): base 145, flagtypes with a 20-choice table 145 (+0),
upstream cobra 240, cobra + enumflag with a 20-entry package map 264. No wall
time was taken on the development machine.
