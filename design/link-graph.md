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
- `encoding/csv` costs 8 to 16 bytes here. It is not worth touching.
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
  3.6 % of a start. Removing `text/template` alone gains about 4 us on one path
  and is not resolved on the others; removing `net` alone is never resolved.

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

The savings are not additive (125 + 27 + 0 is far below 283). `net/url`,
`internal/godebug`, `internal/bisect`, `unique` and `internal/sync` leave the
binary only when both go. Inference: each of `net` and `text/template` keeps
them linked on its own.

The stamp pilot moves alike: ham 2,499,067, notemplate 2,373,713, nonet
2,472,468, nocsv 2,499,051, all three 2,215,869, min 1,763,384.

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
| net/url | none; linked through `text/template` and `net` | goes with both |
| reflect | `cobra.Gt` and `cobra.Eq` take `any` and use it | goes with `text/template` (25,328 left, `min` has 25,032) |
| time | `Command.Context`, `ExecuteContext`, `SetContext` name `context.Context`, whose `Deadline` returns `time.Time`; `pflag` `Duration` and `Time` flags | none found |
| encoding/csv | none; behaviour of slice and map flags | not needed |
| fmt | not examined: `min` links it too | not examined |
| cobra, pflag | the API itself | none |

**No route removes a package automatically** when a program does not call the
API: Go initialises every imported package, and the import is what costs
(measured above for `text/template`; inference for `net`). So the linker
cannot do it, and a closure installed by `Set*Template` would save nothing.

A source-compatible route is therefore a choice of the program's builder:

```go
//go:build hamadryad_notemplate   // and the file without the tag: //go:build !hamadryad_notemplate
```

Without the tag nothing changes. With it, `cobra` does not import
`text/template`. `AddTemplateFuncs` can then take `map[string]any`:
`template.FuncMap` is assignable to it, so calls still compile (inference; a
program that stores `cobra.AddTemplateFuncs` in a typed function variable
would not). A `net` tag would remove the IP flag functions, so a program that
uses them fails to compile with the tag and works without it (inference).

## Another route: a package split

A build tag never reaches a program installed with plain `go install`. A split
does, on the model of the std flag bridge moved to `pflag/goflag`
([drop-in-modules.md](drop-in-modules.md)). Nothing here is implemented.

Shape:

- `cobra` stops importing `text/template`. Its default help, usage and version
  are already Go code and need no engine.
- A subpackage, say `cobra/tmpl`, holds the engine and registers it when it is
  imported. It cannot import `cobra` (the drop-in copy must import it), so both
  meet in an internal hook package, as `pflag/internal/goflaghook` does.
- `AddTemplateFuncs` takes `map[string]any`.
- `dropin/cobra` imports `cobra/tmpl`, so it keeps strict parity. `shimgen`
  must carry the two new packages: it refuses an import it does not carry.

What breaks for a program that imports `hamadryad/cobra` (read from the code,
not built):

| when | what |
|---|---|
| compile | only a use of `AddTemplateFuncs` as a value of type `func(template.FuncMap)`. A call with a `template.FuncMap` still compiles |
| run | any non-empty `SetUsageTemplate`, `SetHelpTemplate` or `SetVersionTemplate` without `cobra/tmpl`. This includes editing the default, `SetUsageTemplate(strings.Replace(c.UsageTemplate(), ...))`, and a call made by a third-party library |

The run-time failure must be a panic that names the missing import, never the
raw template text. It has to happen when the template is **executed**, not in
`Set*Template`: a library may call the setter from its own `init`, before the
engine has registered. The price is that the build succeeds and the program
fails only when that help, usage or version is printed; a test suite that
prints none of them does not see it.

**Could the generator add the import?** Partly. `hamadryad gen` runs
`RootCmd()` inside a generated test, and code in `cobra` can see which commands
then carry a custom template. So it could write a file with
`import _ ".../cobra/tmpl"`. That file must be **untagged** and committed: the
files `gen` writes today carry the `hamadryad` build tag, which plain
`go install` does not set. It would miss a template set after `RootCmd()`
returns (in `main`, a `PreRun` or `Run`), and does nothing for a program that
never runs `gen`.

**`net` cannot be split this way.** The IP flag API includes methods of
`*pflag.FlagSet` (`IPVar`, `GetIP`, `IPNetSlice` and the rest), and Go does not
let another package declare them. Moving them means replacing methods with
functions, which breaks source compatibility. So with a split alone `net` stays
linked, and the saving is that of `notemplate`: 125,326 bytes (inference), with
no resolved wall-time gain beyond about 4 us on one path.

## Timing

`offload startbench` on `fractal`, the host of ceiling.md (AMD Ryzen 9 7950X,
kernel 7.0.0-48, go1.27.5, one pinned core, 1-minute load 2.1 to 3.8), baseline
`ham`, 3 byte-identical copies of each binary. Median of the three copies, in
us against `ham` (negative is faster); **bold** is resolved, the rest is under
the A/A floor.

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
115 to 150 us and resolved no variant.

## Recommendation

1. **Do not split the package.** It reaches `go install`, but removes only
   `text/template`, whose gain alone is at most about 4 us, and turns a working
   custom template into a panic unless the program adds an import.
2. The gain that is resolved, 20.8 to 36.1 us, needs template **and** `net`
   gone. The only source-compatible route found is **the two build tags,
   shipped together**: no change for programs that do not set them. Programs
   that do lose the IP flags, and custom templates, which the tagged build must
   refuse loudly. Whether 2.5 to 3.6 % of a start is worth two build variants
   to test is a product choice.
3. A program installed with plain `go install` keeps today's size and speed:
   for it, no compatible route to this gain was found.
4. Leave `encoding/csv` alone.
5. `time` (42 KB of symbols) is held by `context.Context` in the cobra API. No
   compatible route was found.

## Not measured

- Wall time of template and net without `csv`. `all three` was timed; `csv` is
  16 bytes of it.
- Attribution of the unsymbolled 426 KB to packages.
- A package split: not implemented, so neither its size nor its breakage is
  tested.
- Any architecture other than linux/amd64.
