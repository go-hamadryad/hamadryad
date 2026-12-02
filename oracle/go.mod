module github.com/go-hamadryad/hamadryad/oracle

go 1.27.4

require (
	github.com/go-hamadryad/hamadryad v0.4.3
	github.com/go-hamadryad/hamadryad/cobra/doc v0.0.0-00010101000000-000000000000
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
)

require (
	github.com/cpuguy83/go-md2man/v2 v2.0.6 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/russross/blackfriday/v2 v2.1.0 // indirect
	go.yaml.in/yaml/v3 v3.0.4 // indirect
)

replace github.com/go-hamadryad/hamadryad => ../

replace github.com/go-hamadryad/hamadryad/cobra/doc => ../cobra/doc
