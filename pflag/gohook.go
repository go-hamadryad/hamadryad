// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pflag

// AddGoParser registers p to be parsed, with no arguments, at the start of
// every Parse of f. It is how package pflag/goflag keeps upstream's
// AddGoFlagSet behaviour (a std *flag.FlagSet added to a FlagSet is parsed
// by Parse, upstream flag.go:1294-1299) without this package importing the
// std flag package, which every binary would then pay for at start-up. A
// *flag.FlagSet satisfies the interface. It is not part of upstream pflag.
func (f *FlagSet) AddGoParser(p interface{ Parse([]string) error }) {
	f.addedGoFlagSets = append(f.addedGoFlagSets, p)
}
