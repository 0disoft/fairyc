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

func TestResourceFlowEnumArmCount(t *testing.T) {
	const prefix = `module main;
 resource R {cleanup{}}
 fn void take(R value){}
 enum One {Only;}
 enum Three {A;B;C;}
 fn void test(One one,Three three,R r){`
	for _, tc := range []struct{ body, code string }{
		{"switch(one){case .Only:{take(r);}};take(r);", "E1101"},
		{"switch(three){case .A:{}case .B:{}case .C:{take(r);take(r);}};", "E1101"},
		{"switch(three){case .A:{take(r);}case .B:{}case .C:{}};", "E1104"},
		{"switch(three){case .A:{take(r);return;}case .B:{}case .C:{}};take(r);", ""},
		{"switch(three){case .A:{take(r);}case .B:{take(r);}case .C:{take(r);}};take(r);", "E1101"},
	} {
		r := analyzeText(t, map[string]string{"main.fy": prefix + tc.body + "}"})
		if tc.code == "" {
			assertCleanTypeResult(t, r)
		} else if !hasDiagnosticCode(r, tc.code) {
			t.Fatalf("%s: %+v %+v", tc.body, r.Diagnostics, r.Unsupported)
		}
	}
}

func TestResourceFlowRawPointerPattern(t *testing.T) {
	const prefix = `module main;
 @ffi_consume(p) unsafe extern C fn void release(ptr mut void p);
 enum Msg {Ready; Data {ptr mut void first; ptr mut void second;};}
 fn void test(Option<ptr mut void> opt,Result<ptr mut void,i32> res,Msg msg){`
	for _, body := range []string{
		"switch(opt){case .some(h):{unsafe{release(h);release(h);};}case .none:{}};",
		"switch(res){case .ok(h):{unsafe{release(h);release(h);};}case .err(n):{}};",
		"switch(msg){case .Ready:{}case .Data{.first=x,.second=h}:{unsafe{release(x);release(h);release(h);};}};",
	} {
		text := prefix + body + "}"
		if !strings.Contains(body, "switch(res)") {
			text = strings.Replace(text, "res,Msg msg){", "res,Msg msg){discard res;", 1)
		}
		r := analyzeText(t, map[string]string{"main.fy": text})
		if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "E1101" || len(r.Diagnostics[0].Related) != 2 {
			t.Fatalf("%s: %+v %+v", body, r.Diagnostics, r.Unsupported)
		}
		start := strings.LastIndex(text, "release(h)") + len("release(")
		assertSpan(t, r.Diagnostics[0].Primary, "main.fy", start, start+1)
		valid := strings.Replace(text, "release(h);release(h);", "release(h);", 1)
		assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": valid}))
	}
}
