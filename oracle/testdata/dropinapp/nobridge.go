//go:build !bridge

package main

import "github.com/spf13/pflag"

func addBridge(*pflag.FlagSet) {}
