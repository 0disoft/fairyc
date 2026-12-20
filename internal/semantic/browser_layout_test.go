package semantic

import (
	"testing"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
	"github.com/0disoft/fairyc/internal/target"
)

func TestRawScalarBytesTargetWidth(t *testing.T) {
	for id, want := range map[target.ID]int64{target.Wasm32Emscripten: 4, target.X8664LinuxGNU: 8, "": 8} {
		c := &typeChecker{module: &moduleScope{file: File{Module: &ast.Module{TargetID: string(id)}}}}
		origin := c.shiftRawOrigin(rawOrigin{knownOffset: true, extent: 16}, hir.TypeUSize, &ast.Expression{Kind: syntax.KindLiteral, Text: "1"}, &ast.Expression{}, false)
		if !origin.knownOffset || origin.byteOffset != want {
			t.Fatal(id, origin)
		}
		if got := c.rawScalarBytes(hir.TypeUSize); got != want || c.rawScalarBytes(hir.TypeI64) != 8 {
			t.Fatal(id, got)
		}
	}
}
