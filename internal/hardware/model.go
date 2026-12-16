// Package hardware describes source-level vector shapes and CPU capabilities.
// No host feature detection takes place in the compiler.
package hardware

import (
	"strconv"
	"strings"
)

// Revision participates in cache keys for code using the hardware contract.
const Revision = "hardware-v4"

type Feature struct {
	Name, Arch string
	Requires   string
	// Empty for baseline or query-only features.
	LLVM string
}

var features = [...]Feature{
	{"sse2", "x86_64", "", ""},
	{"avx2", "x86_64", "sse2", "+avx2"},
	{"fma", "x86_64", "avx2", "+avx2,+fma"},
	{"avx512f", "x86_64", "", "+avx512f"},
	{"avx512bw", "x86_64", "avx512f", "+avx512f,+avx512bw"},
	{"avx512dq", "x86_64", "avx512f", "+avx512f,+avx512dq"},
	{"avx512vl", "x86_64", "avx512f", "+avx512f,+avx512vl"},
	{"avx512vnni", "x86_64", "avx512f", "+avx512f,+avx512vnni"},
	{"neon", "aarch64", "", "+neon"},
	{"dotprod", "aarch64", "neon", "+neon,+dotprod"},
	{"sve", "aarch64", "", ""},
	{"sve2", "aarch64", "sve", ""},
	{"rvv", "riscv64", "", "+v"},
}

func Features() []Feature { return append([]Feature(nil), features[:]...) }

func Lookup(name string) (Feature, bool) {
	for _, f := range features {
		if f.Name == name {
			return f, true
		}
	}
	return Feature{}, false
}
func Query(op string) (Feature, bool) {
	name, ok := strings.CutPrefix(op, "cpu::has.")
	if !ok {
		return Feature{}, false
	}
	return Lookup(name)
}
func Specializable(name string) bool {
	if name == "auto" {
		return true
	}
	f, ok := Lookup(name)
	return ok && f.LLVM != ""
}

// A scalable shape describes a minimum group size only. Such shapes cannot
// enter fixed-size storage, the language 22 parser or the C ABI.
type Shape struct {
	Element         string
	Lanes, LaneBits int
	Scalable        bool
}

// Comparisons preserve the vector type and fill every bit of a true lane.
func (s Shape) MaskBits() int { return s.LaneBits }
func (s Shape) Bits() int     { return s.Lanes * s.LaneBits }
func (s Shape) Alignment() int {
	if s.Scalable {
		return 0
	}
	return s.Bits() / 8
}
func (s Shape) Name() string { return s.Element + "x" + strconv.Itoa(s.Lanes) }
func (s Shape) Legacy() bool {
	return !s.Scalable && s.Bits() == 128 && (s.Element == "u8" || s.Element == "i32" || s.Element == "u32")
}

func Widths() []int { return []int{128, 256, 512} }

var shapes = func() map[string]Shape {
	m := map[string]Shape{}
	for lane, bits := range map[string]int{"u8": 8, "i32": 32, "u32": 32, "f32": 32, "f64": 64} {
		for _, width := range Widths() {
			s := Shape{Element: lane, Lanes: width / bits, LaneBits: bits}
			m[s.Name()] = s
		}
	}
	return m
}()

func Fixed(name string) (Shape, bool) { s, ok := shapes[name]; return s, ok }
func EachFixed(visit func(Shape)) {
	for _, s := range shapes {
		visit(s)
	}
}

func X86Variants() []string { return []string{"avx512f", "avx2"} }
