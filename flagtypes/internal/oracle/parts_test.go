package oracle

import (
	"errors"

	"github.com/go-hamadryad/hamadryad/flagtypes"
)

// A small union for the stack tests: an index, or a GPT-like name.
type ifacePart interface{ isPart() }
type partIndex int
type partName string

func (partIndex) isPart() {}
func (partName) isPart()  {}

func parseIndex(arg string) (ifacePart, error) {
	if arg == "" {
		return nil, flagtypes.Skip
	}
	n := 0
	for i := 0; i < len(arg); i++ {
		if arg[i] < '0' || '9' < arg[i] {
			return nil, flagtypes.Skip
		}
		n = n*10 + int(arg[i]-'0')
		if n > 1<<31-1 {
			return nil, errors.New("index out of range")
		}
	}
	return partIndex(n), nil
}

func parseName(arg string) (ifacePart, error) {
	if arg == "" {
		return nil, errors.New("empty name")
	}
	return partName(arg), nil
}

var partForms = []flagtypes.Form[ifacePart]{
	{Name: "index", Prefix: "index:", Parse: parseIndex},
	{Name: "name", Prefix: "name:", Parse: parseName, Help: "a name"},
}
