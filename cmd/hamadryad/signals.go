//go:build !plan9

package main

import (
	"os"
	"syscall"
)

// stopSignals end a generation: interrupt, terminate, hangup and quit.
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}
