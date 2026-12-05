module github.com/go-hamadryad/hamadryad/flagtypes/internal/oracle

go 1.27.4

require (
	github.com/go-hamadryad/hamadryad v0.5.2
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
	github.com/thediveo/enumflag/v2 v2.2.1
)

require github.com/inconshreveable/mousetrap v1.1.0 // indirect

// Tests run against this checkout; enumflag and upstream pflag/cobra are the
// oracles, and only this nested module requires them: the root go.mod gains
// no dependency.
replace github.com/go-hamadryad/hamadryad => ../../../
