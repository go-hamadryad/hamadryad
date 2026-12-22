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

From the ladder measurements in go-hamadryad/hamadryad#28. Host of the
table: linux/amd64, Zen 4, `taskset -c 13`, `GOMAXPROCS=1`, Go 1.27.4,
3000 interleaved rounds, hamadryad v0.7.0. The 1-minute load was 2.5-2.9,
above the ≤ 2 target; the comment's author asks the small rows to be read
with that in mind (A/A 4 µs on the cobra-root step).

| step (fresh process, medians) | µs | source |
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
- Ladder (#28 comment 7774423000; offload-ccdps-6, EPYC 7702, Go 1.27.5,
  3 copies × 3 runs, A/A floors 32.5, 149.3 and 67.4 µs): for fwimg, the
  cobra import costs +5-40 µs upstream and -30 to -45 µs with hamadryad;
  the source calls the latter "a layout/alignment effect" and the
  hamadryad-vs-spf13 import gap "a direction, not a verdict". The rung
  difference real `--version` minus imports-only is 170-250 µs for both
  cobras, hamadryad not faster. That difference holds **the tree build,
  `Execute` and fwimg's own `RootCmd` code**, not cobra alone. Help is
  50-90 µs faster with hamadryad in runs 1-2, "not clean in run 3". For
  replystamp the same rung (~200-210 µs, floors 13.6-25.7 µs) also holds
  the `--pretool` work itself.
- Cold vs warm, direct probe (#28 comment 7774852014; ccdps-7, floor
  10.1 µs): building fwimg's tree and exiting costs +106 µs (hamadryad) /
  +136 µs (upstream) over exit-at-main, against 14.9 / 19.7 µs warm
  in-process. **This, not the 170-250 µs rung difference, is the size of
  the bucket a construction change can address**; the remaining 35-145 µs
  of the rung is `Execute` plus the program's own work, and the two figures
  come from different hosts and floors, so their difference is indicative
  only. The first `newRoot` costs 40.8 µs against 13.6 µs
  warm; the first `Execute` 51.6 µs against 12.3 µs. Heap pages (~1 µs per
  4 KiB) explain at most about a quarter of the gap.
- perf stat (#28 comment 7775301021): about half the delta is kernel cycles;
  16-25 extra page faults land on binary text / rodata / pclntab at
  1.5-1.9 µs each (~40-50 µs). The rest is cold user code. The comment's
  conclusion, quoted: "The lever that remains is the one in #30: build less
  at start-up (a compile-time command tree). That cuts the code touched,
  which cuts both the faults and the cold-code cost." The same comment
  re-measures the build delta on ccdps-6 at "~100–136 µs" (A/A floor
  19.6-22.7 µs).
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

The fwimg `--version` profile in compile-time-tree.md §0 (PR #30) was taken
on **hamadryad v0.4.3**, before lazy completion (v0.5.1), tables and plans
(v0.18.0). Upstream / v0.4.3: one `*Flag` per flag 61/57; flag storage
growth 50/24; default formatting 13/0; FlagSets 9/5; cobra's own commands
79/16; CommandPath strings 28/1; execute 10/10; user structs 8/8; total
221/128 ("about 81 of 128 (63 %)" were flags then). Since then the run went
127 → 114 with plans (README line 185), the 13 removed being list growths
(README 193-194), so flag storage is now about 11 of 114 and the 57 `*Flag`
are about half of what remains **(inference from the two tables; no
profile was re-run at v0.18.0)**. The same document (lines 142-146) puts the floor of
what cannot be static under the current API at about 8 allocations:
closures, `Value`s, `Annotations` maps, `Command` structs, contexts, writers.

### 1.3 What hamadryad already removed while staying compatible

- replystamp hook allocations (README lines 240-245): 125 upstream, 53 with
  hamadryad v0.4.3, 46 with v0.5.1. The 125 → 53 step is adopting hamadryad
  (compile-time-tree.md decision 5); v0.5.1's lazy `__complete` /
  `completion` is the 53 → 46 step.
- Shells built under a `sync.Once` (v0.4; README lines 279-327;
  `cobra/command.go:1609`, `cobra/completions.go:837` in this tree). The
  fidelity gaps this opened (the #22 race; 767 differing operation
  sequences in v0.4.1) are closed: v0.4.2 fixed the race, v0.4.3 (#26)
  reached 0 differing sequences of up to five operations (README 286-310).
  What remains is the cost of that fix: up to +2 allocations at start-up
  from `RemoveCommand` (README 307-310).
- Less `init` work: in #28 comment 7748479150 (replystamp, hamadryad
  v0.17.0) `hamadryad/cobra` init is 0 µs / 1 allocation against 33 µs /
  12 for spf13. README lines 209-211 (lz4c, v0.18.0, tables and plans)
  report `init github.com/spf13/cobra` at 12 allocations (856 B), "the same
  as without tables". The two do not agree and this document cannot
  reconcile them (different binaries, versions and possibly import paths);
  a design that counts on init savings must re-measure.
- Package-level `regexp` dropped: -28 µs, -258 KB binary (#28 comment
  7421366696).
- Help/usage pre-rendered by `gen` with a per-command signature hash and a
  live fallback (README lines 329-463). Wall time with tables
  (compile-time-tree.md decision 2, from #54, A/A floor ~19 µs): lz4c
  `--help` −78 µs, fwimg `--help` −26 µs.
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
`github.com/spf13/pflag@v1.1.0`). Note: upstream cobra v1.10.2 requires
pflag **v1.0.9** (README line 97); v1.1.0 was read because hamadryad's pflag
ports it (README line 231). The cited lines were not re-checked against
v1.0.9.

| # | cost | file:line | why it exists |
|---|---|---|---|
| C1 | up to four `FlagSet`s per command: `Flags()`, `PersistentFlags()`, `LocalFlags()`, `InheritedFlags()` each create one on first use and cache it; only `LocalNonPersistentFlags()` allocates on every call | cobra command.go:1688-1697, 1716-1725, 1744-1753, 1775-1783; 1705 | the API hands out mutable `*pflag.FlagSet`s |
| C2 | every flag is a heap `*Flag` with `DefValue: value.String()` computed at registration | pflag flag.go:924-935 | `Flag` is an exported, mutable struct; `DefValue` is a public field |
| C3 | `AddFlag` inserts into `formal map[NormalizedName]*Flag`, appends `orderedFormal`, and a `shorthands map[byte]*Flag`; normalises the name | pflag flag.go:198-199, 201, 943-982 | `Lookup`, `VisitAll`, `SetNormalizeFunc` are API |
| C4 | persistent flags are *copied* into each command's set: `mergePersistentFlags` → `updateParentsPflags` allocates `parentsPflags` and walks every parent, `AddFlagSet` re-inserts each flag | cobra command.go:1898-1923; pflag flag.go:986-993 | `c.Flags()` must answer `Lookup` for inherited flags |
| C5 | the global `pflag.CommandLine` is merged into the root's persistent flags on every merge | cobra command.go:1918; pflag flag.go:1394 | package-level flags are API |
| C6 | `--help` and `--version` are real flags added at `execute` time, each a usage string built by concatenation (`"help for " + name`) plus an `Annotations` map entry | cobra command.go:916-917, 1219-1258 | users may override or look them up |
| C7 | the `help` subcommand is a full `*Command` with a closure, built on every `ExecuteC` when there are subcommands | cobra command.go:1100, 1263-1293 | `SetHelpCommand` is API |
| C8 | `__complete` and `completion` (+4 shell children) are built on every `ExecuteC`, even for a plain run | cobra command.go:1110-1113; completions.go:231, 745-789 | completion is a subcommand of the user's tree |
| C9 | help/usage go through a template-func indirection (`getUsageTemplateFunc`), native renderers by default | cobra command.go:444-493, 1974, 2047; cobra.go:179 | templates are API |
| C10 | package-level `regexp.MustCompile` | completions.go:997 | (not API-bound; already removed in hamadryad) |
| C11 | `AddCommand` keeps a slice, sorted at first listing | command.go:1335, 1342 | `Commands()` order is API |
| C12 | std `flag`, `net`, `text/template` in the link graph | §1.4 | API types name them |

C1-C9 and C11-C12 follow from cobra's *data model*: the tree is a set of
live, mutable, user-reachable objects that must answer any question at any
time. That model does **not** make every one of these costs fixed. The
compatible route has already reduced several of them without breaking the
API (compile-time-tree.md §0 table, v0.4.3 vs upstream): `DefValue`
formatting 13 → 0 (C2, deferred), FlagSets 9 → 5 (C1), flag storage growth
50 → 24 (C3) and then −13 more with plans (README 193-194), cobra's own
commands ~79 → ~16 (C7/C8). §4.1 separates what stays fixed under the API
from what the compatible route can still take.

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
into the **selected** subcommand (`command.go:89-132`). That is *parsing*
only the path, which cobra does too (`Find`, then `ParseFlags` on the
executed command). **Construction is eager**: the caller builds every
`Command` and every `FlagSet` before `Parse`, and `AddFlag` allocates a
`&coreFlag{}` per flag (`flag_set.go:595`) after computing
`trueDefault = cfg.Value.String()` at registration (`flag_set.go:575`),
the same eager default text as pflag's `DefValue` (flag.go:931). ff v4 is
therefore **not** prior art for path-only construction. What it does
differently: flags are a plain slice (`flag_set.go:73-80`,
`flags []*coreFlag`, no map), and **persistent flags are not copied**: a
child `FlagSet` points at its parent (`SetParent`, `flag_set.go:143`) and
`findFlag` walks the chain with a linear scan (`flag_set.go:233-249`).
Help is a separate package (`ffhelp`), not linked unless used. No built-in
completion. No documented start-up cost.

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

"Bound" is split in two. **Fixed**: the API forces the object to exist as a
live, distinct value (a `*Flag` per flag, a `*FlagSet` per accessor once
used, a lookup that answers for inherited flags). **Reducible**: the API
names the object but the compatible route has already deferred, shrunk or
could still defer it (compile-time-tree.md §0 and §5; README 179-196). Only
the *fixed* part is what an incompatible variant alone can buy.

| cost (§2) | bound to cobra/pflag API? | technique seen elsewhere | expected gain (hypothesis) |
|---|---|---|---|
| C1 `FlagSet`s per command | reducible: 9 → 5 already on the compatible route; the sets created on first use stay | ff v4 one slice per command (`flag_set.go:73`); getopt_long static array | the remaining 5 sets on fwimg `--version`; pages touched |
| C2 heap `*Flag` + `DefValue` string | `*Flag` **fixed** (exported mutable struct, distinct pointers); `DefValue` text reducible (already 13 → 0, deferred) | getopt_long `const struct option[]` in rodata; argh derive | the 57 `*Flag` of fwimg `--version`, about half of the 114 left at v0.18.0 (§1.2, inference) |
| C3 maps (`formal`, `shorthands`), normalisation | reducible in part: storage growth 50 → 24 → ~11 (§1.2), and a binary search over plan names is proposed (compile-time-tree.md §2, slice S3); a lookup structure that answers `Lookup` is fixed | ff v4 linear scan; lexopt `match` compiled by rustc | what is left of storage growth; maps are a new size class → page faults (#28 7420260400) |
| C4 persistent flags copied down the tree | yes (`c.Flags().Lookup` must see inherited flags) | ff v4 parent pointer chain (`flag_set.go:143, 233-249`) | O(depth × persistent flags) insertions → 0 |
| C5 global `pflag.CommandLine` merge | yes | none of the others has a global set | small |
| C6 `--help`/`--version` as real flags + annotations | fixed while `Flags().Lookup("help")` must answer (overridable, look-up-able) | clap/argh/lexopt: help is a parser case, not a value | a few allocations and two concatenated strings per run |
| C7 `help` subcommand object | **reducible**: `SetHelpCommand` does not forbid building the default lazily, as v0.5.1 did for completion; cobra's own commands are already ~79 → ~16 | ff v4: help is `-h` handled by the parser; clap builds it on `_build_self` of the parsed command only | one `Command` + closure per run with subcommands, takeable compatibly |
| C8 completion commands in the tree | reducible, largely taken (v0.5.1 lazy) | clap `COMPLETE=$SHELL` env trigger, outside the tree (`env/mod.rs`) | already taken: replystamp 53 → 46 (v0.5.1); 125 → 53 was adopting hamadryad |
| C9 template indirection, `text/template` linked | yes (`Set*Template`) | kong/ff/clap render natively; argh generated | ~21 µs when linked (#28 7421079704); hamadryad already avoids most |
| C11 sort of subcommands | partly (`Commands()` order) | static tree sorted at generation time | small |
| C12 `net` via IP flag types | **yes, only API** | none of the others ships IP flag types in core | ~19 µs (#28 7421366696) |
| C12 std `flag` via `AddGoFlagSet` | yes | ff v4 adapts std flag only on request | 2 allocations, ~53 KB (README 102-109); hamadryad already gates it |
| eager build of the *whole* tree (`RootCmd()` builds every command and flag) | yes as long as `RootCmd()` returns a complete `*cobra.Command` (compile-time-tree.md lines 308-310 keeps it) | clap lazy `_build_self`/`_build_subcommand` (finalisation) + `Command::defer` (definition); **not** ff v4, whose construction is eager like cobra's | the cold tree build, ~100-136 µs on fwimg (#28 7774852014, 7775301021), is the bucket; the 170-250 µs rung (7774423000) also holds `Execute` and fwimg's own code. How much of the build is unselected commands is **not measured** |
| cold code and pages touched (#28 7775301021) | indirectly: a larger, more general library touches more code | getopt_long/lexopt/pico-args: tiny code paths (24-37 KiB, rosetta) | ~40-50 µs of page faults were measured on the build delta; a smaller hot path could shrink it (unmeasured) |

Reachable on the compatible route too: C10 (done), lazy completion (done),
pre-rendered help (done), cobra init work (reduced; §1.3 notes conflicting
counts), `DefValue` deferral (done), FlagSet and storage reductions (done,
S3 lookup proposed), and a lazy default `help` command (not done). What
stays fixed under the API is mainly one heap `*Flag` per flag, the sets
that answer `Lookup` with inherited flags (C4), the `CommandLine` merge
(C5), the help/version flags as real flags (C6), eager construction of the
user's whole tree (`RootCmd()` returns it complete) and the `net` /
`text/template` link graph (C12). The case for breaking the API rests on
those items only.

### 4.2 Candidate directions (for the design phase, not decided here)

1. **Measure the ceiling first** (the user's own gate, compile-time-tree.md
   lines 341-351): the same CLI hand-written on a minimal parser
   (lexopt-like pull loop, or std-free POSIX scanner) against hamadryad,
   under startbench. If the gap is under the A/A floor, stop.
2. **Path-only construction** (clap's `Command::defer` and lazy
   `_build_subcommand`; no Go library opened here does it): build and
   finalise only the commands on the argv path; the rest of the tree
   exists as names and pointers to constructor functions. Targets the cold
   tree build, ~100-136 µs on fwimg, of which the share spent on
   unselected commands is unmeasured.
3. **Flags as static descriptors** (getopt_long, argh): a generated or
   literal `[]FlagSpec` in rodata (name, shorthand, kind, usage, default as
   a constant string), bound to user variables by pointer; no `*Flag`, no
   map, no `DefValue` formatting. Targets the 57 `*Flag` plus what is left
   of storage growth, about half of the 114 allocations of fwimg
   `--version` at v0.18.0 (inference, §1.2).
4. **Inherited flags by parent chain, not copy** (ff v4 `findFlag`).
5. **Help and completion outside the tree**: help as a parser case
   rendered natively from the static descriptors (or pre-rendered, as `gen`
   already does); completion triggered by a hidden first-argument check
   (`argv[1] == "__complete"`) before any tree work. clap's `COMPLETE=$SHELL`
   env trigger is **not** a drop-in: completion scripts that users already
   installed from cobra's `completion` command call `prog __complete …`
   (`ShellCompRequestCmd`, cobra completions.go:31; bash V2 script,
   bash_completionsV2.go:32),
   so an env-only trigger would break them silently. Keeping the
   `__complete` protocol and the `completion <shell>` output is part of
   the user experience.
6. **A smaller link graph**: no `net`, no std `flag`, no `text/template`,
   no `fmt` on the hot path if possible (`fmt` alone is +40 µs,
   #28 7421079704).

What the variant must keep, per the brief and the user's direction
(compile-time-tree.md lines 343-346: "flags, help, completion, error
messages as the CLI's user sees them"):

- `SetArgs`/`SetOut`-style test driving, `RunE`-style handlers, NOUN VERB;
- POSIX/GNU flags (`-abc`, `--x=y`, `--`), persistent flags;
- help and usage text, byte for byte as cobra renders it for the same tree,
  including `(default …)` text and flag ordering;
- error text: unknown command, unknown flag, missing argument, invalid
  value, required flags and flag groups, and the "Run '<cmd> --help' for
  usage." hint (cobra command.go:1132);
- "Did you mean this?" suggestions for mistyped commands (command.go:790),
  and prefix matching where the program enabled it (`EnablePrefixMatching`,
  cobra.go:55);
- completion: the `__complete` protocol and the scripts emitted by
  `completion <shell>` (see direction 5).

Every technique above is compatible with those; none requires reflection.
**(inference: the help, error and suggestion texts are the part most
likely to tie a new implementation back to cobra's code paths; the
differential oracle used for hamadryad (`oracle/cobra_test.go`) is the
natural way to hold them equal.)**

### 4.3 Pilot CLIs that would measure them

From the existing `startup-pilots` CI job (PR #13):

- **replystamp**: a hook started per tool call; tree + Execute + the
  `--pretool` work ~200-210 µs is its largest share (#28 7774423000), but
  #28 comment 7748479150 found its own init (320 µs, 680 allocations)
  dominates and that it "cannot be used to decide #28" until
  fleettools#555 is fixed. Pilot for directions 2-4 and 6 after that.
- **fwimg**: many commands and flags; `--version` and `info x` are the
  "large tree, short path" case (§1.2). Pilot for 2 and 3.
- **lz4c**: one command; isolates direction 3 and 5 (`--help`) without
  tree-size effects.

Measure wall time with ≥ 3 binary copies per variant (per-file bias of
93-143 µs, #28 7674232411), page faults alongside, allocations only as a
secondary signal (§1.1).

## Sources opened for this document

- This repository at 2a1e22b: README.md, design/drop-in-modules.md,
  `cobra/command.go`, `cobra/completions.go`; PR #30's
  design/compile-time-tree.md (branch `design-compile-time-tree`); issue
  #28 (21 comments; 7421079704, 7748479150, 7774423000, 7774852014 and
  7775301021 re-read for the review fixes); PRs #13, #54, #56; issue #55.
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
