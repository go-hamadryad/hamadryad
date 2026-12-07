//go:build plan9 || js

package main

import "os"

// stopSignals where syscall has no SIGHUP or SIGQUIT (Plan 9 notes, js): only
// the interrupt.
var stopSignals = []os.Signal{os.Interrupt}
