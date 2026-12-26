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
- Wall time of the variants: **no difference could be resolved** (see Timing).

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

## Timing

`offload startbench` on an offload VM (AMD EPYC 7702, kernel 6.12 cloud,
go1.27.5, one pinned core, 1-minute load 5.1 to 5.8, never above 8), baseline
`ham`, byte-identical copies as the A/A control:

| path | rounds x copies | A/A floor | variants against ham | min against ham |
|---|---|---:|---|---|
| fwimg `--version` | 400 x 3 | 115 us | not measurable | not measurable (-110 to -179) |
| fwimg `--help` | 400 x 3 | 143 us | not measurable | not measurable (-111 to -221) |
| fwimg `info x` | 50 x 2 | 150 us | not measurable | faster (-236, -261) |

The two stamp paths ran for the fault counts (50 x 2) and resolve no variant
either (`min` is faster on `--help`, -197 and -440 us). The floor of this shared VM is as large as the whole gap that
ceiling.md measured on a quiet Zen 4 host, so **whether the saved bytes save
wall time is not measured**. The page-fault counts are: template and net
together (the `all three` variant) remove 6 to 8 faults of a 16 to 19 fault
difference to `min`. These
counts are lower than ceiling.md's (another host and kernel) and compare only
within one host. PMU counters were unavailable (`perf_event_paranoid` 3).

## Recommendation

1. **Time `all three` on a quiet host before changing anything.** 283 KB and 6
   to 8 faults are measured; a wall-time gain is an inference from them.
2. If it pays, **a build tag for `text/template`**: 125,326 bytes and 3 to 4
   faults alone, no change for programs that do not set it. Programs that set
   the tag lose custom templates; the tagged build should refuse them loudly
   rather than print the template text as the variant does.
3. Then **a second tag for `net`**: 26,651 bytes alone, 283,186 with the first.
   Cost with the tag: no IP flags.
4. Leave `encoding/csv` alone.
5. `time` (42 KB of symbols) is held by `context.Context` in the cobra API. No
   compatible route was found.

A tag is not reachable for a program that only runs `go install`; such a build
keeps today's size.

## Not measured

- Wall time (above).
- Attribution of the unsymbolled 426 KB to packages.
- Page faults of `up` on this host.
- Any architecture other than linux/amd64.
