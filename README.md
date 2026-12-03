# hamadryad

[![Go Reference](https://pkg.go.dev/badge/github.com/go-hamadryad/hamadryad.svg)](https://pkg.go.dev/github.com/go-hamadryad/hamadryad)
[![ci](https://github.com/go-hamadryad/hamadryad/actions/workflows/ci.yml/badge.svg)](https://github.com/go-hamadryad/hamadryad/actions/workflows/ci.yml)
[![License: BSD-3-Clause](https://img.shields.io/badge/license-BSD--3--Clause-blue.svg)](LICENSE)
[![status: v0.6.0 fewer start-up allocations](https://img.shields.io/badge/status-v0.6.0%20fewer%20start--up%20allocations-orange.svg)](https://go-hamadryad.github.io/docs/latest/status/)

**A drop-in, API-compatible substitute for [spf13/cobra](https://github.com/spf13/cobra)
whose command tree is pre-built at compile time into static tables.**

**Why: faster start-up of cobra programs.** Hooks and CI tools start thousands of
times, so what a cobra program does before it runs your code is paid thousands of
times. hamadryad's aim is that start-up builds less, and every release is checked
against upstream so that nothing else changes.

> **Status: the flag layer, plus a first cobra core.** `pflag` is the flag library
> cobra stands on, as a substitute for spf13/pflag. `cobra` (new in v0.2.0) is a **verbatim port of spf13/cobra v1.10.2 onto our pflag**: the whole
> command, args, completion and flag-group surface, with `text/template` still
> rendering help and usage. It is checked against upstream cobra as a test-only
> oracle (`oracle/cobra_test.go`: the same command tree built twice, the same argv,
> stdout, stderr, error, command run and hook order compared). **v0.3.0 adds
> `hamadryad gen`, which pre-builds the help and usage text only** (see below); the
> command tree is still built at run time, and the compile-time tree is a later slice.
> The rest of this page is the intent, not features that exist.
>
> Differences from upstream cobra: on Windows the "started by Explorer" check
> is ours (`syscall`) instead of the `mousetrap` module, so the module keeps zero
> third-party dependencies. The `doc` generators are in their own module,
> `github.com/go-hamadryad/hamadryad/cobra/doc` (see "The doc generators" below).

## v0.5.0 to v0.6.0

- **v0.5.0: pflag gains the IP, bytes, time and text types**
  ([#31](https://github.com/go-hamadryad/hamadryad/pull/31)): `IP`, `IPSlice`,
  `IPMask`, `IPNet`, `IPNetSlice`, `BytesHex`, `BytesBase64`, `Time` and `TextVar`, with
  their `P`/`Var`/`VarP` forms, the `Get*` getters and `ParseIPv4Mask`, ported from
  spf13/pflag v1.1.0. They are checked against upstream by differential tests and a
  200,000-pair differential fuzz, with 0 differences. Defining and parsing one flag of
  each type allocates 5 fewer than upstream (for example `IP` 12 to 7; exact
  `AllocsPerRun`, oracle `TestDesign5Allocs`).
- **v0.5.1: the default `__complete` and `completion` commands are not built when
  argv cannot reach them**
  ([#32](https://github.com/go-hamadryad/hamadryad/pull/32)). Allocations (exact),
  upstream cobra v1.10.2 / v0.4.3 / v0.5.1:

  | start-up | upstream | v0.4.3 | v0.5.1 |
  | --- | ---: | ---: | ---: |
  | fwimg-shaped `--version` | 228 | 133 | 127 |
  | `--help` | 691 | 511 | 505 |
  | `info x` | 232 | 140 | 131 |
  | replystamp-shaped hook | 125 | 53 | 46 |

  83,200 two-`Execute` sequences compared with upstream are all identical. Wall time
  was not measured (the machine load was too high), so no speed-up is claimed.
- **v0.5.2: pflag help prints `(default …)` exactly as upstream, case for case**,
  including when a program overwrites `Flag.DefValue`
  ([#33](https://github.com/go-hamadryad/hamadryad/pull/33)). The per-type allocation
  test now subtracts the shared define-and-parse cost.
- **cobra/doc v0.1.0** ([#29](https://github.com/go-hamadryad/hamadryad/pull/29)): the
  nested module `github.com/go-hamadryad/hamadryad/cobra/doc` with the man, markdown,
  reST and yaml generators, byte-identical to upstream cobra v1.10.2 `doc`. CI also
  builds it the way a consumer does, without the `replace`. File names come from the
  command path, unsanitised, as upstream's do.
- **v0.6.0, step 2 of [#28](https://github.com/go-hamadryad/hamadryad/issues/28)**
  ([#35](https://github.com/go-hamadryad/hamadryad/pull/35)): `pflag.CommandLine` and
  every package-level function of pflag v1.1.0, and cobra merges `CommandLine` as
  upstream does. The std `flag` bridge (`AddGoFlag`, `AddGoFlagSet`,
  `CopyToGoFlagSet`, `PFlagFromGoFlag`, `ParseSkippedFlags`) is in the sub-package
  `github.com/go-hamadryad/hamadryad/pflag/goflag`; the first three are functions taking
  the `*pflag.FlagSet` first. Reason: importing std `flag` in pflag cost every binary 2
  allocations before `main` and 53 KB, so `pflag` and `cobra` never link std `flag` now,
  and a test gates it. A hook-shaped binary stays at 271 mallocs before `main`, as in
  v0.5.2, and grows by 80 B stripped. Strict drop-in parity for the bridge is planned
  with the drop-in modules (step 4). Start-up allocations are unchanged (table above).
- **Pilot:** fleettools v0.215.0 moved 11 hooks to hamadryad v0.5.1; per hook start they
  make 35 to 78 allocations, against 54 to 163 with cobra (table in
  [#28](https://github.com/go-hamadryad/hamadryad/issues/28#issuecomment-7380918096)).
  Wall time has not been measured yet.
- **Still missing** ([#28](https://github.com/go-hamadryad/hamadryad/issues/28)): the
  drop-in modules (step 4); the compile-time tree (step 5, slices S1 and S2 and later,
  design [#30](https://github.com/go-hamadryad/hamadryad/issues/30)).

## v0.4.0: fewer allocations at start-up

The four shell sub-commands of the `completion` command (bash, zsh, fish,
powershell), with their flags and long texts, were built at every start-up and read
by almost no run. They are now built on the first read of the children, so `Find`,
help, `Commands()` and a tree walk see the same tree as before. `__complete`'s Use
and Long are constants, and `AddCommand`/`RemoveCommand` take the command-path length
without building the string.

- **Concurrent reads are race-free.** A first version cached `CommandPath`; a write
  on read makes concurrent reads of one tree race, which upstream's do not, so the
  cache was removed. The lazy children are built under a `sync.Once` per command. A
  `-race` test (`TestConcurrentReadsOfOneTreeDoNotRace`) reads the path and the
  children of one executed tree from 8 goroutines. Since v0.4.2 the first read writes
  no `Command` either: the shells are built into the lazy state, and the padding
  lengths are written on the `completion` command when it is set up, as upstream's
  `AddCommand` wrote them. Copying that command by value while another goroutine
  makes its first read no longer races
  ([#22](https://github.com/go-hamadryad/hamadryad/issues/22), `TestCopyDuringFirstReadDoesNotRace`).
- **v0.4.2 fixes that race and two fidelity gaps against upstream** that main also
  had: padding after `ResetCommands` of the `completion` command (before or after its
  first read), and the order of the shells under `EnableCommandSorting` toggles and
  copies. Two adversarial reviews compared every sequence of up to four operations
  on the `completion` command and its copies with upstream: 767 sequences differed
  in v0.4.1, 2 in v0.4.2, and none of those 2 is new in v0.4.2. Start-ups that never read the
  `completion` command's children run the same code as in v0.4.1.
- **v0.4.3 closes those last 2 sequences.** `RemoveCommand` now builds a new list
  from empty on every call, as upstream does, even when nothing is removed, so a
  command copied by value no longer shares its original's children array
  ([#26](https://github.com/go-hamadryad/hamadryad/pull/26)). The same comparison
  finds 0 differing sequences of up to five operations. That costs up to 2
  allocations at start-up (root with 1 to 5 children plus one `Execute`: 36→38,
  39→41, 41→42; 23→22 with no children), because the old fast path kept the list
  where upstream builds a new one.
- **v0.4.1 fixes four fidelity defects of v0.4.0** that an adversarial review found
  against upstream: `HasSubCommands` after every shell is removed, the command-group
  check under completion, copying the `completion` command by value (`go vet`
  copylocks, and a copy now sees the shells as upstream's does), and the shells'
  `CommandPathPadding` after a root rename. Allocations (fwimg: build / `--version`
  / `--help` / `info`): v0.3.0 113 / 225 / 536 / 212, v0.4.0 111 / 164 / 515 / 151,
  v0.4.1 111 / 165 / 517 / 152.
- **Allocations** (exact; fwimg, one `RootCmd` plus one run), v0.3.0 to v0.4.0:
  `--version` 225 to 164 (-27 %), `info` 212 to 151 (-29 %), `--help` 536 to 515.
  CI, `RootCmd` / `RootCmd`+`--help`: replystamp 25 / 161 to 24 / 103, lz4c
  14 / 100 to 14 / 97.
- **Wall time is within the A/A floor, not slower** (CI run
  [46506608058](https://github.com/go-hamadryad/hamadryad/actions/runs/46506608058),
  400 interleaved rounds, `--version` medians in µs): fwimg 1253 (v0.3.0), 1247
  (v0.4.0), 1241 (v0.4.0 again); replystamp 2102, 2086, 2106; lz4c 1671, 1679, 1675.
  The gain is the allocation count, which a larger host program pays for in GC.

## `hamadryad gen` (v0.3.0): pre-built help and usage

Only the **help and usage text** is pre-built so far; completion, `--version` and the
command tree itself are not.

```
go run github.com/go-hamadryad/hamadryad/cmd/hamadryad gen [DIR]   # DIR defaults to .
go build -tags hamadryad ./...
```

`gen` runs the CLI's own `RootCmd()`, renders the default help and usage of every
command, and writes immutable tables to `zz_hamadryad_prebuilt.go` plus a generated
test, `zz_hamadryad_prebuilt_test.go`. The CLI must be built against this module's
`cobra` (a `go.mod` `replace` of `github.com/spf13/cobra`).

- **Build tag.** Both generated files are `//go:build hamadryad`: without
  `-tags hamadryad`, or against upstream cobra, nothing changes.
- **Staleness.** Each command's signature (a 64-bit hash of everything the default
  help and usage functions read, computed at render time) must equal the recorded one;
  otherwise, and for a custom template or function or an unknown command, help renders
  live exactly as before. A stale table never prints stale text. The generated test
  fails when the tables differ from what `RootCmd()` renders, or when `--help` differs
  with the tables on and off.
- **Measured** (lz4c pilot, CI run
  [46495262879](https://github.com/go-hamadryad/hamadryad/actions/runs/46495262879),
  one core, 400 interleaved rounds, medians): `--help` 1222 and 1220 µs with tables
  against 1261 and 1265 µs without, about 40 µs faster; the A/A floor (same code built
  twice) is about 15 µs. `--version` and a real run are within that floor, so no gain
  is claimed for them. `RootCmd` plus `--help` allocates 100 times without tables, 52
  with.

## What v0.1.0 contains

- **`github.com/go-hamadryad/hamadryad/pflag`**, a port of
  [spf13/pflag v1.1.0](https://github.com/spf13/pflag/tree/v1.1.0): `FlagSet`,
  `Flag`, `Value`, parsing, usage output, `NormalizedName`, and these flag types:
  bool, string, int, count, duration, `func`/`boolfunc`, string slices and arrays,
  int8 to int64, uint to uint64, float32 and float64, slices of int, int32, int64,
  uint, float32, float64, duration and bool, and the maps `stringToInt`,
  `stringToInt64` and `stringToString`, plus `IP`, `IPSlice`, `IPMask`, `IPNet`,
  `IPNetSlice`, `BytesHex`, `BytesBase64`, `Time` and `TextVar`.
- **Package level and std `flag` interop (step 2):** `pflag.CommandLine`, `Usage`, and
  every package-level function upstream has (`pflag.String(...)`, `Parse`, `Args`...).
  The package-level functions are generated from upstream by `internal/gencommandline` (forwarding to `CommandLine`
  where our `FlagSet` has the method), and a test fails if the generated file is
  stale or the exported surface differs from upstream. `CommandLine` is a static
  value, so it costs no allocation at start-up.
- **Deliberate difference: the std `flag` bridge is `pflag/goflag`, not `pflag`.**
  Neither `pflag` nor `cobra` imports the std `flag` package, because every binary
  that does pays its initialisation before `main`: 2 allocations (271 to 273 mallocs
  at hook-shaped start-up) and about 53 KB of binary, hooks included. A test
  (`TestNoStdFlagInPflagOrCobraDeps`, `go list -deps`) fails if either gains it.
  `import "github.com/go-hamadryad/hamadryad/pflag/goflag"` gives `PFlagFromGoFlag`,
  `ParseSkippedFlags`, and `AddGoFlag`, `AddGoFlagSet`, `CopyToGoFlagSet`, which are
  functions taking the `*pflag.FlagSet` first, as a package cannot add methods to
  another's type: code calling `pflag.CommandLine.AddGoFlagSet(s)` becomes
  `goflag.AddGoFlagSet(pflag.CommandLine, s)`. Behaviour is the same as upstream's
  (an added std set is parsed by `Parse`, through hook variables in the internal
  package `pflag/internal/goflaghook`: pflag exports nothing for the bridge, and
  the type mapping of `CopyToGoFlagSet` lives in pflag). Strict drop-in parity, the upstream import path and method syntax, is
  planned for the drop-in modules of step 4 of
  [#28](https://github.com/go-hamadryad/hamadryad/issues/28). One known difference
  in the bridge: std `PrintDefaults` on a `CopyToGoFlagSet`'d `IntSlice` names the
  type `pflag.sliceValue[int]`, where upstream names `pflag.intSliceValue`.
- **One deliberate difference:** `stringToInt` and `stringToInt64` print their
  pairs in sorted key order, where upstream prints them in random map order (one
  pair prints the same).
- **`Flag.DefValue` of the scalar types is formatted at first use, with no visible
  difference.** The flag keeps the default value the definer gave, typed, and
  formats it at the first `Lookup`, `VisitAll`, `Set` or `Parse`: the text is the one
  upstream shows in every case, including a variable written through its pointer
  before help is printed, and two flags sharing one variable. Registration of a
  scalar flag allocates less (`Int` 5 to 4; `testing.AllocsPerRun`, pinned in
  `TestAllocsRegistration`). Slices, maps and custom `Value`s are formatted at
  definition, as upstream does, because their text can depend on state the caller
  writes.
- **`oracle/`**, a separate module holding upstream pflag v1.1.0 verbatim as a
  test-only oracle: the same argument vectors run through upstream and through this
  port, and the getters, values, errors and usage text are compared.
- **`tools/clistart`**, the start-up harness and the `apiuse` census of cobra and
  pflag symbol use.

No start-up speed-up is claimed by v0.1.0: the start-up measurement is still to be
taken from CI baseline runs.

## The idea

A cobra program builds its command tree every time it starts: commands, flags,
defaults, help and usage text, completions. hamadryad is planned to build that tree
**at compile time** into static tables, so start-up builds nothing. Your existing
code (`RootCmd()`, `AddCommand`, `Flags().XxxVarP`, tests driven with `SetArgs`,
`SetOut`, `SetErr`) stays as it is: only the module is substituted, by a `go.mod`
`replace` or by our import path. Construction at run time remains only as the
fallback for what cannot be built ahead of time.

## Why

Cobra is functionally great. Performance is one of this organisation's mantras: if
we can do better on start-up while keeping cobra's expression language and its
description structures, it is worth it.

The starting measurement is
[go-binfmt/fwimg pull request 41](https://github.com/go-binfmt/fwimg/pull/41) (CI
run 46268832402, job `write-ab`, one core, medians of 400 rounds, two runs): the
command line of `fwimg` costs 290 and 300 µs (`fwimg --version` minus `cobra-only`,
no I/O), against 40 and 60 µs for a bare cobra root, and 70 µs for the whole
conversion. What that study did **not** establish is how much of the 290 to 300 µs
is flag and command construction and how much is the size of the binary (3684 to
6235 KiB). Measuring that split comes first; compile-time construction can only win
back the construction part.

## The name

Two meanings, and the logo draws both: a king cobra whose hood holds a small tree.

- **The snake that eats snakes.** The hamadryad is the king cobra, *Ophiophagus
  hannah*. The [Reptile Database](https://reptile-database.reptarium.cz/species?genus=Ophiophagus&species=hannah)
  gives "Hamadryad" and "King Cobra" as its English names and says "Ophiophagus"
  is Greek for "snake-eating". A snake that preys on other snakes, cobras
  included: a relative of cobra that replaces it.
- **The nymph bound to one tree.** In Greek myth a hamadryad is a nymph whose life
  is bound to a single tree ([Wikipedia, Dryad](https://en.wikipedia.org/wiki/Dryad):
  "the lifespan of hamadryad nymphs was bound to an individual tree"; the
  [Homeric Hymn to Aphrodite](https://www.theoi.com/Text/HomericHymns3.html) says
  of mountain nymphs that "at their birth pines or high-topped oaks spring up with
  them"). Here the command tree is born with the binary, at compile time.

## Links

- Landing: <https://go-hamadryad.github.io/>
- Documentation: <https://go-hamadryad.github.io/docs/>
- Organisation: <https://github.com/go-hamadryad>

## Derived from cobra

`cobra/` is derived from [spf13/cobra](https://github.com/spf13/cobra) v1.10.2,
Copyright 2013-2023 The Cobra Authors, **Apache-2.0**. Every Go file in it except
`internal_test.go` and `mousetrap_windows.go` is a port of the upstream file of the
same name: the copyright and licence header of each is kept, `cobra/LICENSE.txt` is
upstream's licence and `cobra/NOTICE` records the derivation. The rest of the
repository is BSD-3-Clause. How the port differs from upstream, none of it visible
through the exported API:

- it imports our `pflag`, not spf13/pflag; `updateParentsPflags` merges our
  `pflag.CommandLine` into the root's persistent flags exactly as upstream
  `command.go:1918` does (upstream's `flag` alias there is pflag, so the std `flag`
  package reaches cobra only through `goflag.AddGoFlagSet(pflag.CommandLine, s)`);
- the Windows "started by Explorer" check is ours (`mousetrap_windows.go`, plain
  `syscall`), not the `mousetrap` module, and `preExecHook` is a plain function
  instead of a nil-checked variable;
- the flag error buffer is created on first use (`errBuf`), and a few guards that
  upstream keeps but that cannot be false are removed, each with a comment saying
  why (found by mutation testing: a guard no test can flip is dead code);
- `markFlagGroup` in `flag_groups.go` is restructured, same behaviour;
- the `cobra-cli` generator is not ported; the `doc` package is, in its own module
  (below).

### The doc generators

`cobra/doc` is spf13/cobra v1.10.2's `doc` package (man pages, markdown, reStructuredText
and yaml, single pages and whole trees: `GenMan`, `GenManTree`, `GenMarkdown`,
`GenMarkdownTree`, `GenReST`, `GenReSTTree`, `GenYaml`, `GenYamlTree` and their
`...Custom` variants), ported with the same API onto this repository's `cobra` and
`pflag`; the changes are the import paths and, in `md_docs.go` and `rest_docs.go`, the
unexported `printOptions` and `printOptionsReST` no longer return an always-nil error.
As upstream, the tree generators build file names from the command path unsanitised, so
command names must come from your own code, never from user input. It is a nested module,
`github.com/go-hamadryad/hamadryad/cobra/doc`, because upstream needs
[go-md2man](https://github.com/cpuguy83/go-md2man) and a yaml encoder and the root
module must keep zero third-party dependencies: `go get
github.com/go-hamadryad/hamadryad/cobra/doc` pulls them in, the root module does not.
Its tags are `cobra/doc/vX.Y.Z`. The oracle module generates the same command tree
through upstream and through this package and asserts the man, markdown, reST and yaml
output byte-identical.

## Licence

BSD-3-Clause, see [LICENSE](LICENSE). The files derived from cobra are Apache-2.0,
see above.
