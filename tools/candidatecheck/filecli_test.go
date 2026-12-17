package main

import "testing"

func TestFileDiagnostics(t *testing.T) {
	src := "a\r\n한글\rb\nc"
	f := decode([]byte("{\"diagnostics\":[{\"Code\":\"E0101\",\"Primary\":{\"StartByte\":3,\"EndByte\":9}}]}"))
	m := M{"exit": 2, "stdout": "", "stderr": "a.fy:2:1: error: unresolved name (bytes 3..9)\n"}
	checkSemantic(f, m, "hir", "a.fy", src, "")
	rejects(t, func() { checkSemantic(f, m, "hir", "b.fy", src, "") })
	m["stderr"] = "a.fy:2:1: error: unresolved name (bytes 3..6)\n"
	rejects(t, func() { checkSemantic(f, m, "hir", "a.fy", src, "") })
	if l, c := where(src, 12); l != 4 || c != 1 {
		t.Fatal(l, c)
	}
}
func TestFileBindings(t *testing.T) {
	f := decode([]byte("{\"symbols\":[{\"kind\":\"function\",\"start\":0,\"end\":1}],\"resolutions\":[{\"start\":2,\"end\":3,\"targetStart\":0,\"targetEnd\":1,\"targetKind\":\"function\"}]}"))
	out := "record\tid\tkind\tstart\tend\tscope\towner\ttarget\nsymbol\t1\tfunction\t0\t1\t0\t0\t0\nreference\t2\tname\t2\t3\t0\t0\t1\n"
	if checkBindings(out, "x x", f) != 1 {
		t.Fatal("reference")
	}
	rejects(t, func() { checkBindings(out, "x y", f) })
}
