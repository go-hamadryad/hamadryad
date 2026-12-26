package linkgraph

import (
	"bufio"
	"debug/elf"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Sizes is the loaded image of an ELF binary: what exec maps, so what a start
// can fault in. Debug information and symbol tables are not in it.
type Sizes struct {
	// Sections is the size of each allocated section.
	Sections map[string]uint64
	// Packages is the size of the symbols of each package, or of each of the
	// linker's own groups ("type:", "go:", ...), inside allocated sections.
	Packages map[string]uint64
	// Unsymbolled is, per section, the bytes no symbol covers (pclntab, type
	// data and padding are largely there).
	Unsymbolled map[string]uint64
}

// ReadSizes reads the allocated sections and symbols of the binary at path.
func ReadSizes(path string) (Sizes, error) {
	f, err := elf.Open(path)
	if err != nil {
		return Sizes{}, err
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		return Sizes{}, err
	}
	return sizesOf(f.Sections, syms), nil
}

func sizesOf(secs []*elf.Section, syms []elf.Symbol) Sizes {
	s := Sizes{Sections: map[string]uint64{}, Packages: map[string]uint64{}, Unsymbolled: map[string]uint64{}}
	covered := map[string]uint64{}
	for _, sec := range secs {
		if sec.Flags&elf.SHF_ALLOC != 0 {
			s.Sections[sec.Name] = sec.Size
		}
	}
	for _, y := range syms {
		i := int(y.Section)
		if i <= 0 || i >= len(secs) || secs[i].Flags&elf.SHF_ALLOC == 0 || y.Size == 0 {
			continue
		}
		s.Packages[PackageOf(y.Name)] += y.Size
		covered[secs[i].Name] += y.Size
	}
	for n, size := range s.Sections {
		if size > covered[n] {
			s.Unsymbolled[n] = size - covered[n]
		}
	}
	return s
}

// PackageOf names the package of a linker symbol: "net/url.escape" is in
// "net/url"; the linker's own symbols ("type:...", "go:...") keep their prefix.
func PackageOf(sym string) string {
	for _, p := range []string{"type:", "go:", "runtime.gcbits.", "gclocals·"} {
		if strings.HasPrefix(sym, p) {
			return p
		}
	}
	if i := strings.IndexByte(sym, '['); i >= 0 {
		sym = sym[:i]
	}
	slash := strings.LastIndexByte(sym, '/')
	if dot := strings.IndexByte(sym[slash+1:], '.'); dot >= 0 {
		return sym[:slash+1+dot]
	}
	return "(other)"
}

// Deps is the linker's -dumpdep output: for each symbol, the one that first
// reached it, and the symbols carrying a flag.
type Deps struct {
	Parent        map[string]string
	ReflectMethod []string
}

// ReadDeps reads "from [<flags>] -> to [<flags>]" lines; other lines are
// ignored.
func ReadDeps(r io.Reader) (Deps, error) {
	d := Deps{Parent: map[string]string{}}
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		from, to, ok := strings.Cut(sc.Text(), " -> ")
		if !ok {
			continue
		}
		from, fr := cutFlags(from)
		to, tr := cutFlags(to)
		for n, r := range map[string]bool{from: fr, to: tr} {
			if r && !seen[n] {
				seen[n] = true
				d.ReflectMethod = append(d.ReflectMethod, n)
			}
		}
		if _, ok := d.Parent[to]; !ok {
			d.Parent[to] = from
		}
	}
	slices.Sort(d.ReflectMethod)
	return d, sc.Err()
}

// cutFlags removes the linker's two flags from a name, in whichever order. A
// name that still carries one after both passes is not a linker's: it is
// refused with an empty name.
func cutFlags(s string) (name string, reflectMethod bool) {
	for range 3 {
		switch {
		case strings.HasSuffix(s, " <UsedInIface>"):
			s = strings.TrimSuffix(s, " <UsedInIface>")
		case strings.HasSuffix(s, " <ReflectMethod>"):
			s, reflectMethod = strings.TrimSuffix(s, " <ReflectMethod>"), true
		default:
			return s, reflectMethod
		}
	}
	return "", false
}

// Chain is the path by which sym was reached, root first.
func (d Deps) Chain(sym string) []string {
	out := []string{sym}
	seen := map[string]bool{sym: true}
	for {
		p, ok := d.Parent[sym]
		if !ok || seen[p] {
			break
		}
		out, seen[p], sym = append(out, p), true, p
	}
	slices.Reverse(out)
	return out
}

// Init is one package of GODEBUG=inittrace=1.
type Init struct {
	Package       string
	Bytes, Allocs uint64
}

// ReadInit reads the "init PKG @T ms, C ms clock, B bytes, N allocs" lines.
func ReadInit(r io.Reader) ([]Init, error) {
	var out []Init
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 11 || f[0] != "init" || f[8] != "bytes," || f[10] != "allocs" {
			continue
		}
		b, err := strconv.ParseUint(f[7], 10, 64)
		if err != nil {
			return nil, err
		}
		n, err := strconv.ParseUint(f[9], 10, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, Init{Package: f[1], Bytes: b, Allocs: n})
	}
	return out, sc.Err()
}
