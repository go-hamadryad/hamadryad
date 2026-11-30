package cobra

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// errRecording is returned when two generations or verifications overlap: the
// recorder is process-wide because the default functions have no other channel.
var errRecording = errors.New("cobra: a prebuilt generation or verification is already running")

// GeneratePrebuilt renders the help and usage of every command newRoot builds
// and returns them as tables. newRoot must return a fresh tree each call (it is
// the CLI's RootCmd). A command whose help or usage is not produced by the
// default functions (custom template or function) gets no entry: it keeps
// rendering live.
func GeneratePrebuilt(newRoot func() *Command) (*Prebuilt, error) {
	r := &recording{sigs: map[string]uint64{}}
	if !recorder.CompareAndSwap(nil, r) {
		return nil, errRecording
	}
	defer recorder.Store(nil)

	// The tree is walked after the first help run: the help and completion
	// commands are added at execution, and the listings show them.
	probe := newRoot()
	if _, err := helpRun(probe, nil); err != nil {
		return nil, err
	}
	var paths [][]string
	walkPaths(probe, nil, &paths)

	p := &Prebuilt{Format: PrebuiltFormat}
	for _, parts := range paths {
		for k := range r.sigs {
			delete(r.sigs, k)
		}
		root := newRoot()
		if _, err := helpRun(root, parts); err != nil {
			return nil, err
		}
		c := findPath(root, parts)
		if c == nil {
			return nil, fmt.Errorf("cobra: command %q is not in a second tree built by newRoot; newRoot must be deterministic", strings.Join(parts, " "))
		}
		path := c.CommandPath()
		sig, ok := r.sigs[path]
		if !ok {
			continue // not rendered by the default help function
		}
		var help, usage bytes.Buffer
		if err := renderHelp(&help, c); err != nil {
			return nil, err
		}
		if err := renderUsage(&usage, c); err != nil {
			return nil, err
		}
		if again := r.sigs[path]; again != sig {
			return nil, fmt.Errorf("cobra: the signature of %q changed while it rendered", path)
		}
		p.Commands = append(p.Commands, PrebuiltCommand{Path: path, Sig: sig, Help: help.String(), Usage: usage.String()})
	}
	return p, nil
}

// renderHelp and renderUsage are the default functions GeneratePrebuilt renders
// with; a test replaces them to force the error a failing render would report,
// which no command of a running tree provokes (a template error exits the
// process before generation reaches the direct call).
var (
	renderHelp  = defaultHelpFunc
	renderUsage = defaultUsageFunc
)

// VerifyPrebuilt is the equality oracle: it reports every way in which the
// tables p differ from what newRoot's tree renders live, with the tables
// switched off. A nil result means each command's recorded signature, help and
// usage equal the live ones, and no command the default functions render is
// missing from the tables.
func VerifyPrebuilt(p *Prebuilt, newRoot func() *Command) error {
	live, err := GeneratePrebuilt(newRoot)
	if err != nil {
		return err
	}
	if p == nil {
		return errors.New("cobra: no tables")
	}
	if p.Format != live.Format {
		return fmt.Errorf("cobra: tables are format %d, this package writes %d", p.Format, live.Format)
	}
	var diffs []string
	have := map[string]PrebuiltCommand{}
	for _, e := range p.Commands {
		have[e.Path] = e
	}
	for _, l := range live.Commands {
		e, ok := have[l.Path]
		switch {
		case !ok:
			diffs = append(diffs, fmt.Sprintf("%q: missing from the tables", l.Path))
			continue
		case e.Sig != l.Sig:
			diffs = append(diffs, fmt.Sprintf("%q: signature %#x, live %#x", l.Path, e.Sig, l.Sig))
		case e.Help != l.Help:
			diffs = append(diffs, fmt.Sprintf("%q: help differs", l.Path))
		case e.Usage != l.Usage:
			diffs = append(diffs, fmt.Sprintf("%q: usage differs", l.Path))
		}
		delete(have, l.Path)
	}
	for path := range have {
		diffs = append(diffs, fmt.Sprintf("%q: in the tables, not in the tree", path))
	}
	if len(diffs) > 0 {
		return fmt.Errorf("cobra: prebuilt tables are stale:\n  %s", strings.Join(sortedStrings(diffs), "\n  "))
	}
	return nil
}

// helpRun executes `<parts> --help` on root with the output discarded.
func helpRun(root *Command, parts []string) (string, error) {
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(append(append([]string{}, parts...), "--help"))
	if err := root.Execute(); err != nil {
		return "", fmt.Errorf("cobra: running %q --help: %w", strings.Join(parts, " "), err)
	}
	return buf.String(), nil
}

func walkPaths(c *Command, prefix []string, out *[][]string) {
	*out = append(*out, append([]string{}, prefix...))
	for _, sub := range c.Commands() {
		walkPaths(sub, append(prefix, sub.Name()), out)
	}
}

func findPath(root *Command, parts []string) *Command {
	c := root
	for _, name := range parts {
		var next *Command
		for _, sub := range c.Commands() {
			if sub.Name() == name {
				next = sub
				break
			}
		}
		if next == nil {
			return nil
		}
		c = next
	}
	return c
}

func sortedStrings(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}
