package hir

import "strings"

// EndianRead describes a closed set of byte-view operations. Legacy u32
// reads report the original offset. New reads report a fixed-width reason.
type EndianRead struct {
	Width  int
	Big    bool
	Signed bool
	Value  Type
}

const (
	ReadOffset = 1
	ReadShort  = 2
)

func (r EndianRead) OffsetError() bool { return r.Width == 4 && !r.Signed }

func Endian(name string) (EndianRead, bool) {
	var r EndianRead
	switch name {
	case "bytes::read_u16_le", "bytes::read_u16_be":
		r.Width, r.Value = 2, TypeU32
	case "bytes::read_u32_le", "bytes::read_u32_be":
		r.Width, r.Value = 4, TypeU32
	case "bytes::read_u64_le", "bytes::read_u64_be":
		r.Width, r.Value = 8, TypeU64
	case "bytes::read_i16_le", "bytes::read_i16_be":
		r.Width, r.Value, r.Signed = 2, TypeI64, true
	case "bytes::read_i32_le", "bytes::read_i32_be":
		r.Width, r.Value, r.Signed = 4, TypeI64, true
	case "bytes::read_i64_le", "bytes::read_i64_be":
		r.Width, r.Value, r.Signed = 8, TypeI64, true
	default:
		return r, false
	}
	r.Big = strings.HasSuffix(name, "_be")
	return r, true
}
