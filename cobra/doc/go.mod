module github.com/go-hamadryad/hamadryad/cobra/doc

go 1.27.4

require (
	github.com/cpuguy83/go-md2man/v2 v2.0.6
	github.com/go-hamadryad/hamadryad v0.4.3
	go.yaml.in/yaml/v3 v3.0.4
)

require github.com/russross/blackfriday/v2 v2.1.0 // indirect

// Tests and the CI run against this checkout; consumers resolve the tagged
// version of the root module.
replace github.com/go-hamadryad/hamadryad => ../../
