# Design: the compile-time command tree (#28, step 5)

Status: draft for review. Base: `main` at 7c56cf0 (v0.4.3).

The goal of hamadryad is **start-up speed against upstream cobra v1.10.2**,
reached by precompiling what cobra builds at run time; drop-in compatibility is
how programs adopt it. This design is therefore judged first on the measured
gain against upstream, and its slices are ordered by expected gain per unit of
effort.

## 0. Where the allocations go today (measured)

Allocations are exact under load. Wall time is not measured here: the 1-minute
load was 37 to 70 during this work, so every time figure is deferred to the CI
pilots (section 5).

**Tree.** `oracle/design5_profile_test.go` (in this PR) rebuilds go-binfmt/fwimg's tree:
`newRoot` (cmd/fwimg/main.go:178-274 at fwimg origin/main) with its 39 root
flags in the same order and of the same types, and `info`/`verify`
(cmd/fwimg/info.go:23-30, 159-219, 288-350) with 7 and 9 flags. Usage strings
are shortened. RunE does only what `--version` does. The tree is built once
against upstream and once against ours.

`TestDesign5Allocs` (`testing.AllocsPerRun(200)`):

| run | upstream v1.10.2 | hamadryad v0.4.3 |
|---|---:|---:|
| build, with info/verify | 133 | 105 |
| build, root only | 83 | 68 |
| `--version`, root only (fwimg's `main` path, main.go:158) | 112 | 90 |
| `--version`, whole tree (`RootCmd()` + run, as the pilot harness counts) | 228 | 133 |
| `--help`, whole tree, no tables | 691 | 511 |
| `info x`, whole tree | 232 | 140 |

These are close to the fwimg pilot figures in README.md:64-66 (v0.4.1: build
111, `--version` 165, `--help` 517, `info` 152). The rest of the pilot's count
comes from fwimg's own `main`, outside cobra, and was not measured here.

**Profile of `--version`, whole tree.** Run with
`-memprofilerate 1` and read with `pprof -sample_index=alloc_objects`; the
figures are per run, from 2000 runs:

| category | where | upstream | ours |
|---|---|---:|---:|
| one `*Flag` per flag (55 user flags + `help`) | pflag `varP` flag.go:596 / upstream `VarPF` | 61 | 57 |
| flag storage growth: `formal` append, name map | flag.go:642 `formalAppend`, flag.go:386 `lookup` index | 50 (`AddFlag`: map + slice) | 24 (20 + 4) |
| default text formatting at definition | upstream `writeAsCSV`, `stringArrayValue.String` | ~13 | 0 (already deferred, flag.go:157-221) |
| FlagSets | `NewFlagSet` | 9 | 5 |
| cobra's own commands: `completion`, `__complete`, `help` | completions.go:233-308, 747-841; command.go:1265-1314 | ~79 (shells built) | ~16 |
| `CommandPath` strings, `Sprintf` | | 17 + 11 | ~1 |
| execute: parse, sorted copy, `errBuf`, required-flag check | command.go:1182, 1790; flag.go:244 | ~10 | ~10 |
| user `Command` structs, closures, values | the program | ~8 | ~8 |
| **total (profile)** | | **221** | **128** |

(`AllocsPerRun` says 228 and 133. The ~5 difference is the harness. The categories
are the profile's `flat` columns grouped by hand, and are rounded.)

The cost is now dominated by **flag construction**: about 81 of 128 (63 %) are one
heap object per flag plus the growth of the slices and maps that hold the flags.
Cobra's own commands come next (about 16). Help and usage text is already pre-built
(cobra/prebuilt.go). On this tree, `--version` does not render any text.

## 1. What `hamadryad gen` emits, and from what input

**Input: the program's own `RootCmd()`, run at generation time.** This is the
dynamic approach that `gen` already uses for help text (cobra/prebuilt_gen.go:20-67,
cobra/gen/gen.go:144-191). Static analysis is rejected. Real trees define flags
through helpers shared by several commands (fwimg `inputFlags.bind`, info.go:23,
called from both `info` and `verify`), through loops and computed strings. Only
running the code shows what upstream would see. The generator:

1. builds a probe tree with `newRoot()` and runs one `--help` per command path, as
   `GeneratePrebuilt` does now. That run adds the flags and commands cobra
   creates at execution time (help, version, completion);
2. walks the tree, and for each command records, for `Flags()` and
   `PersistentFlags()` separately, the **definition sequence**: for each flag its
   name, shorthand, value type, typed default and its `DefValue` text. It also
   records the final length of each set after the persistent merge, and the
   permutation of the set in name order;
3. records the help and usage text exactly as today, under format 2.

**Output** goes into the existing `zz_hamadryad_prebuilt.go` (build tag
`hamadryad`, gen.go:103-118). That file now also holds a `cobra.Tree` value. Every
field is a constant, so the value can be statically initialized and costs nothing at
`init`. Slice 1 has to verify this, with `nmsum` and a count of the
allocations made at `init` against the `empty` probe:

```go
var hamadryadTree = cobra.Tree{
	Format: 2,
	Plans: []cobra.FlagPlan{ // sorted by (Name, Kind) for binary search
		{Name: "fwimg", Kind: cobra.PlanLocal, Cap: 40,
			Flags: []cobra.PlannedFlag{
				{Name: "version", Type: "bool", Def: "false"},
				{Name: "output", Short: "o", Type: "string", Def: ""},
				// … in definition order; cobra's "help" last
			},
			Sorted: []uint16{ /* permutation by name */ },
		},
		{Name: "info", Kind: cobra.PlanLocal, Cap: 8, Flags: /* … */},
	},
}

func init() { cobra.RegisterTree(&hamadryadTree) } // next to RegisterPrebuilt
```

## 2. How the tables plug in, with no change to user code

Building with tables differs from building without them only in **where the
storage comes from**. Every value a user can observe still comes from the user's
own calls. `RootCmd()`, `AddCommand` and `Flags().XxxVar(&local, …)` all run as
before. They have to: flag values point to the locals of `RootCmd`, and RunE and
Args are closures over those locals (fwimg main.go:179-226). No table can stand in
for them without rewriting the program.

- **Plan lookup.** `Command.Flags()` and `PersistentFlags()` (command.go:1799,
  1877) create the set under `c.DisplayName()` already. With a registered `Tree`,
  they also attach the plan for `(name, kind)`, found by binary search with no
  allocation. Plans that share a name are told apart by their first flag. Two
  plans with the same name and the same flags are the same plan.
- **Slab.** On the first definition, the set allocates `make([]Flag, len(plan))`
  and `make([]*Flag, 0, plan.Cap)`, which is 2 allocations instead of one per flag
  plus about 7 slice growths. `varP` (flag.go:595) checks that the name and
  shorthand are the next ones the plan expects, then fills `&slab[i]` instead of
  `new(Flag)`. Fields, `captureDefault`, `AddFlag` checks and the panic messages are
  unchanged. Each `*Flag` is still distinct and mutable. Only its memory is
  shared, so a retained `*Flag` keeps its slab alive (40 small structs).
- **Mismatch means abandon.** If the name differs, if `AddFlag` is called with a
  foreign `*Flag`, or if the plan runs out, the set drops its plan and continues
  on the run-time path. The flags already in the slab stay valid.
- **Plumbing.** The plan travels from cobra to pflag through an `internal/`
  package of this module, so pflag gains no exported API. The only new exported
  API is `cobra.Tree`, `RegisterTree` and `GenerateTree`, following the existing
  `RegisterPrebuilt` precedent (prebuilt.go:65).
- **Uses of a plan that stays intact** (slice 3). When every flag matched, in
  order, the set can use the plan's precomputed name order (it replaces
  `sortedByName`, flag.go:244, and `reflectlite.Swapper`) and a binary search over
  the plan's sorted names (it replaces the index map, flag.go:385). Each `DefValue`
  is taken from the table only when the typed default captured at run time equals
  the recorded one. A default read from the environment, the OS or the clock
  therefore still formats live.
- **What cannot be static:** closures (`Run*`, `Args`, `ValidArgsFunction`,
  completion functions), the values and the variables they point to,
  `Annotations` maps (mutable per flag), `Command` structs (allocated by the
  user), contexts and writers. They stay at run time. That is a floor of about 8 on
  fwimg.

## 3. Staleness and fallback

- **A plan is a capacity hint that is checked at every step.** The table supplies
  no observable value unless a check at run time has just shown it equal to what
  live construction would produce (the matched name and shorthand sequence, and the
  equal typed default). A stale plan, a corrupt one or one belonging to another
  program can therefore change the allocation count only, never the output. Section
  4 fuzzes this property.
- **Help and usage text** keep their per-command signature (prebuilt.go:183-220).
- **`Format`.** Tables of another format are ignored (prebuilt.go:66).
- **Detection in CI rather than silent decay.** The generated test
  (gen.go:144) already fails on a changed `InputHash` and on any difference in
  text. It also gets a **plan hit-rate assertion**: building `newRoot()` and
  running each probe path must leave every planned set intact. A table that no
  longer fits makes the program's own tests fail, instead of quietly costing
  allocations.
- **Concurrency.** The tables are immutable and each set's slab is its own. The
  existing `-race` tests (startup_race_test.go, startup_copy_race_test.go) are
  extended to build trees from 8 goroutines with the tables registered.

## 4. Fidelity proof against upstream

1. **Three-way oracle.** The differential suite (oracle/cobra_test.go: same spec,
   same argv, comparing stdout, stderr, error, the command that ran and hook order)
   runs three times: upstream, ours without tables, and ours with a `Tree` built in
   memory from the same spec by `GenerateTree`. The three must be equal on every
   case, error paths included (unknown flag, redefinition panic, bad shorthand,
   required flags, flag groups).
2. **Corrupted-plan fuzz.** A fuzz target applies random edits to a correct plan
   (rename, reorder, drop, add, wrong defaults, wrong `Cap`, a plan that belongs to
   another command) and asserts that the output equals the run without tables.
   The corpus is committed.
3. **Stale-tree cases.** The tree is changed after generation: a flag added,
   reordered, renamed; a default taken from a variable written before
   `Flags()`; `Use` set after `Flags()`; an explicit `AddFlag`; `ResetFlags`; two
   trees built at once. Each case asserts that the output equals upstream's and
   that the plan was abandoned. A test-only counter makes the abandonment visible.
4. **Allocation pins.** `AllocsPerRun` pins on the design5 tree, for both upstream
   and ours, so a regression or an unclaimed gain shows up in CI.
5. Two adversarial reviews per slice, as #28 requires.

## 5. Expected gain, and how it is measured

The estimate is for the fwimg-like tree, `--version` on the whole tree
(upstream 228, today 133). Each figure is the measured size of the category it
removes. None of them has been measured as a result yet:

| slice | removes | expected | vs upstream |
|---|---|---:|---:|
| today | | 133 | −42 % |
| S1 flag slab + pre-sized storage | 56 `*Flag` → 3 slabs; ~20 slice growths → 3 | ≈ 63 | −72 % |
| S3 intact-plan lookup and sorting | 4 index map, ~2 sorted copy and swapper | ≈ 57 | −75 % |
| S4 lazy cobra-own commands | most of the ~16 for `__complete`, `help`, `completion` | ≈ 45 | −80 % |

The help path gains the same flag savings on top of the text already pre-built
(lz4c `RootCmd`+`--help`: 100 without tables, 52 with, README.md:105). The gain
scales with the number of flags: it is about one allocation per flag, plus the
slice growth of each set. lz4c (14 at build) and replystamp (24 at build) have
small trees (README.md:69-70), so their absolute gain will be small. That is a
prediction, and the pilots are where it gets measured.

**Measurement plan.** It uses the existing startup-pilots CI job
(tools/clistart, pilot/allocs_test.go.tmpl) on fwimg, lz4c and replystamp,
with three columns: upstream v1.10.2, hamadryad without tables, and hamadryad
with `-tags hamadryad`.
- Exact allocations: `RootCmd`, `--version`, `--help`, one real subcommand, plus
  the allocations made at process `init`, which must not grow.
- Wall time: `startbench`, 400 interleaved rounds on one core, with an A/A
  floor from the same code built twice, as in CI run 46506608058. Only a gain
  above the floor is claimed.
- Binary size (`nmsum`): the tables add rodata. Report it.

## 5b. Hook pilots: how much of a start cobra is, and how often it starts

The CLIs that start most often on this machine are the harness hooks, which run
before or after every tool call of every session. Two are added as pilots. The
sources were read from the module cache, at the versions installed in
`~/.local/bin` (`go version -m`).

**guard-bash (gitsafe v0.74.0): cobra's share is zero.** `main` is
`osExit(run(os.Stdin, os.Stdout))` (cmd/guard-bash/main.go:82), and the binary
lists no cobra or pflag dependency. Nothing in this design can make it faster.
It stays as the control: its start is the runtime-plus-exec floor that every
hook pays.

**replystamp (fleettools v0.207.2): cobra runs on `--pretool` and `--hook`, not
on `--clock`.** `--clock` is answered from the raw argv before cobra is touched
(main.go:184). `--pretool` runs before every tool call, and `--hook` runs at
every Stop. Both build `RootCmd()` (main.go:331: six root flags, interspersed
off, a help func, one `why` subcommand with one flag) and drive it through
`cli.Drive` (main.go:210). `oracle/design5_profile_test.go` rebuilds that shape:

| replystamp shape, AllocsPerRun | upstream v1.10.2 | hamadryad v0.4.3 |
|---|---:|---:|
| `RootCmd()` only | 29 | 23 |
| `RootCmd()` + `--pretool` (RunE does nothing) | 125 | 53 |
| `RootCmd()` + `--hook` | 125 | 53 |
| for scale: Go runtime and `fmt` init, before `main` (scratch probe, `runtime.MemStats.Mallocs`) | 178 | 178 |

What this measures:
- The ceiling on what precompilation can still win for replystamp is the 53
  allocations that cobra makes today. Of these, 23 are building the tree and 30
  are executing it.
- The step that is worth the most per start is already available: going from
  upstream to hamadryad v0.4.3 saves 72 allocations per start. That is a go.mod
  change in fleettools, which belongs to the go-fleettools session, not to step 5.
- Wall time was not measured. The 1-minute load was 10.9, and the rule is no
  timing above 8. Inference, to be measured by `startbench` in CI: 53 small
  allocations cost microseconds, while exec and runtime start of a Go binary
  cost milliseconds. Cobra's share of a hook's wall time is therefore probably
  under 1 %, and the transcript read in `run` is probably larger than both.

**Ranking by gain per start × start frequency.** Start frequency per hook was
not counted. It is one start per tool call per session, against interactive use
for fwimg and lz4c, so the hooks dominate by at least two orders of magnitude.
Estimated gain per start, by slice:
- S4 (lazy `__complete`, `help` and `completion`) removes the same 12 to 16
  allocations whatever the size of the tree, because those commands belong to
  cobra and not to the user. Measured on the fwimg profile: 6 + 6 + 4.
- S1 removes about one allocation per flag plus the slice growth of each set:
  about 9 on replystamp's 7 flags (estimate), and about 70 on fwimg's 56.
- S3 removes a few allocations, and only on trees with more than 8 flags (the
  index threshold, pflag/flag.go:81), so it removes nothing on replystamp.

Weighted by frequency, S4 comes first, and it needs no generator. S1 and S2 come
second: they give the largest gain on large trees, but those are the rare starts.

## 6. Slices, ordered by expected gain per start × start frequency

1. **S4: lazy `__complete`, `help` and `completion` commands** (≈ −12 to −16 on
   every tree, hooks included; no generator needed). This is a run-time change,
   not a table. It reuses the v0.4 `lazyState` technique. Copying a command and
   reading its children while it is built have known failure modes (#22, #26),
   so it needs the 5-operation sequence comparison again. Measured on the
   replystamp shape (53 today) and on fwimg.
2. **S1: flag slab and pre-sized storage, with an in-memory `GenerateTree`.**
   It makes the biggest cut on large trees (≈ −70 on fwimg `--version`, about
   −9 on replystamp) for a small change: `varP`/`formalAppend` plus the plan
   plumbing. Its proof is the three-way oracle and the corrupted-plan fuzz.
   Measured with the design5 pins.
3. **S2: `hamadryad gen` emits the `Tree`** (format 2, same file, same tag) and
   the generated test asserts the plan hit rate. It gives no gain on its own, but
   without it S1 cannot reach the pilots. Measured on fwimg, lz4c and replystamp
   in CI, with guard-bash as the no-cobra control.
4. **S3: lookup, sorting and verified `DefValue` from an intact plan** (≈ −6 on
   `--version`, more on `--help`). It is small, but it gives the table observable
   surface, so it needs the verification rules of section 2.
5. **S5: a cheaper help signature.** `renderSig` (prebuilt.go:184) builds
   `LocalFlags`/`InheritedFlags` and path strings to check the text. With an intact
   plan, part of the hash can be replaced by "plan intact", but only once the
   profile of `--help` with tables shows it matters.
6. **S6: pre-built completion scripts** (`completion bash|zsh|fish|powershell`),
   keyed by root name and options. This is a rare path, so it comes last.
7. Every slice is released and updates the README, the docs status page and the
   landing, as #28 requires.

## Decisions (user, 2026-12-16)

These replace the open questions of the first draft.

1. **The promise means about one allocation per command, not one per flag.**
   `RootCmd()` still runs, because values and closures belong to its locals.
   There is no generated replacement `RootCmd`.
2. **Build tag: on by default, as merged in #54.** On the default route
   (the CLI imports `github.com/go-hamadryad/hamadryad/cobra`), `hamadryad gen`
   emits `//go:build !hamadryad_notables`; `-tags hamadryad_notables` opts out.
   The drop-in route keeps `//go:build hamadryad`. Motive measured in #54
   (startbench, 3 copies, A/A floor ~19 µs): fwimg `--help` −26 µs with the
   tables against +35 µs without them, lz4c `--help` −78 µs. The missing CI
   lane for a tagless default-route CLI is #55.
3. **S3 surface: allowed, verified.** The table may supply sorted order, lookup
   and `DefValue`, only after the run-time check of section 2.
4. **S4** is merged (#32); the question is moot.
5. **Hook adoption** is done: the fleet hook CLIs import hamadryad's cobra path
   (replystamp 125 → 53 allocations per start).
6. **Exported API beyond upstream** (`cobra.Tree`, `RegisterTree`,
   `GenerateTree`) is accepted, on the `RegisterPrebuilt` precedent.

## Metric: wall time first

Each slice is judged by `offload startbench` (interleaved rounds, several
copies per variant, A/A floor reported). Allocation counts stay exact and are
reported, but they are a secondary counter: a slice that saves allocations
without moving wall time beyond the A/A floor is not a gain, and one that is
slower on any measured command is a regression.

Why: on fwimg (#28, comment 7775301021), about half of the cost of building
the tree is kernel time on page faults of the binary's own code and data
(~1.5–1.9 µs per fault, ~25 extra faults for the build), not allocation. The
Flag slab saved allocations and measured slower on replystamp for that reason,
and was removed. `MADV_POPULATE_READ` on the text was measured slower too.
The next lever is therefore less code and data touched at start-up.

## After the ceiling: same user experience, no API compatibility

User direction, 2026-12-16: once hamadryad reaches the ceiling of what it can
gain while staying API-compatible with cobra, explore a variant that keeps
cobra's user experience (flags, help, completion, error messages as the CLI's
user sees them) and drops API compatibility.

The ceiling is measured, not guessed: startbench compares a pilot on hamadryad
with the same CLI hand-written on a minimal parser offering the same user
experience. That gap is the most a compatibility-free design could reclaim. If
it falls under the A/A floor, the variant is not worth building.
