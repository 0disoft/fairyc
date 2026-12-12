package interpreter

import (
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/source"
	"testing"

	"github.com/0disoft/fairyc/internal/mir"
)

func TestMemoryIntrinsicSlices(t *testing.T) {
	text := `module main;
 fn i32 main(){
 var u8[3] data=[0,0,0];
 let ref mut u8[] d=ref mut data;
 mem::fill(d,42);
 let n=mem::copy(d,b"AB");
 assert(n==2 && d[0]==65 && d[1]==66);
 return d[2] as i32;
 }`
	parsed, e := frontend.AnalyzeSyntax(source.NewFile("main.fy", []byte(text)), source.DefaultLimits())
	if e != nil || parsed.AST == nil || len(parsed.Tree.Diagnostics) != 0 {
		t.Fatalf("parse: %v", e)
	}
	result := semantic.Analyze([]semantic.File{{Path: "main.fy", Module: parsed.AST}})
	if len(result.Diagnostics) != 0 || len(result.Unsupported) != 0 {
		t.Fatalf("analyze: %+v %+v", result.Diagnostics, result.Unsupported)
	}
	program, e := mir.Lower(result.HIR)
	if e != nil {
		t.Fatal(e)
	}
	if errs := mir.Verify(program); len(errs) != 0 {
		t.Fatal(errs)
	}
	out, err := Execute(program, "main::main")
	if err != nil || out.Value != 42 {
		t.Fatalf("%+v %v", out, err)
	}
}
