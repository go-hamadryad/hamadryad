# Ceiling of a compatibility-free design

Question: how much start-up wall time could a design that gives up cobra
compatibility still reclaim over hamadryad v0.18.0? Method: the same CLI,
written by hand on a minimal std-lib parser giving the same user experience.
The gap hamadryad to minimal is the ceiling. A gap under the A/A floor would
mean the variant is not worth building.

## Result

The ceiling is real and well above the A/A floor. On every path measured,
the minimal variant is 112 to 167 us faster than hamadryad (floor 10.7 to
21.0 us), i.e. 11 to 15 % of the hamadryad start-up. About 80 % of that gap
is shared by a bare `func main(){}`: it is binary size and runtime
page-faulting, not parsing.

## Method

- Host: fractal (AMD Ryzen 9 7950X, Linux 7.0.0-48, go1.27.5), via
  `offload startbench`, driver pinned to cpu 14, single core.
- 400 rounds (+5 warm-up), order shuffled each round, 3 byte-identical
  copies per variant, medians, `--baseline up`, `--max-load 8`.
  1-minute load during the runs: 5.8 to 7.2 (never above 8).
- A/A floor: 95th percentile of the median difference between byte-identical
  copies (startbench bootstrap). A difference is a gain only if all three
  copies agree and clear it.
- Variants: `up` cobra v1.10.2, `ham` hamadryad v0.18.0 (generated prebuilt
  tables), `min` hand-written on std-lib, `bare` empty main.
- Equivalence: `TestEquivalence` / `TestPilotsMatch` check ham and min against
  upstream on stdout, stderr and exit code over about 59 cases.
- Harness: `tools/ceiling` (`cmd/ceilingbuild` builds linux/amd64 and drives
  startbench). Run:
  `go run ./cmd/ceilingbuild --out <dir> --run --rounds 400`.
- Allocations: `testing.AllocsPerRun` (exact). Page faults: wait4 median
  `minflt`.

## Timings (median us, mean of the 3 copies)

| pilot / path | up | ham | min | bare | A/A floor | ham to min |
|---|---:|---:|---:|---:|---:|---:|
| fwimg `--version` | 1098.7 | 1015.4 | 865.1 | 830.6 | 21.0 | 150 |
| fwimg `--help` | 1108.5 | 1012.2 | 845.3 | 809.8 | 11.8 | 167 |
| fwimg `info x` | 1108.3 | 1018.7 | 875.4 | 838.7 | 16.0 | 143 |
| stamp `--pretool` | 1051.2 | 984.2 | 859.8 | 831.7 | 12.4 | 124 |
| stamp `--help` | 1004.2 | 946.0 | 834.1 | 804.5 | 10.7 | 112 |

All verdicts: ham, min and bare faster than up on all 3 copies.
min minus bare (what the minimal CLI itself costs): 28 to 37 us.

## Page faults (wait4 median minflt)

| path | up | ham | min | bare |
|---|---:|---:|---:|---:|
| fwimg `--version` | 247 | 217 | 173 | 162 |
| fwimg `--help` | 257 | 225 | 173 | 162 |
| fwimg `info x` | 245 | 217 | 171 | 162 |
| stamp `--pretool` | 229 | 214 | 169 | 162 |
| stamp `--help` | 229 | 214 | 171 | 162 |

## Binary size (linux/amd64, bytes)

bare 1,908,452; fwimg up 3,837,849, ham 3,523,291, min 2,433,650;
stamp up 3,815,649, ham 3,484,556, min 2,428,767.

## Allocations per run

| path | up | ham | min |
|---|---:|---:|---:|
| fwimg build | 133 | 92 | n/a |
| fwimg `--version` | 228 | 114 | 0 |
| fwimg `--help` | 691 | 179 | 0 |
| fwimg `info x` | 232 | 118 | 2 |
| stamp build | 29 | 20 | n/a |
| stamp `--pretool` / `--hook` | 125 | 43 | 0 |
| stamp `--help` | 123 | 40 | 0 |

## The split

Construction/parsing versus size and faults (README origin/main
README.md:539-545):

- Distance up to bare is 200 to 300 us; ham captures 50 to 95 us of it.
- Of the remaining ham to min gap (112 to 167 us), the fault delta is
  44 to 52 minflt (ham 214-225, min 169-173) and the binary shrinks by
  about 1.1 MB. Allocations drop from 40-179 to about 0, but at about
  0.1 us each these cost well under 20 us. The rest tracks binary size and
  page faults: min sits only 28 to 37 us above a bare main with 7 to 11
  more faults.
- Reading: most of what a compatibility-free design wins is the smaller
  binary (fewer pages mapped and faulted, less runtime init for
  unreferenced packages such as fmt, reflect, text/template and
  unicode tables pulled in by cobra/pflag), not a cheaper parser. A
  design that dropped those dependencies while keeping the cobra API
  surface is the part worth studying; parser changes alone are bounded by
  the 28-37 us min-minus-bare cost.

## Limits (the min variants are a lower bound)

- They validate and discard values, have no completion command, no
  per-subcommand help, and embed a static `help.txt`. Real feature parity
  would cost more than measured.
- Per-run noise: copies of one variant differ by up to 12 us; the floor
  accounts for it.

## Not measured

- PMU counters (`perf stat`): `sudo -n offload-perfstat` needs interactive
  authentication here, so only wait4 counts are reported.
- Timing of `stamp --hook` (identical code path to `--pretool`; allocations
  are equal at 43), and maxrss.
- Other hosts (only Zen 4 measured).

## Note on CI

`buildscan` reports that no configuration compiles `tools/ceiling`: CI does
not build this module. It is vetted locally (`buildscan --vet`), tested with
`gotest`, and swept with `mutsweep`.
