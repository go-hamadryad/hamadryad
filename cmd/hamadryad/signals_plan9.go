package main

import "os"

// stopSignals on Plan 9 (notes, not signals): only the interrupt exists.
var stopSignals = []os.Signal{os.Interrupt}
