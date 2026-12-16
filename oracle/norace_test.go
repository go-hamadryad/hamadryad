//go:build !race

package oracle

// raceEnabled reports whether the race detector instruments this build, which
// changes how many allocations the runtime counts.
const raceEnabled = false
