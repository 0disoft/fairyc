package mircodec

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func TestBoundaryReleaseWire(t *testing.T) {
	handle := hir.RawPointer(hir.TypeVoid, true)
	p := mir.Program{ForeignFunctions: []mir.ForeignFunction{
		{Symbol: 1, Name: "m::get", LinkName: "get", ABI: "C", Ownership: "v7:free_object:owned", ResultType: handle},
		{Symbol: 2, Name: "m::free_object", LinkName: "free_object", ABI: "C", Ownership: "consume,", ParameterTypes: []hir.Type{handle}, ResultType: hir.TypeVoid},
	}}
	data, err := Encode(p, 1<<20)
	if err != nil || !bytes.Contains(data, []byte(BoundaryMIRVersion)) {
		t.Fatal(err, string(data))
	}
	if _, err = Decode(data, 1<<20); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{
		bytes.Replace(data, []byte(BoundaryMIRVersion), []byte(MIRVersion), 1),
		bytes.Replace(data, []byte("v7:free_object:"), []byte("v7:wrong:"), 1),
		bytes.Replace(data, []byte("consume,"), []byte("borrow,"), 1),
	} {
		if _, err = Decode(bad, 1<<20); err == nil {
			t.Fatal("invalid release evidence accepted")
		}
	}
}
