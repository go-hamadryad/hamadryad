// Package hamadryad is planned as a drop-in, API-compatible substitute for
// github.com/spf13/cobra whose command tree is built at compile time into
// static tables, with construction at run time kept only as the fallback.
//
// Status: v0.1.0 holds the flag layer only, in the pflag subpackage (a port of
// spf13/pflag v1.1.0). This root package holds no library code yet; see
// https://go-hamadryad.github.io/docs/ for the intent and the measurement it
// starts from.
package hamadryad
