package semantic_test

import (
	"strings"
	"testing"
)

func TestResourceFieldMoveThroughProjection(t *testing.T) {
	const prefix = `module main;
 resource Inner {i32 n; cleanup{}}
 resource Sub {Inner inner; cleanup{}}
 resource Outer {Sub sub; cleanup{}}
 fn void take(Inner value){}
 fn Sub make(){return Sub{.inner=Inner{.n=1}};}
 fn void test(Sub s,Outer o){`
	for _, path := range []string{"s.inner", "(s).inner", "o.sub.inner", "(o.sub).inner", "make().inner"} {
		text := prefix + "take(" + path + ");}"
		r := analyzeText(t, map[string]string{"main.fy": text})
		if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "E1103" || len(r.Diagnostics[0].Related) != 2 {
			t.Fatalf("%s: %+v %+v", path, r.Diagnostics, r.Unsupported)
		}
		start := strings.LastIndex(text, path)
		assertSpan(t, r.Diagnostics[0].Primary, "main.fy", start, start+len(path))
	}
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": prefix + "let n=(o.sub).inner.n;}"}))
}
