# hamadryad

[![Go Reference](https://pkg.go.dev/badge/github.com/go-hamadryad/hamadryad.svg)](https://pkg.go.dev/github.com/go-hamadryad/hamadryad)
[![ci](https://github.com/go-hamadryad/hamadryad/actions/workflows/ci.yml/badge.svg)](https://github.com/go-hamadryad/hamadryad/actions/workflows/ci.yml)
[![License: BSD-3-Clause](https://img.shields.io/badge/license-BSD--3--Clause-blue.svg)](LICENSE)
[![status: design](https://img.shields.io/badge/status-design-orange.svg)](https://go-hamadryad.github.io/docs/status/)

**A drop-in, API-compatible substitute for [spf13/cobra](https://github.com/spf13/cobra)
whose command tree is pre-built at compile time into static tables.**

> **Status: design.** There is no library code yet: this repository holds a
> README, the licence, a CI skeleton and a `doc.go`. What follows is the intent,
> not features that exist.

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

## Licence

BSD-3-Clause, see [LICENSE](LICENSE).
