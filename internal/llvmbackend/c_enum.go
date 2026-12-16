package llvmbackend

import (
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/target"
)

// All admitted native Linux triples are LP64. Keep the declared sign for
// extension attributes, including the target default for plain char.
func (g *generator) enumScalar(t hir.Type) hir.Type {
	switch g.enums[t].CBase {
	case "c.char":
		if g.Target == target.X8664LinuxGNU {
			return hir.TypeI8
		}
		return hir.TypeU8
	case "c.schar":
		return hir.TypeI8
	case "c.uchar":
		return hir.TypeU8
	case "c.short":
		return hir.TypeI16
	case "c.ushort":
		return hir.TypeU16
	case "c.int":
		return hir.TypeI32
	case "c.uint":
		return hir.TypeU32
	case "c.long", "c.ssize_t", "c.longlong":
		return hir.TypeI64
	case "c.ulong", "c.size_t", "c.ulonglong":
		return hir.TypeU64
	}
	return t
}
