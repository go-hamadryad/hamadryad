package cobra

import (
	"io"
	"sync/atomic"

	flag "github.com/go-hamadryad/hamadryad/pflag"
)

// Pre-built help and usage text.
//
// `hamadryad gen` renders the help and the usage of every command of a CLI at
// generation time and emits them as immutable tables (zz_hamadryad_prebuilt.go).
// At run time the default help and usage functions look their command up in the
// registered tables and, when the command's signature still equals the one the
// text was rendered from, write the text instead of rendering it. Any other
// case (no table, an unknown command path, a signature that differs because the
// program changed the tree, a custom template or function) renders live, exactly
// as before: the tables are an accelerator, never a second source of truth.
//
// The signature is a 64-bit FNV-1a hash of every value the two default render
// functions read: the command's own text fields and predicates, its children's
// as the listing shows them, its groups, and every flag of the local and
// inherited sets with the fields FlagUsages prints. It is computed at the moment
// of rendering, after the help flag has been added and the persistent flags
// merged, by the same code at generation and at run time.

// PrebuiltCommand is the pre-rendered text of one command.
type PrebuiltCommand struct {
	Path  string // CommandPath()
	Sig   uint64 // signature of the state Help and Usage were rendered from
	Help  string // what the default help function writes
	Usage string // what the default usage function writes
}

// Prebuilt is the table set of one CLI.
type Prebuilt struct {
	// Format is the version of the signature and of the table layout; tables of
	// another format are ignored.
	Format int
	// InputHash is the digest of the sources the tables were generated from (see
	// the gen package). It is checked by the generated test, not at run time.
	InputHash string
	Commands  []PrebuiltCommand
	// Plans size the flag sets of the tree (list capacity; see
	// pflag's FlagSet.RegisterPlans). They are a capacity hint: they change
	// allocations only. Sorted by (Set, First).
	Plans []FlagPlan
}

// FlagPlan describes one flag set of the tree: the name of the set, the first
// flag the set defines itself, how many flags it creates and how long its list
// ends up.
type FlagPlan struct {
	Set, First string
	Cap        int
}

// planRegistrar is implemented by this module's pflag. It is reached by an
// interface assertion and not by name, so that this package compiles, and works
// as before, against an upstream pflag that has no plans.
type planRegistrar interface {
	RegisterPlans(n int, at func(i int) (set, first string, caps int))
}

// planTable is the Plans of the registered tables. planAt reads it, so that
// registering hands pflag a function that captures nothing: a static table
// registered from init costs no allocation.
var planTable atomic.Pointer[[]FlagPlan]

func planAt(i int) (set, first string, caps int) {
	t := planTable.Load()
	if t == nil || i < 0 || i >= len(*t) {
		return "", "", 0 // a table replaced under a reader: no plan
	}
	e := &(*t)[i]
	return e.Set, e.First, e.Cap
}

// planTarget returns the value asserted to planRegistrar; a test replaces it
// with one that lacks the method, as an upstream pflag's FlagSet does.
var planTarget = func() any { return flag.CommandLine }

func registerPlans(p *Prebuilt) {
	r, ok := planTarget().(planRegistrar)
	if !ok {
		return
	}
	if p == nil {
		r.RegisterPlans(0, nil)
		planTable.Store(nil)
		return
	}
	planTable.Store(&p.Plans)
	r.RegisterPlans(len(p.Plans), planAt)
}

// PrebuiltFormat is the Format this package reads.
const PrebuiltFormat = 1

var (
	registered atomic.Pointer[Prebuilt]
	// recorder is set only while tables are being generated or verified.
	recorder atomic.Pointer[recording]
)

// recording collects what the default functions rendered while the pre-built
// lookup is switched off.
type recording struct {
	sigs map[string]uint64
}

// RegisterPrebuilt installs the tables the default help and usage functions
// consult. The generated file calls it from init; a nil or foreign-format table
// set leaves rendering live.
func RegisterPrebuilt(p *Prebuilt) {
	if p != nil && p.Format != PrebuiltFormat {
		p = nil
	}
	registerPlans(p)
	registered.Store(p)
}

// RegisteredPrebuilt returns the tables RegisterPrebuilt installed, or nil.
func RegisteredPrebuilt() *Prebuilt { return registered.Load() }

// lookupPrebuilt returns the pre-rendered entry of c when the tables are
// registered and still describe c.
func lookupPrebuilt(c *Command) *PrebuiltCommand {
	p := registered.Load()
	if p == nil || recorder.Load() != nil {
		return nil
	}
	path := c.CommandPath()
	for i := range p.Commands {
		e := &p.Commands[i]
		if e.Path != path {
			continue
		}
		if e.Sig != renderSig(c) {
			return nil
		}
		return e
	}
	return nil
}

// notePrebuilt records the signature c has at render time, for generation.
func notePrebuilt(c *Command) {
	if r := recorder.Load(); r != nil {
		r.sigs[c.CommandPath()] = renderSig(c)
	}
}

// writePrebuiltHelp writes the pre-rendered help of c to w and reports whether
// it did.
func writePrebuiltHelp(w io.Writer, c *Command) bool {
	notePrebuilt(c)
	e := lookupPrebuilt(c)
	if e == nil {
		return false
	}
	_, _ = io.WriteString(w, e.Help)
	return true
}

// writePrebuiltUsage is writePrebuiltHelp for the usage text.
func writePrebuiltUsage(w io.Writer, c *Command) bool {
	notePrebuilt(c)
	e := lookupPrebuilt(c)
	if e == nil {
		return false
	}
	_, _ = io.WriteString(w, e.Usage)
	return true
}

// sigHash is an FNV-1a accumulator. Strings are length-delimited so that
// ("ab","c") and ("a","bc") differ.
type sigHash uint64

const (
	fnvOffset = 14695981039346656037
	fnvPrime  = 1099511628211
)

func (h *sigHash) str(s string) {
	x := uint64(*h)
	for i := 0; i < len(s); i++ {
		x ^= uint64(s[i])
		x *= fnvPrime
	}
	x ^= 0xff
	x *= fnvPrime
	*h = sigHash(x)
}

func (h *sigHash) num(n int) {
	x := uint64(*h)
	v := uint64(n)
	for i := 0; i < 8; i++ {
		x ^= v & 0xff
		x *= fnvPrime
		v >>= 8
	}
	*h = sigHash(x)
}

func (h *sigHash) flag(b bool) {
	if b {
		h.num(1)
	} else {
		h.num(0)
	}
}

func (h *sigHash) flags(fs *flag.FlagSet) {
	h.flag(fs.SortFlags)
	n := 0
	fs.VisitAll(func(f *flag.Flag) {
		n++
		h.str(f.Name)
		h.str(f.Shorthand)
		h.str(f.Usage)
		h.str(f.DefValue)
		h.str(f.NoOptDefVal)
		h.str(f.Deprecated)
		h.str(f.ShorthandDeprecated)
		h.flag(f.Hidden)
		h.str(f.Value.Type())
	})
	h.num(n)
}

// renderSig hashes everything defaultHelpFunc and defaultUsageFunc read from c.
func renderSig(c *Command) uint64 {
	h := sigHash(fnvOffset)
	h.num(PrebuiltFormat)
	h.str(c.CommandPath())
	h.str(c.DisplayName())
	h.str(c.UseLine())
	h.str(c.NameAndAliases())
	h.str(c.Long)
	h.str(c.Short)
	h.str(c.Example)
	h.num(len(c.Aliases))
	h.flag(c.Runnable())
	h.flag(c.HasSubCommands())
	h.flag(c.HasAvailableSubCommands())
	h.flag(c.HasHelpSubCommands())
	h.flag(c.AllChildCommandsHaveGroup())
	h.num(c.UsagePadding())
	h.num(c.CommandPathPadding())
	for _, g := range c.Groups() {
		h.str(g.ID)
		h.str(g.Title)
	}
	h.num(len(c.Groups()))
	for _, sub := range c.Commands() {
		h.str(sub.Name())
		h.str(sub.Short)
		h.str(sub.GroupID)
		h.str(sub.CommandPath())
		h.flag(sub.IsAvailableCommand())
		h.flag(sub.IsAdditionalHelpTopicCommand())
		h.num(sub.NamePadding())
	}
	h.num(len(c.Commands()))
	h.flags(c.LocalFlags())
	h.flags(c.InheritedFlags())
	return uint64(h)
}
