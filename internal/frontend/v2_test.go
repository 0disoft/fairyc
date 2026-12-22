package frontend

import (
	"bytes"
	"testing"

	"github.com/0disoft/fairyc/internal/source"
)

func TestV2LosslessEditor(t *testing.T) {
	input := []byte(`use std.io
// Keep the old syntax inside comments: module A;
export head(items: view []i32) -> view i32 from items {
    return view items[0]
}
change(p: *i32, x: i32) {
    unsafe {
        *p = x
    }
}
id[T](x: T) -> T {
    return x
}
main() -> i32 {
    var n := id@[i32](0)
    for i in 0..10 {
        n += 1
    }
    return n
}
`)
	file := source.NewFile("nested/demo.fy", input)
	result, snapshot, err := AnalyzeEditorSyntax(file, source.DefaultLimits(), nil)
	if err != nil || result.AST == nil || snapshot == nil {
		t.Fatalf("%v %+v", err, result.Tree.Diagnostics)
	}
	a := result.AST
	if !a.V2 || a.Path != "nested::demo" || a.Imports[0].Alias != "io" || !a.Functions[0].Public || a.Functions[1].Unsafe || a.Functions[1].Public {
		t.Fatalf("unexpected module %+v", a)
	}
	if data, ok := result.Tree.Reconstruct(); !ok || !bytes.Equal(data, input) {
		t.Fatal("lost bytes")
	}
	span := a.Functions[0].NameSpan
	if string(input[span.StartByte:span.EndByte]) != "head" {
		t.Fatal("name span drift")
	}
	file.Bytes = bytes.Replace(input, []byte("return n"), []byte("return n;"), 1)
	bad, _, err := AnalyzeEditorSyntax(file, source.DefaultLimits(), snapshot)
	if err != nil || bad.AST != nil || bad.Tree.ErrorFree() {
		t.Fatal("accepted mixed grammar after edit")
	}
}

func TestV2RejectsMixedSource(t *testing.T) {
	for _, src := range []string{
		"use std.io as simd\nmain() {}",
		"main() { let n = 2 }",
		"main() { return 1; }",
		"main() { a := f()? }",
		"main() { fail 1 }",
		"main() { var x := 1 x += 1 }",
		"main() { data := ref mut x }",
		"main() { a := 1\n b := a::x }",
		"main() { x := [1,2] \n for i in x {",
	} {
		result, err := AnalyzeSyntax(source.NewFile("main.fy", []byte(src)), source.DefaultLimits())
		if err != nil || result.AST != nil || result.Tree.ErrorFree() {
			t.Fatalf("accepted %s: %v", src, err)
		}
	}
}

func TestV2MigrationGuards(t *testing.T) {
	input := []byte("module main;\n// preserve this\nfn i32 main() {\n    let i32 n = 1;\n    return n;\n}\n")
	out, err := MigrateV2(source.NewFile("main.fy", input))
	if err != nil || !bytes.Contains(out, []byte("// preserve this\nmain() -> i32")) || !bytes.Contains(out, []byte("n: i32 = 1")) {
		t.Fatalf("%s: %v", out, err)
	}
	for _, src := range []string{
		"module main; fn i32 main() { return f()?; }",
		"module main; fn /* retained */ i32 main() { return 1; }",
		"module other; fn i32 main() { return 1; }",
	} {
		if _, err := MigrateV2(source.NewFile("main.fy", []byte(src))); err == nil {
			t.Fatalf("accepted unsafe rewrite: %s", src)
		}
	}
}

func TestV2EntryStatus(t *testing.T) {
	for _, text := range []string{"main() {}", "main() { return }"} {
		result, err := AnalyzeSyntax(source.NewFile("main.fy", []byte(text)), source.DefaultLimits())
		if err != nil || result.AST == nil {
			t.Fatalf("parse %q: %v", text, err)
		}
		fn := result.AST.Functions[0]
		if fn.ResultType.Path != "i32" || len(fn.Body.Statements) != 1 || fn.Body.Statements[0].Expression.Text != "0" {
			t.Fatal("missing entry exit code")
		}
	}
	result, err := AnalyzeSyntax(source.NewFile("other.fy", []byte("main() {}")), source.DefaultLimits())
	if err != nil || result.AST == nil || result.AST.Functions[0].ResultType.Path != "void" {
		t.Fatal("non-entry function changed")
	}
}

func TestV29MigrateForeignAndRepeat(t *testing.T) {
	input := []byte("module main;\n@ffi_borrow(value)\nunsafe extern C fn i32 do_work(ptr mut i32 value);\nfn i32 main() {\n var i32[4] values = [0;4];\n return values[0];\n}\n")
	got, err := MigrateV2(source.NewFile("main.fy", input))
	if err != nil || !bytes.Contains(got, []byte("@ffi_borrow(value)\nextern C do_work(value: *i32) -> i32")) || !bytes.Contains(got, []byte("[0 repeat 4]")) {
		t.Fatal(string(got), err)
	}
}

func TestV211Migration(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"fn T identity<T>(T x) { return x; }\nfn i32 main(){return identity<i32>(42);}", "identity@[i32](42)"},
		{"fn Result<i32, i32> read() { let i32 x = load()?; return .ok(x); }", "try load()"},
		{"fn void run(){ for (var usize i = 0; i < 10; i += 1) { assert(i < 10); } }", "for i in 0..10"},
		{"fn void run(ref u8[] data){for (let u8 item in data) {assert(item == 0);} }", "for item in data"},
	} {
		result, err := MigrateV2(source.NewFile("main.fy", []byte("module main;\n"+tc.before+"\n")))
		if err != nil || !bytes.Contains(result, []byte(tc.after)) {
			t.Errorf("%s: %v %s", tc.after, err, result)
		}
	}
}

func TestV2MappedControls(t *testing.T) {
	input := []byte("module main;\nfn Result<i32,i32> demo(){\nvar i32 n=0;\nwhile(n<5){n=1+read()?;discard read()?;}\nif((n>0)&&(n<4)){notify(n);}\nreturn .ok(n);\n}\n")
	var lines []int
	out, err := MigrateV2Mapped(source.NewFile("main.fy", input), nil, &lines)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"for(n<5)", "1+try read()", "discard try read()", "discard notify(n)"} {
		if !bytes.Contains(out, []byte(s)) {
			t.Fatal(string(out))
		}
	}
	for i, line := range bytes.Split(out, []byte("\n")) {
		if bytes.Contains(line, []byte("notify")) && lines[i] != 5 {
			t.Fatal(lines)
		}
	}
}

func TestMigrateLocalPrefixNames(t *testing.T) {
	const src = `module main;
fn i32 main(){
 let bool local_edit=false;
 let bool edit=true;
 // edit stays in prose
 let key=b"edit";
 if(edit && !local_edit){return 0;}
 return 1;
}`
	data, err := MigrateV2(source.NewFile("main.fy", []byte(src)))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"local_edit_: bool=true", "if(local_edit_ && !local_edit)", `b"edit"`, "// edit stays in prose"} {
		if !bytes.Contains(data, []byte(part)) {
			t.Fatalf("missing %q in %s", part, data)
		}
	}
}
