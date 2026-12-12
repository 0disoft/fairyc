package hir

import "testing"

func TestOwnershipWireRoundTrip(t *testing.T) {
	ptr := RawPointer(TypeVoid, true)
	out := RawPointer(ptr, true)
	for _, tc := range []struct {
		wire   string
		params []Type
		result Type
		ok     bool
	}{
		{"", nil, TypeI32, true}, {"", []Type{ptr}, TypeVoid, false},
		{"unchecked", []Type{ptr}, TypeVoid, true}, {"unchecked", nil, TypeI32, false},
		{"borrow,retain,", []Type{ptr, ptr}, TypeVoid, true}, {"consume,", []Type{ptr}, TypeVoid, true},
		{"consume_success,", []Type{ptr}, TypeI32, true}, {"consume_success,", []Type{ptr}, TypeVoid, false},
		{"out_owned,", []Type{out}, TypeVoid, true}, {"out_owned_success,", []Type{out}, TypeI32, true},
		{"out_owned,", []Type{ptr}, TypeI32, false}, {"owned", nil, ptr, true}, {"borrow", nil, ptr, true},
		{"borrow,,", []Type{ptr}, TypeI32, false}, {"bad,", []Type{ptr}, TypeI32, false},
	} {
		c, ok := DecodeOwnership(tc.wire, tc.params, tc.result)
		if ok != tc.ok || ok && c.Encode() != tc.wire {
			t.Errorf("%q -> %+v, valid %t", tc.wire, c, ok)
		}
	}
}
