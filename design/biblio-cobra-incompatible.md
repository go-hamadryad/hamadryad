# Bibliography: a cobra-incompatible hamadryad with the same CLI usage

Status: bibliography only. No design, no prototype, no benchmark was run for
this document. Every number below is quoted from a source named next to it;
every sentence marked **(inference)** is mine and unmeasured.

The question: if hamadryad dropped cobra *API* compatibility but kept the
same *user experience* (NOUN VERB subcommands, POSIX/GNU flags, persistent
flags, `--help`/usage, shell completion, `RunE`-style handlers, tests driven
through `SetArgs`/`SetOut`), what start-up cost would that free, and how do
other libraries avoid paying it?

The user's own framing (design/compile-time-tree.md §"user direction
2026-12-16", PR #30, lines 341-351 of that file) is the gate this document
serves: the ceiling must first be *measured* by startbench, hamadryad against
the same CLI hand-written on a minimal parser; if the gap is under the A/A
floor, the variant is not worth building.

## 1. In-repo evidence (what is already measured)

### 1.1 What the process start is made of (wall time)

From the ladder measurements in go-hamadryad/hamadryad#28:

| step (macOS, fresh process) | µs | source |
|---|---:|---|
| `/bin/true` | 390 | #28 comment 7421079704 |
| empty Go `main` | 714 (+324) | same |
| + `fmt` | +40 | same |
| empty cobra root, upstream / hamadryad | 838 / 829 (+75) | same |
| lz4c `--help` | 856 | same |
| fwimg `--version` | 943 | same |
| `net` in the graph | +19 | same, and 7433656180 |
| `text/template` in the graph | +21 | same |

- On the offload VM (#28 comment 7767491202, offload v0.5.0): lz4c is
  50-90 µs faster with hamadryad, 49-115 µs with tables; fwimg and
  replystamp show no measurable difference. fwimg sits about 420 µs above an
  empty Go program, replystamp r-238 about 360 µs.
- Ladder (#28 comment 7774423000): for fwimg, the cobra import costs
  +5-40 µs upstream and -30 to -45 µs with hamadryad; **tree build + Execute
  for `--version` is 170-250 µs for both cobras, hamadryad not faster**; help
  is 50-90 µs faster. For replystamp, tree + Execute + work (~200-210 µs) is
  the largest share.
- Cold vs warm (#28 comment 7774852014): building the tree costs +106 µs
  (hamadryad) / +136 µs (upstream) in a fresh process, against 14.9 /
  19.7 µs warm in-process. The first `newRoot` costs 40.8 µs against 13.6 µs
  warm; the first `Execute` 51.6 µs against 12.3 µs. Heap pages (~1 µs per
  4 KiB) explain at most about a quarter of the gap.
- perf stat (#28 comment 7775301021): about half the delta is kernel cycles;
  16-25 extra page faults land on binary text / rodata / pclntab at
  1.5-1.9 µs each (~40-50 µs). The rest is cold user code. The comment's
  conclusion: "the remaining lever is to build less and touch less code".
- Two dead ends already measured: a slab allocator was +13 µs on replystamp
  (page faults on new size classes, #28 comment 7420260400), and Cap-only
  pre-sizing +2 to +6 µs (7420523428). MADV_POPULATE was slower too
  (compile-time-tree.md lines 326-339). **Allocation count is the wrong
  proxy for wall time**; pages and code touched are the right ones.

### 1.2 Allocations (exact, from README.md at 2a1e22b)

README.md lines 179-196 (upstream / hamadryad no tables / tables /
tables+plans): fwimg `--help` 691 / 505 / 192 / 179; fwimg `--version`
228 / 127 / 127 / 114; replystamp `--pretool` 125 / 46 / 46 / 43; lz4c
`RootCmd` 18 / 14 / 14 / 12. Before `main`: upstream 1214, hamadryad 1211
(design/drop-in-modules.md lines 139-141).

The fwimg `--version` profile in compile-time-tree.md §0 (PR #30), upstream /
hamadryad: one `*Flag` per flag 61/57; flag storage growth 50/24; default
formatting 13/0; FlagSets 9/5; cobra's own commands 79/16; CommandPath
strings 28/1; execute 10/10; user structs 8/8; total 221/128. **Flags are
63 % of what remains.** The same document (lines 142-146) puts the floor of
what cannot be static under the current API at about 8 allocations:
closures, `Value`s, `Annotations` maps, `Command` structs, contexts, writers.

### 1.3 What hamadryad already removed while staying compatible

- Lazy `__complete` / `completion` (v0.5.1; README lines 235-247): the
  replystamp hook went 125 → 53 → 46 allocations. Shells built under a
  `sync.Once` (v0.4; README lines 279-327; `cobra/command.go:1609`,
  `cobra/completions.go:837` in this tree) — at a fidelity cost: races #22
  and #26, 767 differing sequences, `RemoveCommand` +2 allocations.
- No `init` work: hamadryad's cobra init is 0 µs / 1 allocation against
  33 µs / 12 for spf13 (#28 comment 7749326714).
- Package-level `regexp` dropped: -28 µs, -258 KB binary (#28 comment
  7421366696).
- Help/usage pre-rendered by `gen` with a per-command signature hash and a
  live fallback (README lines 329-463): lz4c `--help` about -40 µs.
- Flag plans `pflag.FlagPlan{Set, First, Cap}` (PR #56): not measurable in
  wall time; minflt 119 → 121.

### 1.4 Costs the README and #28 already name as API-bound

- `net`: pflag's IP flag types name `net` types in their exported API
  (upstream `pflag@v1.1.0/ip.go:5`), so `net` cannot leave the graph:
  ~19 µs (#28 comments 7421366696, 7433656180).
- std `flag`: pflag imports it (`pflag@v1.1.0/flag.go:117`,
  `golangflag.go:8`) for `AddGoFlagSet`; linking std `flag` costs 2
  allocations before main and ~53 KB (README lines 102-109, 481-486). Its
  `init` builds `CommandLine` (`go1.27.5 src/flag/flag.go:1201-1214`).
  hamadryad gates it out (`TestNoStdFlagInPflagDeps`).
- `text/template`: cobra imports it (`cobra@v1.10.2/cobra.go:27`) because
  `SetUsageTemplate`/`SetHelpTemplate` are API; mostly dead-code-eliminated
  (~35 functions, 2 init allocations, #28 comment 7421366696), +21 µs when
  linked (7421079704).

## 2. Upstream cobra v1.10.2 and pflag v1.1.0: where start-up goes

Files opened in the module cache (`github.com/spf13/cobra@v1.10.2`,
`github.com/spf13/pflag@v1.1.0`).

| # | cost | file:line | why it exists |
|---|---|---|---|
| C1 | every `Flags()` / `PersistentFlags()` / `LocalFlags()` / `InheritedFlags()` allocates its own `FlagSet` | cobra command.go:1688-1690, 1705, 1716-1720, 1744-1748, 1775-1777 | the API hands out mutable `*pflag.FlagSet`s |
| C2 | every flag is a heap `*Flag` with `DefValue: value.String()` computed at registration | pflag flag.go:924-935 | `Flag` is an exported, mutable struct; `DefValue` is a public field |
| C3 | `AddFlag` inserts into `formal map[NormalizedName]*Flag`, appends `orderedFormal`, and a `shorthands map[byte]*Flag`; normalises the name | pflag flag.go:198-199, 943-982 | `Lookup`, `VisitAll`, `SetNormalizeFunc` are API |
| C4 | persistent flags are *copied* into each command's set: `mergePersistentFlags` → `updateParentsPflags` allocates `parentsPflags` and walks every parent, `AddFlagSet` re-inserts each flag | cobra command.go:1898-1923; pflag flag.go:986-993 | `c.Flags()` must answer `Lookup` for inherited flags |
| C5 | the global `pflag.CommandLine` is merged into the root's persistent flags on every merge | cobra command.go:1918; pflag flag.go:1394 | package-level flags are API |
| C6 | `--help` and `--version` are real flags added at `execute` time, each a `Sprintf`-built usage string plus an `Annotations` map entry | cobra command.go:916-917, 1219-1258 | users may override or look them up |
| C7 | the `help` subcommand is a full `*Command` with a closure, built on every `ExecuteC` when there are subcommands | cobra command.go:1100, 1263-1293 | `SetHelpCommand` is API |
| C8 | `__complete` and `completion` (+4 shell children) are built on every `ExecuteC`, even for a plain run | cobra command.go:1110-1113; completions.go:231, 745-789 | completion is a subcommand of the user's tree |
| C9 | help/usage go through a template-func indirection (`getUsageTemplateFunc`), native renderers by default | cobra command.go:444-493, 1974, 2047; cobra.go:179 | templates are API |
| C10 | package-level `regexp.MustCompile` | completions.go:997 | (not API-bound; already removed in hamadryad) |
| C11 | `AddCommand` keeps a slice, sorted at first listing | command.go:1335, 1342 | `Commands()` order is API |
| C12 | std `flag`, `net`, `text/template` in the link graph | §1.4 | API types name them |

Every one of C1-C9 and C11-C12 follows from cobra's *data model*: the tree
is a set of live, mutable, user-reachable objects that must answer any
question at any time. That is what the compatible route cannot avoid, only
defer (hamadryad's lazy completion, tables and plans are exactly that).

## 3. Other libraries

For each: is the tree static (data the compiler lays out) or dynamic (built
by code at run time)? Eager or lazy? How are help and completion produced?
Is any start-up cost documented?

### 3.1 Go

**std `flag`** (go1.27.5 `src/flag/flag.go`). Dynamic: a `FlagSet` with a
`formal map[string]*Flag` (line 400), filled by `Var` (line 1010). No
subcommands, no persistent flags, single-dash only. Help: `PrintDefaults`
(line 607) renders live; it uses `reflect` to build a zero `Value` for
default detection (`isZeroValue`, lines 538-560). `init` builds
`CommandLine` eagerly (lines 1201-1214). No completion. No documented
start-up cost; in this repo: 2 allocations before main, ~53 KB
(README 102-109).

**urfave/cli v3** (v3.11.0). Tree declared as nested `*Command` struct
literals with `Flags []Flag` (interfaces). At `Run`, `setupDefaults` runs
(`command_run.go:101`, `command_setup.go:11-167`) and for the root
`setupCommandGraph` **walks the whole tree eagerly**, calling
`setupSubcommand` on every command (`command_setup.go:169-199`, called at
`command_run.go:140`): help command per node, category objects, a sort per
node. Parsing builds on std `flag` (`command_setup.go:4`, `flag_impl.go:5`).
Help via `text/template` (`help.go:11`); fish completion via
`text/template` (`fish.go:8`); dynamic completion through a hidden flag
handled before parsing (`command_run.go:121-131`). Every step logs through
`tracef(format, ...any)` guarded by an env lookup made at package init
(`cli.go:32-35`) **(inference: variadic `any` arguments are boxed at each
call site even when tracing is off)**. No documented start-up cost.

**kong** (v1.15.0). Grammar is a Go struct with tags; `New` calls `build`
(`kong.go:82`, `build.go:14`), which **reflects over the whole struct tree
eagerly**, recursively (`buildNode`, `build.go:138`), parsing tags at run
time. Help is rendered natively (no `text/template` import in `help.go`).
No documented start-up cost. **(inference: reflection + tag parsing per
field is at least as costly as cobra's per-flag registration.)**

**ff v4** (v4.0.0-beta.1, fetched with `go mod download` for this
document). Tree as `*Command` structs with `Subcommands []*Command`
(`command.go:12-83`). `Parse` parses the current level, then descends only
into the **selected** subcommand (`command.go:89-132`): flag sets of
unselected commands are never touched. Flags are a plain slice
(`flag_set.go:73-80`, `flags []*coreFlag`, no map); **persistent flags are
not copied**: a child `FlagSet` points at its parent (`SetParent`,
`flag_set.go:143`) and `findFlag` walks the chain with a linear scan
(`flag_set.go:233-249`). Help is a separate package (`ffhelp`), not linked
unless used. No built-in completion. No documented start-up cost. This is
the closest Go prior art to "touch only the path taken".

**go-flags** (jessevdk, v1.4.0). Reflective, like kong: `NewParser` scans
the option struct (`parser.go:152`, `group.go:180` `scanStruct`,
`command.go:273` `scan`). Eager. Built-in help and bash completion through
an env var. No documented start-up cost.

### 3.2 Rust

**clap** (clap_builder 4.6.7). Dynamic builder; derive generates builder
calls. Construction is cheap and **finalisation is lazy per command**:
`_build_self` runs only on a command about to be parsed
(`command.rs:4397-4493`, guarded by `AppSettings::Built`), and the parser
builds a subcommand only when it selects it (`_build_subcommand`,
`command.rs:4495`; `parser.rs:667, 728`). Only `build()` walks the whole
tree (`command.rs:4385-4395`), for introspection (completion, custom help).
`Command::defer(fn(Self) -> Self)` (`command.rs:565-587`) postpones even
the *definition* of a subcommand's arguments "until they are being invoked"
— the doc's own words: "useful for large applications". Completion:
`clap_complete` offers ahead-of-time generated scripts (`aot/`) and a
dynamic mode triggered by an environment variable, `COMPLETE=$SHELL <bin>`
(`clap_complete-4.6.12/src/env/mod.rs:1-66, 98, 185`) — no completion
subcommand in the user's tree. Documented cost (argparse-rosetta-rs,
https://github.com/rosetta-rs/argparse-rosetta-rs, rustc 1.94.0): 574 KiB
release overhead, 377 KiB for "clap-minimal"; that page measures size and
build time, **not start-up time**.

**lexopt** (0.3.2). No tree at all: a pull parser yielding
`Short`/`Long`/`Value` tokens; the program matches on them
(`lib.rs:1-60`). Help is a string the program prints. No completion.
37 KiB overhead (rosetta).

**pico-args** (0.5.0). No tree, no help generation (`lib.rs:6`), no
combined short flags unless a feature is on (`lib.rs:8, 27-30`). 24 KiB
(rosetta).

**argh** (docs.rs/argh). Derive-based, "optimized for code size": the
parser and help text come from a derive macro, i.e. are generated at build
time **(inference from "derive"; the page does not say when help is
generated)**. No completion mentioned. 38 KiB (rosetta).

**bpaf** (docs.rs/bpaf). Combinator or derive API; help from doc comments;
flag/command-name completion "by default with completion enabled", value
completion behind a feature; the page does not say whether completion is
dynamic. 256 KiB (rosetta).

### 3.3 C

**getopt_long** (man7.org getopt_long(3)). The caller passes a static,
zero-terminated `const struct option[]` (`name`, `has_arg`, `flag`,
`val`); the function scans it. Nothing is built at run time, nothing is
allocated, no help is generated, no subcommands. This is the zero point:
a table in read-only data and a scan.

### 3.4 Not opened

Python argparse and Swift ArgumentParser were optional and were **not
opened** for this document; nothing is claimed about them. The sources
cited inside #28 comment 7774852014 (eblog.fly.dev/startfast.html,
golang/go#48174, mvdan/benchinit, spf13/cobra#1956, golang/go#41378) were
opened by that comment's author, not re-read here.

## 4. Synthesis

### 4.1 Cost source → compatibility-bound? → technique seen elsewhere

"Gain" is a **hypothesis**, sized from §1 only; nothing here is measured.

| cost (§2) | bound to cobra/pflag API? | technique seen elsewhere | expected gain (hypothesis) |
|---|---|---|---|
| C1 one `FlagSet` per accessor per command | yes (mutable `*FlagSet` handed out) | ff v4 one slice per command (`flag_set.go:73`); getopt_long static array | part of "FlagSets 9/5" + "storage growth 50/24" allocations; pages touched |
| C2 heap `*Flag` + `DefValue` string at registration | yes (exported `Flag` struct, `DefValue` field) | getopt_long `const struct option[]` in rodata; argh derive | the 57 remaining `*Flag` allocations of fwimg `--version` (§1.2), the largest single item |
| C3 maps (`formal`, `shorthands`), normalisation | yes (`Lookup`, `SetNormalizeFunc`) | ff v4 linear scan; lexopt `match` compiled by rustc | the map part of "storage growth"; maps are a new size class → page faults (#28 7420260400) |
| C4 persistent flags copied down the tree | yes (`c.Flags().Lookup` must see inherited flags) | ff v4 parent pointer chain (`flag_set.go:143, 233-249`) | O(depth × persistent flags) insertions → 0 |
| C5 global `pflag.CommandLine` merge | yes | none of the others has a global set | small |
| C6 `--help`/`--version` as real flags + annotations | yes (overridable, look-up-able) | clap/argh/lexopt: help is a parser case, not a value | a few allocations and two `Sprintf`s per run |
| C7 `help` subcommand object | yes (`SetHelpCommand`) | ff v4: help is `-h` handled by the parser; clap builds it on `_build_self` of the parsed command only | one `Command` + closure per run with subcommands |
| C8 completion commands in the tree | yes (it is a subcommand) — hamadryad already defers it | clap `COMPLETE=$SHELL` env trigger, outside the tree (`env/mod.rs`) | already mostly taken by hamadryad v0.5.1 (125 → 53) |
| C9 template indirection, `text/template` linked | yes (`Set*Template`) | kong/ff/clap render natively; argh generated | ~21 µs when linked (#28 7421079704); hamadryad already avoids most |
| C11 sort of subcommands | partly (`Commands()` order) | static tree sorted at generation time | small |
| C12 `net` via IP flag types | **yes, only API** | none of the others ships IP flag types in core | ~19 µs (#28 7421366696) |
| C12 std `flag` via `AddGoFlagSet` | yes | ff v4 adapts std flag only on request | 2 allocations, ~53 KB (README 102-109); hamadryad already gates it |
| eager build of the *whole* tree (`RootCmd()` builds every command and flag) | yes as long as `RootCmd()` returns a complete `*cobra.Command` (compile-time-tree.md lines 308-310 keeps it) | clap lazy `_build_self`/`_build_subcommand` + `defer`; ff v4 descends only into the selected command | the "tree build + Execute 170-250 µs" of fwimg (#28 7774423000) is the target; how much is per-unselected-command work is **not measured** |
| cold code and pages touched (#28 7775301021) | indirectly: a larger, more general library touches more code | getopt_long/lexopt/pico-args: tiny code paths (24-37 KiB, rosetta) | ~40-50 µs of page faults were measured on the build delta; a smaller hot path could shrink it (unmeasured) |

Not compatibility-bound, so reachable on the compatible route too: C10
(done), lazy completion (done), pre-rendered help (done), init work (done).

### 4.2 Candidate directions (for the design phase, not decided here)

1. **Measure the ceiling first** (the user's own gate, compile-time-tree.md
   lines 341-351): the same CLI hand-written on a minimal parser
   (lexopt-like pull loop, or std-free POSIX scanner) against hamadryad,
   under startbench. If the gap is under the A/A floor, stop.
2. **Path-only construction** (ff v4, clap): build and finalise only the
   commands on the argv path; the rest of the tree exists as names and
   pointers to constructor functions (clap's `defer`). Targets the
   170-250 µs "tree + Execute" bucket.
3. **Flags as static descriptors** (getopt_long, argh): a generated or
   literal `[]FlagSpec` in rodata (name, shorthand, kind, usage, default as
   a constant string), bound to user variables by pointer; no `*Flag`, no
   map, no `DefValue` formatting. Targets the 57 `*Flag` + storage
   allocations, 63 % of what remains.
4. **Inherited flags by parent chain, not copy** (ff v4 `findFlag`).
5. **Help and completion outside the tree**: help as a parser case
   rendered natively from the static descriptors (or pre-rendered, as `gen`
   already does); completion triggered by an env var (clap `COMPLETE`) or a
   hidden first-argument check before any tree work.
6. **A smaller link graph**: no `net`, no std `flag`, no `text/template`,
   no `fmt` on the hot path if possible (`fmt` alone is +40 µs,
   #28 7421079704).

What the variant must keep, per the brief: `SetArgs`/`SetOut`-style test
driving, `RunE`-style handlers, NOUN VERB, POSIX/GNU flags (`-abc`,
`--x=y`, `--`), persistent flags. Every technique above is compatible with
those; none requires reflection.

### 4.3 Pilot CLIs that would measure them

From the existing `startup-pilots` CI job (PR #13):

- **replystamp**: a hook started per tool call; tree + Execute + work
  ~200-210 µs is its largest share (#28 7774423000). Pilot for directions
  2-4 and 6.
- **fwimg**: many commands and flags; `--version` and `info x` are the
  "large tree, short path" case (§1.2, 221/128 profile). Pilot for 2 and 3.
- **lz4c**: one command; isolates direction 3 and 5 (`--help`) without
  tree-size effects.

Measure wall time with ≥ 3 binary copies per variant (per-file bias of
93-143 µs, #28 7674232411), page faults alongside, allocations only as a
secondary signal (§1.1).

## Sources opened for this document

- This repository at 2a1e22b: README.md, design/drop-in-modules.md,
  `cobra/command.go`, `cobra/completions.go`; PR #30's
  design/compile-time-tree.md (branch `design-compile-time-tree`); issue
  #28 (21 comments); PRs #13, #54, #56; issue #55.
- Module cache: `github.com/spf13/cobra@v1.10.2`,
  `github.com/spf13/pflag@v1.1.0`, Go 1.27.5 `src/flag/flag.go`,
  `github.com/urfave/cli/v3@v3.11.0`, `github.com/alecthomas/kong@v1.15.0`,
  `github.com/peterbourgon/ff/v4@v4.0.0-beta.1`,
  `github.com/jessevdk/go-flags@v1.4.0`.
- Cargo registry: `clap_builder-4.6.7`, `clap_complete-4.6.12`,
  `lexopt-0.3.2`, `pico-args-0.5.0`.
- Web: https://github.com/rosetta-rs/argparse-rosetta-rs,
  https://docs.rs/argh/latest/argh/, https://docs.rs/bpaf/latest/bpaf/,
  https://man7.org/linux/man-pages/man3/getopt_long.3.html.
- Not opened: Python argparse, Swift ArgumentParser, bpaf and argh sources
  (docs pages only; argh is absent from the local Cargo registry).
