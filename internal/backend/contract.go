// Package backend describes target and operation requirements of verified MIR.
// Backend-specific type and ABI checks follow this shared preflight.
package backend

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type Kind string

const (
	C           Kind = "c"
	Native      Kind = "native"
	Interpreter Kind = "interpreter"
)

func Supports(k Kind, id target.ID) bool {
	switch k {
	case Native:
		_, ok := target.LinuxProfile(id)
		return ok || target.Freestanding(id)
	case C:
		return target.Operations(id, target.Host{}).EmitC
	case Interpreter:
		return id == target.X8664LinuxGNU || id == target.RISCV64LinuxGNU
	}
	return false
}

type Blocker struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Offset int    `json:"startByte"`
}
type Incompatible struct {
	Message string
	Items   []Blocker
}

func (e *Incompatible) Error() string { return e.Message }

// Check reports each incompatible feature once per function, in stable order.
func Check(p mir.Program, k Kind, id target.ID, libraryRoots ...string) error {
	if len(libraryRoots) > 0 {
		if id != target.Wasm32Emscripten || k != C {
			return fmt.Errorf("unsupported library preflight for %s", id)
		}
		return CheckBrowserLibrary(p, libraryRoots, nil)
	}
	if !Supports(k, id) {
		return fmt.Errorf("unsupported backend %q for %s", k, id)
	}
	issues := map[string]Blocker{}
	add := func(name, reason string, at hir.Span) {
		key := name
		if reason != "" {
			key += ": " + reason
		}
		if _, ok := issues[key]; !ok {
			issues[key] = Blocker{name, reason, at.Source, at.StartByte}
		}
	}
	allowParallel := Policy(k, id, Parallel).Available()
	allowAtomic := Policy(k, id, Atomic).Available()
	if k == Native && id == target.RISCV64NoneELF {
		for _, r := range p.ResourceTypes {
			if len(r.Fields) != 1 || r.Fields[0].Type != hir.TypeUSize || len(r.DropEffects) != 0 {
				add("resource "+r.Type.String(), "board handles require one usize and no hosted drop effects", r.Span)
			}
		}
	}
	if !Policy(k, id, Resources).Available() {
		for _, r := range p.ResourceTypes {
			add("resource "+r.Type.String(), "", r.Span)
		}
	}
	if !Policy(k, id, Enums).Available() {
		for _, e := range p.EnumTypes {
			add("enum "+e.Name, "", e.Span)
		}
	}
	if k == Native {
		for _, s := range p.StructTypes {
			private := !s.ReprC && len(s.Fields) > 0
			if !s.ReprC && !private || s.ReprC && (s.Alignment != 0 || s.Packed) {
				add(s.Name, "native records require @layout(C)", s.Span)
			}
		}
	}
	if target.Freestanding(id) {
		for _, f := range p.ForeignFunctions {
			if reason := boardABI(f); reason != "" {
				add("extern "+f.Name, reason, f.Span)
			}
		}
	} else if !Policy(k, id, Foreign).Available() {
		for _, f := range p.ForeignFunctions {
			add("extern "+f.Name, "", f.Span)
		}
	}
	for i := range p.Functions {
		f := &p.Functions[i]
		at := f.Span
		report := func(detail string) { add(f.Name, detail, at) }
		if k == Native {
			if target.Freestanding(id) && len(f.Effects) != 0 {
				report("freestanding code cannot use hosted effects")
			}
			if f.CPU != "" && (target.Freestanding(id) || !hardware.Specializable(f.CPU)) {
				report("CPU specialization " + f.CPU)
			}
			if f.ClosureTarget {
				report("closure")
			}
		}
		if mir.HasParallel(f) && !allowParallel {
			report("parallel scope")
		}
		for _, b := range f.Blocks {
			at = b.Terminator.Span
			if k == Native && b.Terminator.Kind == mir.TerminatorSwitch {
				switch b.Terminator.SwitchKind {
				case "result", "option", "enum":
					if !Policy(k, id, Enums).Available() {
						report("switch " + b.Terminator.SwitchKind)
					}
				case "bool", "assert", "checked-view-index", "checked-view-slice", "checked-array-index", "checked-shift", "checked-unary", "checked-division", "checked-arithmetic":
				default:
					report("switch " + b.Terminator.SwitchKind)
				}
			}
			for j := range b.Operations {
				o := &b.Operations[j]
				at = o.Span
				switch o.Kind {
				case mir.OperationAssembly:
					if k == Interpreter || !(id == target.AArch64LinuxGNU && o.Field == "aarch64" || target.SysVAMD64(id) && o.Field == "x86_64" || (id == target.RISCV64LinuxGNU || id == target.RISCV64NoneELF) && o.Field == "riscv64") {
						report("inline assembly " + o.Field)
					}
					if k == Native && (o.Operator == "load" || o.Operator == "store") {
						report("assembly memory operand")
					}
				case mir.OperationMemory:
					if _, ok := hir.Endian(o.Operator); ok {
						continue
					}
					if _, ok := hir.VectorOperation(o.Operator); ok && hir.IsSIMD(o.OwnerType) {
						plan := VectorPolicy(k, id, o.Operator, o.OwnerType)
						if plan.Path == "unsupported" || plan.Path == "guarded-only" && f.CPU != "fma" {
							report(o.Operator)
						}
						continue
					}
					if (strings.HasPrefix(o.Operator, "atomic::") || strings.HasPrefix(o.Operator, "atomic_local::")) && !allowAtomic {
						report(o.Operator)
						continue
					}
					if k == Native {
						if strings.HasPrefix(o.Operator, "atomic::") || strings.HasPrefix(o.Operator, "atomic_local::") {
							continue
						}
						if _, query := hardware.Query(o.Operator); query || o.Operator == "simd::add_sat_bytes" || o.Operator == "simd::lanes_u8" || o.Operator == "simd::add_sat_even_u8" || o.Operator == "simd::add_sat_u8" || o.Operator == "simd::scale_f32" {
							if target.Freestanding(id) {
								report(o.Operator)
							}
							continue
						}
						switch o.Operator {
						case "read_unaligned", "write_unaligned", "volatile_read", "volatile_write", "byte_swap", "compiler_barrier":
						case "bits::trailing_zeros", "bits::leading_zeros", "bits::count_ones":
						case "mem_copy", "mem_move", "mem_set", "mem_zero", "mem_compare":
						case "mem::fill", "mem::copy":
							if target.Freestanding(id) {
								report(o.Operator)
							}
						default:

							report(o.Operator)
						}
					}
					if k == Interpreter {
						if strings.HasPrefix(o.Operator, "atomic_local::") {
							report(o.Operator)
							continue
						}
						if _, _, safe := hir.TypedMemorySignature(o.Operator, o.OwnerType); !safe {
							report(o.Operator)
						}
					}
				case mir.OperationStrFromRawParts, mir.OperationByteSliceFromRawParts, mir.OperationMutByteSliceFromRawParts, mir.OperationStrDataAddress, mir.OperationByteSliceDataAddress, mir.OperationScalarCast:
				case mir.OperationCCallback:
					if k != C {
						report(o.Kind.String())
					}
				case mir.OperationRawBorrowPointer, mir.OperationRawLoad, mir.OperationRawStore, mir.OperationRawAddress, mir.OperationPointerCast, mir.OperationPointerOffset, mir.OperationPointerDistance, mir.OperationPointerByteOffset, mir.OperationPointerToAddress, mir.OperationAddressToPointer, mir.OperationPointerWithAddress:
					if k == Interpreter {
						report(o.Kind.String())
					}
				case mir.OperationResourceConstruct, mir.OperationMove, mir.OperationDrop, mir.OperationBurn, mir.OperationDropFlagInit, mir.OperationDropFlagClear, mir.OperationFieldStore, mir.OperationFieldBorrow, mir.OperationSharedReborrow, mir.OperationDerefStore:
				case mir.OperationResultSwitch, mir.OperationResultConstruct, mir.OperationResultPayload, mir.OperationOptionConstruct, mir.OperationOptionPayload, mir.OperationEnumConstruct, mir.OperationEnumPayload:
					if k == Native && !Policy(k, id, Enums).Available() {
						report(o.Kind.String())
					}
				case mir.OperationStorageBorrow, mir.OperationStorageBorrowMut:
					if elem, view := hir.IndexedViewElement(o.Type); k == Native && (!view || !hir.NativeStorageLane(elem)) {
						report(o.Kind.String())
					}
				case mir.OperationArrayBorrowView, mir.OperationViewLength, mir.OperationViewEmpty, mir.OperationViewIndex, mir.OperationViewIndexCheck, mir.OperationViewSlice, mir.OperationViewSliceCheck, mir.OperationViewIndexStore, mir.OperationViewElementBorrow:
				case mir.OperationArrayConstruct, mir.OperationArrayIndex, mir.OperationArrayIndexStore, mir.OperationArrayLength, mir.OperationArrayIndexCheck, mir.OperationUse, mir.OperationArithmeticCheck, mir.OperationCheckedDivision, mir.OperationAssign, mir.OperationInitialize, mir.OperationUnary, mir.OperationBinary, mir.OperationFieldRead, mir.OperationStructConstruct:
				default:
					if k == Native {
						report(o.Kind.String())
					}
				}
			}
		}
	}
	if len(issues) == 0 {
		return nil
	}
	keys := slices.Sorted(maps.Keys(issues))
	e := &Incompatible{Message: fmt.Sprintf("%s on %s does not support:\n  %s", k, id, strings.Join(keys, "\n  "))}
	for _, key := range keys {
		e.Items = append(e.Items, issues[key])
	}
	return e
}

var boardSymbol = regexp.MustCompile("^board_[A-Za-z0-9_]+$")

func boardABI(f mir.ForeignFunction) string {
	if f.ABI != "C" || !boardSymbol.MatchString(f.LinkName) {
		return "freestanding extern requires a board_ C symbol"
	}
	scalar := func(t hir.Type) bool {
		return t == hir.TypeI32 || t == hir.TypeU32 || t == hir.TypeI64 || t == hir.TypeUSize
	}
	if f.ResultType != hir.TypeVoid && !scalar(f.ResultType) {
		return "freestanding extern requires a scalar or void result"
	}
	contract, ok := hir.DecodeOwnership(f.Ownership, f.ParameterTypes, f.ResultType)
	if !ok || contract.Unchecked {
		return "freestanding extern requires checked ownership"
	}
	for i, param := range f.ParameterTypes {
		if scalar(param) {
			continue
		}
		elem, _, ptr := hir.RawPointerElement(param)
		if !ptr || (!scalar(elem) && elem != hir.TypeU8) || len(contract.Slots) <= i || contract.Slots[i] != hir.Borrow {
			return "freestanding extern accepts only scalar or borrowed scalar pointer parameters"
		}
	}
	return ""
}
