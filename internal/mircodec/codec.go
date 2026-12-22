// Package mircodec owns the exact-version, compiler-private encoding of verified MIR programs.
package mircodec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

const (
	BoundaryMIRVersion  = "fairyc-mir-ownership/1"
	ParallelMIRVersion  = "fairyc-mir-parallel/3"
	HardwareMIRVersion  = "fairyc-mir-hardware/1"
	LayoutMIRVersion    = "fairyc-mir-layout/1"
	AssemblyMIRVersion  = "fairyc-mir-asm/1"
	SIMDMIRVersion      = "fairyc-mir-simd/1"
	VolatileMIRVersion  = "fairyc-mir-volatile/1"
	UnalignedMIRVersion = "fairyc-mir-unaligned/1"
	MemoryMIRVersion    = "fairyc-mir-memory/1"
	Schema              = "fairyc.mir-artifact/v0"
	MIRVersion          = "fairyc-mir/3"
	// ClosureMIRVersion admits copied closure records only in programs that
	// contain the feature. Ordinary programs retain their original wire bytes.
	ClosureMIRVersion           = "fairyc-mir-closure-values/2"
	RawAccessMIRVersion         = "fairyc-mir-raw-access/1"
	PointerArithmeticMIRVersion = "fairyc-mir-pointer-arithmetic/1"
	PointerCastMIRVersion       = "fairyc-mir-pointer-cast/1"
	PointerAddressMIRVersion    = "fairyc-mir-pointer-address/1"
)

var (
	ErrArtifactTooLarge = errors.New("MIR artifact exceeds the caller byte limit")
	ErrNonCanonical     = errors.New("MIR artifact is not canonically encoded")
)

type envelope struct {
	Schema     string      `json:"schema"`
	MIRVersion string      `json:"mirVersion"`
	Program    mir.Program `json:"program"`
}

func programMIRVersion(program mir.Program) string {
	for _, fn := range program.Functions {
		if fn.Execution != "" {
			return "fairyc-mir-execution/1"
		}
	}
	for _, f := range program.ForeignFunctions {
		if strings.HasPrefix(f.Ownership, "v7:") {
			return BoundaryMIRVersion
		}
	}
	for i := range program.Functions {
		if mir.HasParallel(&program.Functions[i]) {
			return ParallelMIRVersion
		}
	}
	for _, f := range program.Functions {
		if f.CPU != "" || hir.SIMDBytes(f.ResultType) == 32 {
			return HardwareMIRVersion
		}
		for _, p := range f.ParameterTypes {
			if hir.SIMDBytes(p) == 32 {
				return HardwareMIRVersion
			}
		}
		for _, b := range f.Blocks {
			for i := range b.Operations {
				op := &b.Operations[i]
				if op.Kind == mir.OperationMemory && (hir.HardwareOp(op.Operator) || op.Operator == "simd::mul" || hir.SIMDBytes(op.OwnerType) == 32) {
					return HardwareMIRVersion
				}
			}
		}
	}
	for _, s := range program.StructTypes {
		if s.Alignment != 0 || s.Packed {
			return LayoutMIRVersion
		}
	}
	assembly := false
	fixed := func(values []mir.Operand) bool {
		for _, v := range values {
			if v.Kind == mir.OperandStorageScalar {
				return true
			}
		}
		return false
	}
	simd, volatile, unaligned := false, false, false
	raw, arithmetic, address, cast, memory := false, false, false, false, false
	for _, fn := range program.Functions {
		for _, block := range fn.Blocks {
			end := block.Terminator
			if end.ReturnValue.Kind == mir.OperandStorageScalar || fixed(end.Arguments) || fixed(end.SwitchOperands) {
				return LayoutMIRVersion
			}
			for i := range block.Operations {
				if fixed(block.Operations[i].Operands) {
					return LayoutMIRVersion
				}
				kind := block.Operations[i].Kind
				switch kind {
				case mir.OperationPointerOffset, mir.OperationPointerByteOffset, mir.OperationPointerDistance:
					arithmetic = true
				case mir.OperationPointerToAddress, mir.OperationAddressToPointer, mir.OperationPointerWithAddress:
					address = true
				case mir.OperationPointerCast:
					cast = true
				case mir.OperationAssembly:
					assembly = true
				case mir.OperationMemory:
					if _, ok := hir.Endian(block.Operations[i].Operator); ok {
						unaligned = true
					}
					if hir.IsSIMD(block.Operations[i].OwnerType) {
						simd = true
					}
					switch block.Operations[i].Operator {
					case "read_unaligned", "write_unaligned", "byte_swap":
						unaligned = true
					case "volatile_read", "volatile_write", "compiler_barrier":
						volatile = true
					}
					memory = true
				case mir.OperationRawLoad, mir.OperationRawStore:
					raw = true
				}
			}
		}
	}
	if assembly {
		return AssemblyMIRVersion
	}
	if simd {
		return SIMDMIRVersion
	}
	if volatile {
		return VolatileMIRVersion
	}
	if unaligned {
		return UnalignedMIRVersion
	}
	if memory {
		return MemoryMIRVersion
	}
	if cast {
		return PointerCastMIRVersion
	}
	if address {
		return PointerAddressMIRVersion
	}
	if arithmetic {
		return PointerArithmeticMIRVersion
	}
	if raw {
		return RawAccessMIRVersion
	}
	if mir.HasCopiedClosureValues(program) {
		return ClosureMIRVersion
	}
	return MIRVersion
}

// Encode verifies program and returns its deterministic exact-version JSON bytes. The caller must
// supply a positive byte limit; Stage 0 deliberately has no guessed universal artifact budget.
func Encode(program mir.Program, maxBytes uint64) ([]byte, error) {
	return encode(program, maxBytes, Schema, mir.Verify)
}

func encode(program mir.Program, maxBytes uint64, schema string, verify func(mir.Program) []mir.VerificationError) ([]byte, error) {
	if maxBytes == 0 {
		return nil, fmt.Errorf("MIR artifact byte limit must be positive")
	}
	if failures := verify(program); len(failures) != 0 {
		return nil, fmt.Errorf("verify MIR before encoding: %w", failures[0])
	}
	encoded, err := json.Marshal(envelope{Schema: schema, MIRVersion: programMIRVersion(program), Program: program})
	if err != nil {
		return nil, fmt.Errorf("encode MIR artifact: %w", err)
	}
	if uint64(len(encoded)) > maxBytes {
		return nil, ErrArtifactTooLarge
	}
	return encoded, nil
}

// Decode accepts only one canonical exact-version envelope, enforces the caller's byte limit, and
// reruns the MIR verifier before returning executable compiler state.
func Decode(encoded []byte, maxBytes uint64) (mir.Program, error) {
	return decode(encoded, maxBytes, Schema, mir.Verify)
}

func decode(encoded []byte, maxBytes uint64, schema string, verify func(mir.Program) []mir.VerificationError) (mir.Program, error) {
	if maxBytes == 0 {
		return mir.Program{}, fmt.Errorf("MIR artifact byte limit must be positive")
	}
	if len(encoded) == 0 {
		return mir.Program{}, fmt.Errorf("MIR artifact is empty")
	}
	if uint64(len(encoded)) > maxBytes {
		return mir.Program{}, ErrArtifactTooLarge
	}

	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	var artifact envelope
	if err := decoder.Decode(&artifact); err != nil {
		return mir.Program{}, fmt.Errorf("decode MIR artifact: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return mir.Program{}, fmt.Errorf("decode MIR artifact: trailing JSON value")
		}
		return mir.Program{}, fmt.Errorf("decode MIR artifact trailing data: %w", err)
	}
	if artifact.Schema != schema {
		return mir.Program{}, fmt.Errorf("MIR artifact schema %q is incompatible with %q", artifact.Schema, schema)
	}
	if expected := programMIRVersion(artifact.Program); artifact.MIRVersion != expected {
		return mir.Program{}, fmt.Errorf("MIR artifact version %q is incompatible with %q", artifact.MIRVersion, expected)
	}
	if failures := verify(artifact.Program); len(failures) != 0 {
		return mir.Program{}, fmt.Errorf("verify decoded MIR artifact: %w", failures[0])
	}
	canonical, err := encode(artifact.Program, maxBytes, schema, verify)
	if err != nil {
		return mir.Program{}, err
	}
	if !bytes.Equal(encoded, canonical) {
		return mir.Program{}, ErrNonCanonical
	}
	return artifact.Program, nil
}
