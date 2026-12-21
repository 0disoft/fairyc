package cbackend

import (
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func TestV316EngineImports(t *testing.T) {
	for _, f := range []mir.ForeignFunction{
		{LinkName: "bc5_stopped", ResultType: hir.TypeU32},
		{LinkName: "bc5_expired", ResultType: hir.TypeU32, ParameterTypes: []hir.Type{hir.TypeI64}},
		{LinkName: "bc5_lane16", ResultType: hir.TypeI64, ParameterTypes: []hir.Type{hir.RawPointer(hir.TypeU8, false), hir.TypeUSize, hir.TypeUSize, hir.TypeUSize}},
		{LinkName: "fy_std_text_scan_utf8_v0", ResultType: hir.TypeU32, ParameterTypes: []hir.Type{hir.RawPointer(hir.TypeU8, false), hir.TypeUSize, hir.RawPointer(hir.TypeUSize, true)}},
	} {
		f.ABI = "C"
		if !engineImport(f) {
			t.Fatal(f.LinkName)
		}
		bad := f
		bad.ABI = "other"
		if engineImport(bad) {
			t.Fatal("accepted wrong ABI", f.LinkName)
		}
		bad = f
		bad.ParameterTypes = append(bad.ParameterTypes, hir.TypeU32)
		if engineImport(bad) {
			t.Fatal("accepted wrong arity", f.LinkName)
		}
		f.LinkName = "host_io"
		if engineImport(f) {
			t.Fatal("accepted arbitrary import")
		}
	}
}
