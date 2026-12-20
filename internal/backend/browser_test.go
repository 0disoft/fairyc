package backend

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func TestBrowserLibraryDependencyPath(t *testing.T) {
	call := func(id hir.SymbolID) mir.Block {
		return mir.Block{Terminator: mir.Terminator{Kind: mir.TerminatorCall, Callee: id}}
	}
	for _, tc := range []struct {
		block mir.Block
		want  string
	}{
		{mir.Block{Terminator: mir.Terminator{Kind: mir.TerminatorCall, Callee: 4, ForeignABI: "C"}}, "extern fopen"},
		{mir.Block{Terminator: mir.Terminator{Kind: mir.TerminatorCall, Callee: 5, ForeignABI: "C"}}, "extern system"},
		{mir.Block{Terminator: mir.Terminator{Kind: mir.TerminatorCall, Callee: 6, ForeignABI: "C"}}, "extern pthread_create"},
		{mir.Block{Operations: []mir.Operation{{Kind: mir.OperationAssembly, Field: "x86_64"}}}, "native assembly x86_64"},
	} {
		p := mir.Program{Functions: []mir.Function{
			{Name: "entry", Symbol: 1, Blocks: []mir.Block{call(2)}},
			{Name: "helper", Symbol: 2, Blocks: []mir.Block{call(1), tc.block}},
			{Name: "safe", Symbol: 3},
		}, ForeignFunctions: []mir.ForeignFunction{{Symbol: 4, LinkName: "fopen"}, {Symbol: 5, LinkName: "system"}, {Symbol: 6, LinkName: "pthread_create"}}}
		if err := Check(p, C, target.Wasm32Emscripten, "safe"); err != nil {
			t.Fatal(err)
		}
		if err := Check(p, C, target.Wasm32Emscripten, "safe", "entry"); err == nil || !strings.Contains(err.Error(), "entry -> helper -> "+tc.want) {
			t.Fatal(err)
		}
	}
}
