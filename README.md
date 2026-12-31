# hamadryad

[![Go Reference](https://pkg.go.dev/badge/github.com/go-hamadryad/hamadryad.svg)](https://pkg.go.dev/github.com/go-hamadryad/hamadryad)
[![ci](https://github.com/go-hamadryad/hamadryad/actions/workflows/ci.yml/badge.svg)](https://github.com/go-hamadryad/hamadryad/actions/workflows/ci.yml)
[![License: BSD-3-Clause](https://img.shields.io/badge/license-BSD--3--Clause-blue.svg)](LICENSE)
[![status: v0.19.2](https://img.shields.io/badge/status-v0.19.2-orange.svg)](https://go-hamadryad.github.io/docs/latest/status/)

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
> **The latest release is v0.19.2** (see "v0.8.0 to v0.19.2" below, and the upgrade
> notes there and under "Flag plans": rerun `hamadryad gen`); no wall-time
> speed-up over upstream cobra is claimed; the start-up gains over upstream on this page
> are allocation counts, which are exact; the timings it quotes come from one-core
> GitHub-hosted CI runs (the hamadryad runs each with their own A/A floor; the fwimg
> starting study in "Why" has two runs and no A/A control), and are not the accepted #28
> wall-time verdict, which needs startbench on fractal (Zen 4) with A/A and perf stat. The rest of this page is the intent, not features that exist.
>
> Differences from upstream cobra: on Windows the "started by Explorer" check
> is ours (`syscall`) instead of the `mousetrap` module, so the module keeps zero
> third-party dependencies. The `doc` generators are in their own module,
> `github.com/go-hamadryad/hamadryad/cobra/doc` (see "The doc generators" below).

## `shellwords`: a POSIX word splitter for `SetArgs`

`github.com/go-hamadryad/hamadryad/shellwords` turns a command line such as
`--exclude "Library/Application Support"` into the words cobra's `SetArgs`
takes, following POSIX.1-2024 XCU 2.2 (Quoting) and 2.3 (Token Recognition).
`Split` never expands, so `$NAME`, globs and `~` come back literally, unlike
in `sh`. It refuses, with a `*SyntaxError` carrying a byte offset, every
construct that would make its word boundaries differ from `sh`'s: an unquoted
`| & ; < > ( )`, a `#` that starts a word, an unquoted newline, `$'`, `${`,
`$(` and backquotes (also inside double quotes, and also when a
backslash-newline sits after the `$`), an unquoted `$"`, an unterminated quote, a
trailing backslash and a NUL byte. It is not a validator for a string you
pass to `sh`. Input is bounded by `MaxInput` (1 MiB) and split in linear
time; the words share one buffer (use `strings.Clone` to keep one). `Join` is
the inverse and quotes only the words that need it.

**Behaviour change for callers moving from `strings.Fields`:** unquoted
`( ) & ; < > |`, a word-initial `#` and a newline are refused (quote them,
for example `'/Program Files (x86)'`), and CR no longer separates words.

```go
words, err := shellwords.Split(`--exclude "Library/Application Support"`)
// ["--exclude" "Library/Application Support"]
cmd.SetArgs(words)
```

It adds no dependency to the main module; the comparison with `google/shlex`
and `mvdan.cc/sh/v3/shell` is in its own module, `tools/bench/shellwords`.

## `flagtypes`: enum and union flag values

`github.com/go-hamadryad/hamadryad/flagtypes` adds three value types that
satisfy `pflag.Value` (so they work with `Var` in our pflag and in upstream
pflag) and plug into completion through `Completion[C, D]`, which fits both our
cobra and upstream cobra: `Enum[E]` (one name out of a table, optional aliases,
ASCII `FoldCase`), `EnumSlice[E]` (comma list, enumflag's replace-then-merge
semantics) and `Union[T]` (ordered forms such as `auto|<bytes>` or
`<index>|<GPT name>|<UUID>`, with a `name:` prefix to force a form). The
package has no dependency, no reflection, no regexp and no package-level init
work: a 20-choice table adds 0 allocations before `main`, and registering an
enum costs 6 allocations where enumflag costs 33 to 40. Differential tests
against enumflag v2.2.1, upstream pflag and cobra live in the nested module
`flagtypes/internal/oracle`. Design and numbers: `design/flag-enum-union.md`.

## Drop-in modules (step 4 of [#28](https://github.com/go-hamadryad/hamadryad/issues/28))

A program that imports `github.com/spf13/cobra`, `github.com/spf13/pflag` and
`github.com/spf13/cobra/doc` switches to hamadryad with two `replace` lines and
no change to its code. The modules are generated by `tools/clistart/cmd/shimgen`
and committed under [`dropin/`](dropin); each declares the upstream path, as the
[`replace` rules](https://go.dev/ref/mod#go-mod-file-replace) require:

```
replace github.com/spf13/cobra => github.com/go-hamadryad/hamadryad/dropin/cobra vX.Y.Z
replace github.com/spf13/pflag => github.com/go-hamadryad/hamadryad/dropin/pflag vX.Y.Z
```

Use the SAME `vX.Y.Z` on every `dropin` replace line (the three modules are
tagged together). Keep your existing `require github.com/spf13/cobra v1.10.2` and
`require github.com/spf13/pflag` lines as `go mod tidy` wrote them against
upstream cobra: `dropin/cobra` requires pflag v1.0.9, exactly what upstream cobra
v1.10.2 requires, so the two `replace` lines are all a go.mod needs (tested with
the default `-mod=readonly`). `dropin/cobra` carries `cobra/doc` as upstream does
(go-md2man and yaml become requirements, as upstream's are).

**The `flag` bridge costs start-up.** Upstream has `(*pflag.FlagSet).AddGoFlagSet`,
`AddGoFlag`, `CopyToGoFlagSet`, `pflag.PFlagFromGoFlag` and `pflag.ParseSkippedFlags`,
which need the std `flag` package; linking it costs every binary 2 allocations and
about 53 KB before `main`. `dropin/pflag` leaves them out, so a program that does
not use them starts with exactly the allocations of the import-path build (measured
in `oracle/dropin_test.go`). A program or any of its dependencies that calls them
replaces `dropin/pflag` by `dropin/pflag-bridge`, which has upstream's methods and
pays the 2 allocations (such a program does not compile against `dropin/pflag`):

```
replace github.com/spf13/pflag => github.com/go-hamadryad/hamadryad/dropin/pflag-bridge vX.Y.Z
```

Design, versioning and what to do when `replace` is not possible (a versioned
`go install pkg@version`): [design/drop-in-modules.md](design/drop-in-modules.md).

## v0.8.0 to v0.19.2

Release notes: <https://github.com/go-hamadryad/hamadryad/releases>. Each line
summarises that release's "What's Changed" entries; details of `gen` are in the section
below.

- **v0.8.0** ([#38](https://github.com/go-hamadryad/hamadryad/pull/38)): `hamadryad gen`
  generates for the cobra the CLI actually imports.
- **v0.9.0** ([#41](https://github.com/go-hamadryad/hamadryad/pull/41)): `cobra` drops its
  package-level regexp.
- **v0.10.0** ([#39](https://github.com/go-hamadryad/hamadryad/pull/39)): new package
  `shellwords`, a POSIX word splitter for cobra's `SetArgs` (see above).
- **v0.11.0** ([#43](https://github.com/go-hamadryad/hamadryad/pull/43)): `hamadryad gen`
  kills the whole process tree on interrupt and locks with the kernel.
- **v0.12.0** ([#40](https://github.com/go-hamadryad/hamadryad/pull/40)) and **v0.13.0**
  ([#42](https://github.com/go-hamadryad/hamadryad/pull/42)): new package `flagtypes`, enum
  and union flag values for pflag and cobra (see above); v0.13.0 makes a wrapped `Skip`
  fail closed and names a union form once.
- **v0.14.0** ([#44](https://github.com/go-hamadryad/hamadryad/pull/44)): `gen` keeps its
  lock file out of the package directory.
- **v0.15.0** ([#45](https://github.com/go-hamadryad/hamadryad/pull/45)): `gen` always takes
  the cache-file lock together with the directory `flock`; the Windows 128-bit id falls
  back only on "unsupported". **v0.15.1**
  ([#46](https://github.com/go-hamadryad/hamadryad/pull/46),
  [#47](https://github.com/go-hamadryad/hamadryad/pull/47)): comment, README and help-text
  tidy, and four LOW review findings cleared.
- **v0.16.0** ([#48](https://github.com/go-hamadryad/hamadryad/pull/48)): `gen` sends SIGTERM
  to the process group before SIGKILL; a Job Object on Windows.
- **v0.16.1** ([#49](https://github.com/go-hamadryad/hamadryad/pull/49)): `hamadryad gen` takes a
  module-wide lock so two packages of one module take turns.
- **v0.16.2** ([#50](https://github.com/go-hamadryad/hamadryad/pull/50)): a `gen` refusal
  names the object that refused.
- **v0.16.3** ([#51](https://github.com/go-hamadryad/hamadryad/pull/51)): the `shellwords`
  `TestLinear` test asserts a growth ratio, not a wall-clock bound.
- **v0.17.0** ([#54](https://github.com/go-hamadryad/hamadryad/pull/54)): the pre-built
  tables are on by default on the default route; `-tags hamadryad_notables` switches them
  off (see "`hamadryad gen`" below).
- **v0.18.0** ([#56](https://github.com/go-hamadryad/hamadryad/pull/56)): flag plans,
  slices S1/S2 of `design/compile-time-tree.md` (next section). **A MINOR, breaking
  release: rerun `hamadryad gen` or your generated test fails.**
- **v0.19.0** ([#62](https://github.com/go-hamadryad/hamadryad/pull/62)): when the tables
  of a default-route CLI stay opt-in, `hamadryad gen` warns on stderr and the generated
  file's header records why, without any path of your machine; a test now builds a
  default-route CLI without tags. **Upgrading: rerun `hamadryad gen`.** The generated test
  (`-tags hamadryad`) hashes `go.mod` and `go.sum`, so the version change alone makes it
  fail until you do.
- **v0.19.1** ([release](https://github.com/go-hamadryad/hamadryad/releases/tag/v0.19.1)):
  `pflag` fix. When two flag sets share a flag (`AddFlagSet`) and one of them has a
  normalize function that renames it, the other set still finds the flag by the name it
  registered, as upstream does; earlier releases answered to the new name instead. Two flags that
  a normalize function brings to one name now also behave as upstream's, except that `Visit`
  and `NFlag` can still differ in rare cases. No API change.
  **Upgrading: rerun `hamadryad gen`**, for the same reason as v0.19.0.
- **v0.19.2** ([release](https://github.com/go-hamadryad/hamadryad/releases/tag/v0.19.2)):
  `cobra` fix. In a command tree that uses a normalize function
  (`SetGlobalNormalizationFunc`, or `SetNormalizeFunc` on a command's flags), the persistent
  flags a command inherits could end up under other names than upstream's. Such trees now
  start by the longer path upstream takes; the others are not affected. No API change.
  **Upgrading: rerun `hamadryad gen`**, for the same reason as v0.19.0.

## Flag plans (v0.18.0)

**Upgrading to v0.18.0: rerun `hamadryad gen`.** Below v1 a breaking change is a MINOR
release. The generated tables now hold plans, and the generated test compares them with
the live command tree, so a consumer that upgrades without regenerating sees that test
fail. A binary whose tables hold no `Plans` behaves exactly as before. The tables
themselves have been on by default since v0.17.0; `-tags hamadryad_notables` is the
opt-out, and the plans follow the same build constraint as the tables.

`hamadryad gen` now also records, for every flag set of the tree, how many flags
the set holds in total (`Plans` in the generated file, `cobra.FlagPlan`). At run
time a set whose name and first own flag match a plan sizes its flag list once,
instead of growing it about seven times. A plan that does not match, is corrupt or
belongs to another program is ignored: the set is then built exactly as before,
and `go test` fails (`VerifyPrebuilt`) when the plans are stale. The `Flag`
structs stay one allocation each: allocating them as one slab was built and
measured, and removed because it cost wall time (page faults on size classes the
program otherwise never touches;
[#28, comment 7420260400](https://github.com/go-hamadryad/hamadryad/issues/28#issuecomment-7420260400)).

Allocations per run (`testing.AllocsPerRun`, exact; every row is the same build,
only the tables registered change):

| tree and run | upstream | v0.7.0, no tables | v0.7.0, tables | tables + plans (list size only) |
|---|---|---|---|---|
| fwimg-shaped build | 133 | 105 | 105 | 92 |
| fwimg-shaped `--version` | 228 | 127 | 127 | 114 |
| fwimg-shaped `--help` | 691 | 505 | 192 | 179 |
| fwimg-shaped `info x` | 232 | 131 | 131 | 118 |
| stamp-shaped build | 29 | 23 | 23 | 20 |
| stamp-shaped `--pretool` | 125 | 46 | 46 | 43 |
| lz4c `RootCmd` | 18 | 14 | 14 | 12 |
| lz4c `RootCmd` + `--help` | 119 | 88 | 40 | 37 |

What the plans add on top of the tables is the removal of the list growths: 13
allocations on the large tree's build, 3 on stamp's, 2 on lz4c's. Plans alone,
without tables, give 92, 114, 492, 118, 20 and 43 on the fwimg and stamp rows.
Wall time is not measured here.

On the real fwimg pilot (`testing.AllocsPerRun`, exact, with tables;
[#56](https://github.com/go-hamadryad/hamadryad/pull/56)), the `RootCmd` build goes
from 111 to 98 allocations and `RootCmd` + `--help` from 198 to 185. **There is no
wall-time verdict**: on `--help` and `--version` (linux/amd64, startbench, 3
byte-identical copies, A/A floor 13.9 and 14.3 µs, about 1.4 % of the medians) the
combined verdict is "not measurable" in every run: a few single copies read +1.5 to
1.9 % slower, but no run has all three copies agreeing. v0.18.0 is an allocation
reduction that costs no measurable wall time; it is not a speed-up. The tables are on
by default on the import-path (`cobra`) route; the drop-in route still needs
`-tags hamadryad`.

Package initialisation on a real binary (`GODEBUG=inittrace=1`, lz4c with tables
and plans): `init main` 0 allocations, `init github.com/spf13/cobra` 12 (856 B),
`init github.com/spf13/pflag` 2 (160 B), the same as without tables. The generated
file holds the plans as one static literal, and registering stores slice headers
and a non-capturing function, so it allocates nothing. A test builds a generated
binary and asserts these ceilings.

The plans reach `pflag` through one method, `FlagSet.RegisterPlans`, that cobra
calls by interface assertion: a consumer that replaces only cobra and keeps
upstream pflag still builds, takes no plan and allocates as before (a test builds
that consumer).

Upgrade note: tables generated by v0.7.0 or earlier hold no plans. They keep
working at run time, but the generated test now fails with "flag plans differ ...
regenerate with `hamadryad gen`". Regenerate once.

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
  one core (`taskset -c 0`, `GOMAXPROCS=1`), 400 interleaved rounds, `--version`
  medians in µs): fwimg 1253 (v0.3.0), 1247
  (v0.4.0), 1241 (v0.4.0 again); replystamp 2102, 2086, 2106; lz4c 1671, 1679, 1675.
  The gain is the allocation count, which a larger host program pays for in GC.

## `hamadryad gen` (v0.3.0): pre-built help and usage

Only the **help and usage text** is pre-built so far; completion, `--version` and the
command tree itself are not.

```
go run github.com/go-hamadryad/hamadryad/cmd/hamadryad gen [DIR]   # DIR defaults to .
go build ./...                    # default route: tables are on (-tags hamadryad_notables: off)
go build -tags hamadryad ./...    # drop-in route (spf13/cobra replaced): opt-in
```

`gen` runs the CLI's own `RootCmd()`, renders the default help and usage of every
command, and writes immutable tables to `zz_hamadryad_prebuilt.go` plus a generated
test, `zz_hamadryad_prebuilt_test.go`. Both routes work, and `gen` follows the one the
CLI uses: it imports `github.com/go-hamadryad/hamadryad/cobra` (the default route), or
`github.com/spf13/cobra` replaced by `dropin/cobra` (the drop-in route). It reads the
package's own imports, falling back to its transitive dependencies when `RootCmd`
comes from a subpackage, and refuses a package that resolves to both or to neither,
because tables registered into a cobra the CLI does not run on would never be used.
A previous `zz_hamadryad_prebuilt.go` written by `gen` is set aside during the run and
put back, with `go.mod` and `go.sum` untouched, if the run fails. SIGINT, SIGTERM,
SIGHUP and SIGQUIT end the update's whole process tree and restore the directory. On
Unix the tree's process group is sent SIGTERM first, and SIGKILL after five seconds if
a member is still running, so `go run` and `go test` can clean up after themselves: after
Ctrl-C, a tree that ignores SIGTERM ends about five seconds later, and up to about seven
when a survivor also holds the output pipes open (the pipe grace is two seconds). On
Windows the tree is in a Job Object and is terminated at once (there is no signal to
ask it to stop); a descendant started in the instant between the child's start and its
assignment to the job is not covered. If the Job Object cannot be created or joined,
`gen` warns on stderr and falls back to `taskkill /T /F`.

**Lock.** Two runs cannot touch one directory, and nothing is left in the package for
`git add -A` to commit. On Unix other than Solaris, illumos and AIX, `gen` takes two
exclusive locks, always in this order: a 0-byte file under the user cache directory
(`os.UserCacheDir()/hamadryad/genlock/<device-inode or volume-fileindex of the package>.genlock`,
named by the directory's identity, not its spelling), then `flock(2)` on the package
directory itself. The directory lock is the directory's inode, so a symlink, a case
variant of the path (case-insensitive macOS volumes) and any `HOME` exclude each other;
the cache file excludes runs that share a cache directory. Both are inherited by the
child (`go run`), so they outlive a killed `gen` until the last process of the update
exits. Holding both matters where the directory lock can fail for a moment (ENOLCK:
kernel lock records exhausted, an NFSv3 lockd timeout): a run that gets that error is
still excluded by the cache file the other run holds. Linux NFS and CIFS cannot lock a
directory at all (EBADF, ENOLCK, ENOTSUP): there the cache file alone is the lock.
On Windows, Solaris, illumos and AIX only the cache file is locked.

Limits. Runs under different cache directories (another `HOME`, `XDG_CACHE_HOME` or
`LocalAppData`) are not excluded through the cache file, only through the directory
lock, so on Windows, the fcntl platforms and NFS/CIFS they are not excluded at all. If
the cache directory cannot be used for a lasting reason (not absolute, no `HOME`, no
permission to write there: EACCES, EPERM, EROFS) or its file system does not support
locks (the lock call answers ENOTSUP, EOPNOTSUPP or EBADF), `gen` does not fail where the
directory lock works: it keeps to the directory lock alone, which excludes less (not
runs under different cache directories, and the transient-ENOLCK window above is open
again there). Any other failure on the cache file (EMFILE, ENFILE, ENOSPC, EIO) may be
transient and refuses. So does ENOLCK on the cache lock, for the same reason: ENOLCK can
be transient on a local kernel, and a run that went on without the cache lock could run
beside another that took the cache lock and then got ENOLCK on the directory. The
refusal names the cache file and says its file system could not lock it. A `HOME` on NFS
whose lockd is unreachable therefore refuses, a deliberate change from v0.14.0
(ENOLCK on the directory while the cache lock is held is unchanged: the cache keeps the
exclusion). Where nothing can lock (no cache, no directory lock) it refuses and names
the variable to set (`LocalAppData` on Windows, `HOME` on macOS, `XDG_CACHE_HOME` or
`HOME` on other Unix; there is no fallback location). The cache file stays on purpose (deleting a lock file races) and the
file of a deleted package stays, so you may delete `genlock/` when no `gen` runs. On
Windows the identity is the 128-bit FILE_ID_INFO, and only an "unsupported" answer
(ERROR_INVALID_FUNCTION, ERROR_NOT_SUPPORTED, ERROR_INVALID_PARAMETER, no such export)
falls back to the 64-bit index; any other error refuses, so a transient failure cannot
name one directory two ways. On Windows only `gen` holds the lock; on Solaris, illumos
and AIX it is an fcntl record lock, per process and not inherited. On Plan 9 and other
systems with neither, there is no lock.

`gen` v0.13.0 and earlier locked a `zz_hamadryad_prebuilt.go.genlock` inside the
package; this `gen` does not use it, so an older and a newer `gen` do not exclude each
other on one directory. Such a leftover file is not deleted by this one; delete it once
no older `gen` runs.

Because the child inherits the lock, a helper process that your own test leaves running
(a daemon started in `TestMain`, a stray `sleep`) keeps the directory locked after `gen`
has exited, and the next run is refused with "another hamadryad gen, or a process it
started, is running". `lsof` or `fuser` on the path named in the error names the holder; the lock
frees when it exits. A signal that was ignored when `gen` started (`nohup` ignores
SIGHUP) stays ignored. If the update succeeds but a leftover background process keeps
its output open, `gen` prints a warning and keeps the new tables.

The packages of one module share `go.mod` and `go.sum`, so a second lock, the module
lock, makes two `gen`s on different packages of one module take turns (a `gen` on the
same package is refused, as above). Unlike the package lock it waits, and prints one
line on stderr naming the lock file when it starts to wait (`lsof` or `fuser` on it names
the holder). It is built like the package lock: the module's root directory is locked
itself, and the cache file `<identity>.modlock` as well when the cache is usable, so a
missing `HOME` or a read-only cache does not stop `gen`. It is not handed to the update,
so a background process your test leaves running cannot keep other packages waiting
(only the package lock outlives a `gen` that was killed). The wait is not first come,
first served: with three or more `gen`s, whichever polls first after a release goes on.
A `gen` on a subpackage holding the module lock makes a `gen` on the module's root package
refuse (its package lock is the module root) instead of wait.

On the module's root package, the package lock and the module lock would be the same
directory, so the update is not handed the directory either, only the cache file
`<identity>.genlock`. The cost: while `gen` runs the directory stays locked by `gen`
itself, but an update orphaned by a killed `gen` is then covered only by that cache file,
and by nothing when there is no usable cache (no `HOME`). A second `gen` on the root
package can start beside such an orphan; it never makes a `gen` on a subpackage wait.

- **Build tag.** On the default route (the CLI imports
  `github.com/go-hamadryad/hamadryad/cobra`) the tables file is
  `//go:build !hamadryad_notables`: the tables are active in a plain `go build`, and
  `-tags hamadryad_notables` switches them off. `gen` emits that only when the CLI
  resolves to hamadryad's cobra both tagless and under `-tags hamadryad`; otherwise
  (a subpackage `RootCmd` that switches cobra by tag) it keeps `//go:build hamadryad`,
  records why in the file's header, and prints on its own stderr:
  `hamadryad gen: warning: your CLI will NOT use the tables unless it is built with
  -tags hamadryad: zz_hamadryad_prebuilt.go stays opt-in because <reason>`. On the drop-in route (the CLI imports `github.com/spf13/cobra`,
  replaced by the drop-in module) the tables file stays `//go:build hamadryad`, because
  without the replace upstream cobra has no `RegisterPrebuilt`: build with
  `-tags hamadryad` to use it. The generated **test** is `//go:build hamadryad` on both
  routes: its input hash covers `go.mod` and `go.sum`, so run tagless it would fail on
  every dependency bump. Verification is therefore opt-in
  (`go test -tags hamadryad`); a plain `go test` neither checks the tables nor their
  input hash. What is checked tagless is only the runtime per-command signature, which
  makes a stale table fall back to live rendering rather than print stale text.
  Tables generated by an older `gen` (`//go:build hamadryad` on the default route) keep
  working as opt-in; re-running `gen` switches a default-route CLI to on-by-default.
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
  (`TestNoStdFlagInPflagDeps`, `TestNoStdFlagInCobraDeps`, `go list -deps`) fails if either gains it.
  The same holds for `regexp` (`TestNoRegexpInPflagDeps`, `TestNoRegexpInCobraDeps`).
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
run 46268832402, job `write-ab`, `taskset -c 0`, medians of 400 rounds, two plain
runs, no A/A control): the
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
