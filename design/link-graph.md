# What links a hamadryad CLI to its size

Question: [ceiling.md](ceiling.md) finds a hand-written CLI 112 to 167 us
faster than hamadryad and about 1.1 MB smaller. Which linked packages make up
that difference, and which can go while the cobra API stays?

Code: `tools/ceiling/internal/linkgraph` and `tools/ceiling/cmd/linkgraph`.
Nothing in `cobra`, `pflag` or `dropin` changed. The variants are rewritten
copies of the sources, made outside the repository.

From `tools/ceiling`:

```sh
go run ./cmd/linkgraph variants build --repo <clone> --out <dir>
go run ./cmd/linkgraph size table <dir>/fwimg-ham <dir>/fwimg-min
go run ./cmd/linkgraph size diff <dir>/fwimg-min <dir>/fwimg-ham
go run ./cmd/linkgraph deps reflect <dir>/fwimg-ham.dumpdep
go run ./cmd/linkgraph init report <inittrace output>
```

go1.27.5, `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 -trimpath`. "Loaded" is the
sum of the `SHF_ALLOC` sections; DWARF and the symbol table are not in it. File
sizes differ a little from ceiling.md (fwimg ham 3,488,689 here, 3,523,291
there): the variants are built from a copy of the repository, with `-trimpath`.

## Result

- Removing `text/template` saves 125,326 loaded bytes. Removing it together
  with `net` saves 283,186, 37 % of the 763,471-byte gap to `min`.
- `encoding/csv` costs 8 to 16 bytes here: the pilots link none of its symbols.
  It is not worth touching.
- **The ReflectMethod hypothesis is false.** No symbol carries
  `<ReflectMethod>` in `up`, `ham`, `min`, `bare` or any variant, of either
  pilot. Method pruning is not disabled. (A test has a positive and a negative
  control for the detector.)
- `text/template` costs what it does because it is **imported**. It is reached
  through `go:main.inittasks -> text/template..inittask -> text/template.init
  -> text/template.init.func1` (the builtin function table). A copy of the
  `notemplate` variant that keeps only `import _ "text/template"` is 2,527,952
  bytes loaded, against 2,527,976 for `ham`: the whole saving comes from the
  import, none of it from the calls.
- Wall time (see Timing): removing template and net together (`all three`) is
  **20.8 to 36.1 us faster** than `ham`, resolved on every path timed, 2.5 to
  3.6 % of a start. Removing `text/template` alone is resolved on one of the
  eight rows of the Timing table (-4.1 us); removing `net` alone on none.
- For plain `go install` there is no route that is source-compatible at the
  core import path, but there is one that keeps strict parity in the drop-ins:
  move the net flags and the template setters to subpackages, as was done for
  std `flag`. None of the 16 scanned repositories that require hamadryad uses a
  symbol that would move.

## Attribution of ham - min (fwimg, loaded bytes)

Total +763,471: `.text` +302,976, `.gopclntab` +258,167, `.go.type` +93,936,
`.rodata` +77,888, `.noptrdata` +22,016, `.data` +6,144, other +2,344.

Bytes that symbols name (+337,079):

| package | bytes | | package | bytes |
|---|---:|---|---|---:|
| hamadryad/cobra | 69,390 | | strings | 15,146 |
| time | 42,490 | | sort | 9,102 |
| `go:` symbols | 38,288 | | internal/bisect | 7,998 |
| hamadryad/pflag | 32,924 | | slices | 7,552 |
| reflect | 24,031 | | unique | 6,327 |
| text/template | 23,101 | | net | 5,856 |
| runtime | 20,230 | | fmt | 2,061 |

Not covered by symbols (+426,392): `.gopclntab` 218,400, `.go.type` 93,936,
`.rodata` 73,630, `.noptrdata` 20,559, `.text` 12,220, others 7,647. The
per-package figures are therefore **lower bounds**; the variant differences
below include these parts.

`fmt` is not the gap: `min` already links it (38,654 bytes against 40,715).

## Variants

fwimg; page faults are `wait4` median `minflt` per path (fwimg `--version`,
`--help`, `info x`; stamp `--pretool`, `--help`); init figures are the
`GODEBUG=inittrace=1` totals of `fwimg --version`.

| variant | loaded bytes | saved | file bytes | minflt (5 paths) | init allocs / bytes | ReflectMethod |
|---|---:|---:|---:|---|---:|---|
| up | 2,752,512 | | 3,806,967 | not measured | 108 / 20,184 | none |
| ham | 2,527,976 | 0 | 3,488,689 | 118 119 118 117 117 | 77 / 5,728 | none |
| notemplate | 2,402,650 | 125,326 | 3,309,827 | 114 115 114 114 114 | 75 / 5,656 | none |
| nonet | 2,501,325 | 26,651 | 3,450,356 | 117 118 117 115 115 | 56 / 4,208 | none |
| nocsv | 2,527,960 | 16 | 3,487,961 | 118 119 118 117 117 | 77 / 5,728 | none |
| all three | 2,244,782 | 283,194 | 3,084,316 | 112 112 112 109 109 | 29 / 3,096 | none |
| min | 1,764,505 | 763,471 | 2,408,402 | 102 102 100 98 100 | 21 / 1,368 | none |

Template and net without csv: 2,244,790 loaded bytes (saves 283,186).

The savings are not additive (125 + 27 + 0 is far below 283).
`internal/godebug`, `internal/bisect` and `unique` leave the binary only when
both go. Inference: each of `net` and `text/template` keeps them linked on its
own. `net/url` (901 bytes) leaves with `text/template` alone. `internal/sync`
never leaves: 10,907 bytes in `ham`, `notemplate` and `nonet`, 6,216 in
`all three`.

Two more recipes of `variants build`, both of which change nothing but the
size: `tmplnet` (template and net, csv kept) and `importonly` (`notemplate`
plus `import _ "text/template"`, the control of the second Result bullet).

The stamp pilot moves alike: ham 2,499,067, notemplate 2,373,713, nonet
2,472,468, nocsv 2,499,051, all three 2,215,869, min 1,763,384.

`TestVariantsLink` checks on the linux/amd64 builds that each variant no longer
imports or links what it claims to remove, and that `ham` does. For
`encoding/csv` only the import is checked: the pilots call no slice or map flag,
so `ham` links no symbol of it either.
`TestVariantsMatchHam` checks that every variant has the stdout, stderr and
exit code of `ham` on the ceiling paths. Those paths use **no slice or map
flag, no IP flag and no custom template**: the equality says nothing about
what each variant gives up.

| variant | gives up |
|---|---|
| notemplate | `Set{Usage,Help,Version}Template` strings are written verbatim; the default templates are already Go code and are unchanged |
| nonet | the `IP`, `IPMask`, `IPNet`, `IPSlice`, `IPNetSlice` flag API |
| nocsv | quoting in slice and map flag values: they split at every comma |

## Exported API that names each package

| package | exported API | route that keeps source compatibility |
|---|---|---|
| text/template | `cobra.AddTemplateFuncs(template.FuncMap)`. `AddTemplateFunc` and `Set*Template` name no type of it but need it to execute | a build tag, default unchanged (below) |
| net, net/netip | the `pflag` `IP*`, `GetIP*` and `ParseIPv4Mask` functions and methods, with `net.IP`, `net.IPMask`, `net.IPNet` in their signatures | a build tag, default unchanged |
| net/url | none; linked through `text/template` | goes with `text/template` |
| reflect | `cobra.Gt` and `cobra.Eq` take `any` and use it | goes with `text/template` (25,328 left, `min` has 25,032) |
| time | `Command.Context`, `ExecuteContext`, `SetContext` name `context.Context`, whose `Deadline` returns `time.Time`; `pflag` `Duration` and `Time` flags | none found |
| encoding/csv | none; behaviour of slice and map flags | not needed |
| fmt | not examined: `min` links it too | not examined |
| cobra, pflag | the API itself | none |

**No route removes a package automatically** when a program does not call the
API: Go initialises every imported package, and the import is what costs
(measured above for `text/template`; inference for `net`). So the linker
cannot do it, and a closure installed by `Set*Template` would save nothing.

A route that keeps the core import path source-compatible is therefore a choice
of the program's builder:

```go
//go:build hamadryad_notemplate   // and the file without the tag: //go:build !hamadryad_notemplate
```

Without the tag nothing changes. With it, `cobra` does not import
`text/template`. `AddTemplateFuncs` can then take `map[string]any`:
`template.FuncMap` is assignable to it, so calls still compile (inference; a
program that stores `cobra.AddTemplateFuncs` in a typed function variable
would not). A `net` tag would remove the IP flag functions, so a program that
uses them fails to compile with the tag and works without it (inference).

## Another route: functions in subpackages

A build tag never reaches a program installed with plain `go install`. Moving
the API does. This repository already made that trade for std `flag`: the
`FlagSet` methods that name it became functions in `pflag/goflag`, the core lost
them, and `shimgen` turns the functions back into methods for the drop-in
([drop-in-modules.md](drop-in-modules.md), "The std flag bridge"). Speed beats
parity at the core; the drop-in modules keep strict parity. So the route below
is **not source-compatible at the core import path, but keeps strict parity in
the drop-ins**. Nothing here is implemented.

### net: `pflag/netflag`

- The `IP`, `IPMask`, `IPNet`, `IPSlice` and `IPNetSlice` definers and getters,
  and `ParseIPv4Mask`, move there. Methods become functions taking
  `*pflag.FlagSet` first: `netflag.IPVar(cmd.Flags(), &addr, ...)`.
- No private state is needed for flags: `VarP` and `Lookup` are exported, and
  `Value.Type`/`String` cover what `getFlagType` does. The type-mismatch error
  text must be copied. `*NotExistError` has private fields, so for a missing
  flag the getter returns the error of an existing getter (`f.GetString(name)`).
- The slice flags need the generic `sliceValue`, `readAsCSV`, `appendCSV` and
  `quoteRemover`, all private. Move them to a `pflag/internal` package that both
  `pflag` and `netflag` import (and `shimgen` carries), rather than copy them.
- `defaultIsZeroValue` (`pflag/usage.go`) type-switches on the three scalar net
  values. That case goes; the `default` branch already answers "zero" for
  `<nil>`, and these types never print `false`, `0` or an empty string. Only a
  hand-edited `Flag.DefValue` would read differently. No hook is needed.

### text/template: two shapes

| | (a) core keeps the setters, engine in `cobra/tmpl` | (b) setters leave core |
|---|---|---|
| `Set{Usage,Help,Version}Template`, `AddTemplateFunc(s)` | stay in core | functions in `cobra/tmpl`: `tmpl.SetHelpTemplate(cmd, s)` |
| missing import | panic when the help is printed | compile error |
| `AddTemplateFuncs` signature | `map[string]any` | unchanged (`template.FuncMap`) |
| `gen` adding the import | partial | not needed |

**(b) is the recommendation.** No technical reason against it was found. (a)
fails only when the affected help, usage or version is printed, so a test suite
that prints none of them does not see it.

How (b) reaches the private fields: `cobra/internal/tmplhook` holds one
function variable that stores a template text and its executor on a command.
`cobra` assigns it (a top-level function, no allocation, as `goflaghook`);
`cobra/tmpl` calls it. The hook package imports only `io`, and `cobra` never
imports `cobra/tmpl`, so the variable does not keep the engine linked
(inference from the linker rules; to confirm by size on the implementation).
The `*Template()` getters and the default template texts stay in core.
`templateFuncs` moves to `cobra/tmpl`, with the helpers it names (`trim`,
`rpad` and the rest, private to `cobra`): copied or hooked. `cobra.Gt` and
`cobra.Eq` stay exported in core and are dropped by dead-code elimination when
nothing calls them.

### What the implementation must handle

- **`shimgen` does not generalise yet.** `bridgeSource` and `generate` read one
  file, `pflag/goflag`, require a first parameter named `f`, and write the
  result only into `pflag-bridge`. Here two more folded packages go into
  `dropin/pflag`, `dropin/pflag-bridge` and `dropin/cobra`; the receiver is
  `*FlagSet` or `*Command`; `ParseIPv4Mask`, `AddTemplateFunc(s)` and the
  helpers stay plain functions; the new `internal` packages must be carried.
- **`pflag.CommandLine`.** `commandline_gen.go` imports `net` for the
  package-level `IP*` functions. The generator must skip them in core (core
  users write `netflag.IPVar(pflag.CommandLine, ...)`), and the drop-ins must
  still get `pflag.IPVar` and the rest, from a file `shimgen` adds.
- **The start-up equality test.** A drop-in keeps linking `net` and
  `text/template`, so its start-up stays as today, but the import path gets
  faster and `TestDropInStartupAllocsEqualImportPath` (`oracle/dropin_test.go`)
  will fail. It should compare the drop-in with an import-path program that
  also imports `netflag` and `cobra/tmpl`.
- `hamadryad gen` and the prebuilt plans name no net value type and no template
  (by grep), so no change is expected there.

### Who uses what would move

`tools/clistart/cmd/apiuse`, extended to count the hamadryad import paths, on
the default branch of the 16 repositories whose root `go.mod` requires
hamadryad (`gorequires --module`, 2026-12-26): 16 read, 22 modules, 0 unread.
**No use of any symbol that would move**: no `Set*Template`, no
`AddTemplateFunc(s)`, no net flag function or method. A text search of the same
clones, which also sees files the build constraints exclude, agrees.

Scanned: `claimward/claimward-vpn-app-osx`, `claimward/claimward-vpn-server`,
`cloud-pool-managers/garm-provider-tart`, `go-authn/bridge`,
`go-binfmt/elfpatch`, `go-binfmt/fwimg`, `go-blas/ozakimetal`,
`go-fleettools/fleettools`, `go-fleettools/offload`, `go-macos/apppkg`,
`go-macos/metallib`, `go-macos/notch`, `go-macos/notchd`,
`go-macos/tartrunner`, `go-widgets/notchterm`, `go-zpkg/seed`.

Not seen, so not counted as zero: repositories with no readable root `go.mod`
(1,145 of 2,363 answered 404: none there, or private), so also any that require
hamadryad only from a nested module; repositories newer than the inventory of
2026-12-23; other branches; and users outside the organisations of the
inventory.

## Timing

`offload startbench` on `fractal`, the host of ceiling.md (AMD Ryzen 9 7950X,
kernel 7.0.0-48, go1.27.5, one pinned core, 1-minute load 2.1 to 3.8), baseline
`ham`, 3 byte-identical copies of each binary. Each cell is the median of the
three per-copy differences, in us against `ham` (negative is faster). **Bold**
is resolved by the rule of `startbench`: copy k against copy k of `ham`, all
three copies agree in sign and **each** clears the A/A floor. A cell that is
not bold is "not measurable", even where its median exceeds the floor (four
cells: one copy or more stays under it).

| path | rounds | floor | up | notemplate | nonet | all three | min |
|---|---:|---:|---:|---:|---:|---:|---:|
| fwimg `--version` | 400 | 6.9 | **+68.1** | -7.8 | -4.9 | **-23.5** | **-120.5** |
| fwimg `--help` | 400 | 15.0 | **+97.1** | -3.4 | -8.6 | **-32.0** | **-160.1** |
| stamp `--pretool` | 400 | 7.4 | **+55.7** | +1.0 | -0.1 | **-27.2** | **-111.3** |
| fwimg `info x` | 400 | 12.5 | **+73.0** | -9.2 | -6.3 | **-28.6** | **-139.6** |
| stamp `--help` | 400 | 7.6 | **+64.4** | -6.6 | -10.2 | **-36.1** | **-127.3** |
| fwimg `--version` | 3000 | 2.6 | | **-4.1** | -1.6 | **-20.8** | |
| fwimg `--help` | 3000 | 4.4 | | -5.1 | -3.6 | **-22.7** | |
| stamp `--pretool` | 3000 | 3.2 | | -2.5 | -4.9 | **-26.2** | |

`ham` itself takes 931 to 1009 us on these paths. `all three` closes 20 to 28 %
of the distance to `min`.

Page faults on `fractal` (`--version`, first copy): up 244, ham 217, notemplate
214, nonet 216, all three 210, min 174. Over the five paths `all three` removes
7 to 11 faults of 41 to 51. The counts in the table of variants are from
another host and compare only within it.

An earlier run on a shared EPYC 7702 VM (load 5.1 to 5.8) had an A/A floor of
115 to 186 us. It resolved none of `notemplate`, `nonet`, `nocsv` and
`all three`; `min` only on two of the five paths.

### Raw reports and commands

The `startbench` reports are in [link-graph-data](link-graph-data): `zen4/`
(`t-*` 400 rounds, `l-*` 3000 rounds) and `epyc/`, where the host name is
replaced and nothing else. They hold the medians, the deltas of each copy, the
floors and the fault counts; the samples of each round were not kept.

The binaries are those of `variants build` (first block of this note), and the
commands run in its `<dir>`. On `fractal`:

```sh
offload startbench --host fractal --rounds 400 --copies 3 --max-load 8 --baseline ham "up=$PWD/fwimg-up --version" "ham=$PWD/fwimg-ham --version" "notemplate=$PWD/fwimg-notemplate --version" "nonet=$PWD/fwimg-nonet --version" "all3=$PWD/fwimg-all3 --version" "min=$PWD/fwimg-min --version" > t-version.txt 2>&1
offload startbench --host fractal --rounds 400 --copies 3 --max-load 8 --baseline ham "up=$PWD/fwimg-up --help" "ham=$PWD/fwimg-ham --help" "notemplate=$PWD/fwimg-notemplate --help" "nonet=$PWD/fwimg-nonet --help" "all3=$PWD/fwimg-all3 --help" "min=$PWD/fwimg-min --help" > t-help.txt 2>&1
offload startbench --host fractal --rounds 400 --copies 3 --max-load 8 --baseline ham "up=$PWD/stamp-up --pretool" "ham=$PWD/stamp-ham --pretool" "notemplate=$PWD/stamp-notemplate --pretool" "nonet=$PWD/stamp-nonet --pretool" "all3=$PWD/stamp-all3 --pretool" "min=$PWD/stamp-min --pretool" > t-pretool.txt 2>&1
offload startbench --host fractal --rounds 400 --copies 3 --max-load 8 --baseline ham "up=$PWD/fwimg-up info x" "ham=$PWD/fwimg-ham info x" "notemplate=$PWD/fwimg-notemplate info x" "nonet=$PWD/fwimg-nonet info x" "all3=$PWD/fwimg-all3 info x" "min=$PWD/fwimg-min info x" > t-info.txt 2>&1
offload startbench --host fractal --rounds 400 --copies 3 --max-load 8 --baseline ham "up=$PWD/stamp-up --help" "ham=$PWD/stamp-ham --help" "notemplate=$PWD/stamp-notemplate --help" "nonet=$PWD/stamp-nonet --help" "all3=$PWD/stamp-all3 --help" "min=$PWD/stamp-min --help" > t-shelp.txt 2>&1
offload startbench --host fractal --rounds 3000 --copies 3 --max-load 8 --baseline ham "ham=$PWD/fwimg-ham --version" "notemplate=$PWD/fwimg-notemplate --version" "nonet=$PWD/fwimg-nonet --version" "all3=$PWD/fwimg-all3 --version" > l-version.txt 2>&1
offload startbench --host fractal --rounds 3000 --copies 3 --max-load 8 --baseline ham "ham=$PWD/fwimg-ham --help" "notemplate=$PWD/fwimg-notemplate --help" "nonet=$PWD/fwimg-nonet --help" "all3=$PWD/fwimg-all3 --help" > l-help.txt 2>&1
offload startbench --host fractal --rounds 3000 --copies 3 --max-load 8 --baseline ham "ham=$PWD/stamp-ham --pretool" "notemplate=$PWD/stamp-notemplate --pretool" "nonet=$PWD/stamp-nonet --pretool" "all3=$PWD/stamp-all3 --pretool" > l-pretool.txt 2>&1
```

On the EPYC VM (`--version` and `--help` at 400 rounds and 3 copies, the three
other paths at 50 rounds and 2 copies):

```sh
offload startbench --host <host> --max-load 8 --wait 8m --rounds 400 --copies 3 --baseline ham "ham=$PWD/fwimg-ham --version" "notemplate=$PWD/fwimg-notemplate --version" "nonet=$PWD/fwimg-nonet --version" "nocsv=$PWD/fwimg-nocsv --version" "all3=$PWD/fwimg-all3 --version" "min=$PWD/fwimg-min --version" > t-version.txt 2>&1
offload startbench --host <host> --max-load 8 --wait 8m --rounds 400 --copies 3 --baseline ham "ham=$PWD/fwimg-ham --help" "notemplate=$PWD/fwimg-notemplate --help" "nonet=$PWD/fwimg-nonet --help" "nocsv=$PWD/fwimg-nocsv --help" "all3=$PWD/fwimg-all3 --help" "min=$PWD/fwimg-min --help" > t-help.txt 2>&1
offload startbench --host <host> --max-load 8 --wait 8m --rounds 50 --copies 2 --baseline ham "ham=$PWD/fwimg-ham info x" "notemplate=$PWD/fwimg-notemplate info x" "nonet=$PWD/fwimg-nonet info x" "nocsv=$PWD/fwimg-nocsv info x" "all3=$PWD/fwimg-all3 info x" "min=$PWD/fwimg-min info x" > t-info.txt 2>&1
offload startbench --host <host> --max-load 8 --wait 8m --rounds 50 --copies 2 --baseline ham "ham=$PWD/stamp-ham --pretool" "notemplate=$PWD/stamp-notemplate --pretool" "nonet=$PWD/stamp-nonet --pretool" "nocsv=$PWD/stamp-nocsv --pretool" "all3=$PWD/stamp-all3 --pretool" "min=$PWD/stamp-min --pretool" > t-pretool.txt 2>&1
offload startbench --host <host> --max-load 8 --wait 8m --rounds 50 --copies 2 --baseline ham "ham=$PWD/stamp-ham --help" "notemplate=$PWD/stamp-notemplate --help" "nonet=$PWD/stamp-nonet --help" "nocsv=$PWD/stamp-nocsv --help" "all3=$PWD/stamp-all3 --help" "min=$PWD/stamp-min --help" > t-shelp.txt 2>&1
```

## Recommendation

1. **Move the net flags to `pflag/netflag` and the template setters to
   `cobra/tmpl`, shape (b)**, with strict parity kept in the drop-in modules.
   It is the std `flag` trade again, it reaches plain `go install`, a program
   that needs a moved symbol fails at compile time, and no scanned program does.
   It breaks source compatibility at the core import path, so it needs a MINOR
   release that says so.
2. The expected gain is that of `all three`, 20.8 to 36.1 us and 283,000 loaded
   bytes. It was measured on rewritten copies, not on this split, and must be
   confirmed on the real implementation. Both moves are needed: template alone
   is resolved on one of the eight rows (-4.1 us; its other medians run from
   +1.0 to -9.2 us, not measurable), `net` alone on none (-0.1 to -10.2 us).
3. Build tags are not needed with this route. They remain the only route found
   that keeps the core import path source-compatible, and they do not reach
   `go install`.
4. Leave `encoding/csv` alone.
5. `time` (42 KB of symbols) is held by `context.Context` in the cobra API. No
   compatible route was found.

## Not measured

- Wall time of `tmplnet` (template and net, csv kept). `all three` was timed;
  `csv` is 16 bytes of it.
- Attribution of the unsymbolled 426 KB to packages.
- The function subpackages: not implemented, so neither their size, their
  timing nor the drop-in parity is tested.
- Any architecture other than linux/amd64.
