module github.com/go-hamadryad/hamadryad/tools/bench/shellwords

go 1.27.4

require (
	github.com/go-hamadryad/hamadryad v0.7.0
	github.com/google/shlex v0.0.0-20191202100458-e7afc7fbc510
	mvdan.cc/sh/v3 v3.15.0
)

replace github.com/go-hamadryad/hamadryad => ../../..
