package cdriver

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

// MachineInfo describes the emitted listing, before linking. Register names
// are explicit operands, not live ranges. Spill annotations are optional.
type MachineInfo struct {
	Assembly                string
	Instructions            int
	Registers               []string
	MaxVectorRegisterBits   *int
	SpillLoads, SpillStores *int
	vectors                 []string
}

var x86Reg = regexp.MustCompile(`%([a-z][a-z0-9]*)\b`)
var armReg = regexp.MustCompile(`\b(?:sp|[wx]zr|[wxvqdszp](?:[12]?[0-9]|3[01]))\b`)
var rvReg = regexp.MustCompile(`\b(?:zero|ra|sp|gp|tp|fp|[xfv](?:[12]?[0-9]|3[01])|f?(?:a[0-7]|t[0-6]|s(?:[0-9]|1[01]))|ft(?:[789]|1[01]))\b`)

func machineListings(asm string, sizes map[string]uint64, id target.ID) map[string]*MachineInfo {
	result := map[string]*MachineInfo{}
	rv := id == target.RISCV64LinuxGNU || id == target.RISCV64NoneELF
	var current string
	var body strings.Builder
	var regs map[string]bool
	for raw := range strings.SplitSeq(asm, "\n") {
		sep := "#"
		if id == target.AArch64LinuxGNU {
			sep = "//"
		}
		code, note, _ := strings.Cut(raw, sep)
		code = strings.TrimSpace(code)
		if label, ok := strings.CutSuffix(code, ":"); ok && sizes[label] > 0 {
			current = label
			body.Reset()
			regs = map[string]bool{}
			result[label] = &MachineInfo{Registers: []string{}}
		}
		if current == "" {
			continue
		}
		info := result[current]
		body.WriteString(raw)
		body.WriteByte('\n')
		if fields := strings.Fields(code); len(fields) >= 2 && fields[0] == ".size" && strings.TrimSuffix(fields[1], ",") == current {
			info.Assembly = body.String()
			slices.Sort(info.Registers)
			current = ""
			continue
		}
		if code == "" || strings.HasPrefix(code, ".") || strings.HasSuffix(code, ":") {
			continue
		}
		fields := strings.Fields(code)
		info.Instructions++
		mnemonic := fields[0]
		switch {
		case strings.HasSuffix(strings.TrimSpace(note), " Reload"):
			info.SpillLoads = incrementAnnotation(info.SpillLoads)
		case strings.HasSuffix(strings.TrimSpace(note), " Spill"):
			info.SpillStores = incrementAnnotation(info.SpillStores)
		}
		operands := code[len(mnemonic):]
		pattern := x86Reg
		if id == target.AArch64LinuxGNU {
			pattern = armReg
		}
		if rv {
			pattern = rvReg
		}
		vector := rv && strings.HasPrefix(mnemonic, "v")
		for _, name := range pattern.FindAllString(operands, -1) {
			name = strings.TrimPrefix(name, "%")
			if !regs[name] {
				regs[name] = true
				info.Registers = append(info.Registers, name)
			}
			if !rv {
				width := 0
				switch {
				case id == target.AArch64LinuxGNU && (name[0] == 'v' || name[0] == 'q'):
					width = 128
				case id == target.AArch64LinuxGNU && name[0] == 'z':
					vector = true
				case strings.HasPrefix(name, "xmm"):
					width = 128
				case strings.HasPrefix(name, "ymm"):
					width = 256
				case strings.HasPrefix(name, "zmm"):
					width = 512
				}
				if width > 0 {
					vector = true
					if info.MaxVectorRegisterBits == nil || width > *info.MaxVectorRegisterBits {
						info.MaxVectorRegisterBits = &width
					}
				}
			}
		}
		if vector {
			info.vectors = append(info.vectors, mnemonic)
		}
	}
	// Do not attribute a truncated listing to a function.
	if current != "" {
		delete(result, current)
	}
	return result
}

func incrementAnnotation(n *int) *int {
	if n == nil {
		n = new(int)
	}
	*n++
	return n
}

type VectorRemark struct {
	Kind    string `json:"kind"`
	Pass    string `json:"pass"`
	Name    string `json:"name"`
	Message string `json:"message,omitempty"`
}

// Clang emits a YAML stream. Only consume the single-line scalar fields
// from known passes, preserving event names when a message is unavailable.
func remarkValue(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	if strings.HasPrefix(s, "\"") {
		if v, err := strconv.Unquote(s); err == nil {
			return v
		}
	}
	return s
}

func optimizationRecords(data string, names map[string]string) (map[string][]string, map[string][]string, map[string][]VectorRemark) {
	inline := map[string][]string{}
	passed := map[string][]string{}
	details := map[string][]VectorRemark{}
	for record := range strings.SplitSeq(data, "--- !") {
		kind, rest, ok := strings.Cut(record, "\n")
		kind = strings.TrimSpace(kind)
		if !ok || (kind != "Passed" && kind != "Missed" && kind != "Analysis") {
			continue
		}
		var r VectorRemark
		var caller, callee string
		var message strings.Builder
		r.Kind = kind
		for line := range strings.SplitSeq(rest, "\n") {
			key, v, ok := strings.Cut(strings.TrimSpace(line), ":")
			if !ok {
				continue
			}
			switch key {
			case "Pass":
				r.Pass = remarkValue(v)
			case "Name":
				r.Name = remarkValue(v)
			case "Function":
				caller = remarkValue(v)
			case "- Callee":
				callee = remarkValue(v)
			default:
				if strings.HasPrefix(key, "- ") && key != "- DebugLoc" {
					message.WriteString(remarkValue(v))
				}
			}
		}
		if names[caller] == "" || r.Name == "" {
			continue
		}
		if r.Pass == "loop-vectorize" || r.Pass == "slp-vectorizer" {
			r.Message = message.String()
			details[caller] = append(details[caller], r)
			if kind == "Passed" {
				passed[caller] = append(passed[caller], r.Pass+":"+r.Name)
			}
		}
		if kind == "Passed" && r.Pass == "inline" && r.Name == "Inlined" && names[callee] != "" {
			inline[caller] = append(inline[caller], names[callee])
		}
	}
	return inline, passed, details
}
