package semantic_test

import (
	"strings"
	"testing"
)

func TestMajorBorrowContract(t *testing.T) {
	const body = "pub fn ref i32 pick(ref i32 a,ref i32 b){return a;}"
	for _, attr := range []string{"", "@returns_borrow(b)", "@returns_borrow(a)"} {
		r := analyzeText(t, map[string]string{"main.fy": "module main;" + attr + body})
		if attr == "@returns_borrow(a)" {
			assertCleanTypeResult(t, r)
			if !strings.HasPrefix(r.HIR.Modules[0].Functions[0].BorrowOrigin, "Param(0)/") {
				t.Fatal("missing ordinal")
			}
		} else if len(r.Unsupported) == 0 {
			t.Fatal("admitted", attr)
		}
	}
}

func TestMajorForeignContract(t *testing.T) {
	const decl = "unsafe extern C fn void release(ptr mut void handle);"
	for _, attr := range []string{"", "@ffi_unchecked(handle)", "@ffi_borrow(missing)", "@ffi_unchecked @ffi_consume(handle)", "@ffi_out_owned(handle)", "@ffi_borrow(handle) @ffi_consume(handle)", "@ffi_unchecked", "@ffi_consume(handle)"} {
		r := analyzeText(t, map[string]string{"main.fy": "module main;" + attr + " " + decl})
		if attr == "@ffi_unchecked" || attr == "@ffi_consume(handle)" {
			assertCleanTypeResult(t, r)
		} else if len(r.Unsupported) == 0 {
			t.Fatal("admitted", attr)
		}
	}
	r := analyzeText(t, map[string]string{"main.fy": "module main; @ffi_consume(handle) " + decl + "fn void twice(ptr mut void h){unsafe{release(h);release(h);};}"})
	if !hasDiagnosticCode(r, "E1101") {
		t.Fatalf("missing move: %+v %+v", r.Diagnostics, r.Unsupported)
	}
}

func TestMajorDistinctReturnSites(t *testing.T) {
	const body = "pub fn ref i32 pick(ref i32 a,ref i32 b,bool choice){if(choice){return a;}return b;}"
	r := analyzeText(t, map[string]string{"main.fy": "module main;@returns_borrow(a,b) " + body})
	assertCleanTypeResult(t, r)
	if !strings.HasPrefix(r.HIR.Modules[0].Functions[0].BorrowOrigin, "Param(0)|Param(1)/") {
		t.Fatal("incomplete set")
	}
	r = analyzeText(t, map[string]string{"main.fy": "module main;@returns_borrow(a) " + body})
	if len(r.Unsupported) == 0 {
		t.Fatal("missing second source accepted")
	}
}

func TestFFIPathObligations(t *testing.T) {
	const prefix = `module main;
 @ffi_owned(Result) unsafe extern C fn ptr mut void acquire();
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 fn Result<i32,i32> step(){return .ok(1);}
 resource Handle {ptr mut void h;cleanup{unsafe{release(this.h);};}}
 fn Result<i32,i32> work(bool flag) {let ptr mut void raw=unsafe{acquire()};`
	const adopt = "let Handle owner=Handle{.h=raw};"
	const consume = "unsafe{release(raw);};"
	for _, tc := range []struct{ name, body, want string }{
		{"switch", "let i32 n=switch(step()){case .ok(v):{" + consume + "v} case .err(e):{" + adopt + "e}};", ""},
		{"branches", "if(flag){" + consume + "}else{" + adopt + "}", ""},
		{"early", "if(flag){" + consume + "return .err(2);}" + adopt, ""},
		{"missing", "if(flag){return .err(2);}" + adopt, "missing"},
		{"propagation", "let i32 n=step()?;" + adopt, "missing"},
		{"handled", adopt + "let i32 n=step()?;", ""},
		{"null", "if(raw==null){return .err(2);}" + adopt, ""},
		{"alias", "let ptr mut void other=raw;" + consume, "unknown"},
		{"empty", "", "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := analyzeText(t, map[string]string{"main.fy": prefix + tc.body + "return .ok(1);}"})
			if tc.want == "" {
				assertCleanTypeResult(t, r)
				return
			}
			for _, u := range r.Unsupported {
				if strings.Contains(u.Feature, tc.want) {
					return
				}
			}
			t.Fatalf("want %s: %v %v", tc.want, r.Unsupported, r.Diagnostics)
		})
	}
}

func TestFFIReceiverPropagation(t *testing.T) {
	const prefix = `module main;
 @ffi_owned(Result) unsafe extern C fn ptr mut void acquire();
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 struct Box {i32 x;}
 fn i32 Box::get(Box this){return this.x;}
 fn Result<Box,i32> step(){return .err(1);}
 fn Result<i32,i32> work(){
 let ptr mut void raw=unsafe{acquire()};`
	const receiver = "let i32 n=(step()?).get();"
	const consume = "unsafe{release(raw);};"
	const end = "return .ok(n);}"
	bad := analyzeText(t, map[string]string{"main.fy": prefix + receiver + consume + end})
	if len(bad.Unsupported) != 1 || !strings.Contains(bad.Unsupported[0].Feature, "owned FFI output raw requires adoption or consumption on every exit: missing") {
		t.Fatalf("missing error edge: %v %v", bad.Diagnostics, bad.Unsupported)
	}
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": prefix + consume + receiver + end}))
}

func TestFFIDistinctOwnedOutputs(t *testing.T) {
	const source = `module main;
 @ffi_out_owned(a) @ffi_out_owned(b)
 unsafe extern C fn i32 create(ptr mut ptr mut void a,ptr mut ptr mut void b);
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 fn i32 main(){
 var ptr mut void first=null;
 var ptr mut void second=null;
 let i32 rc=unsafe{create(ref mut first as ptr mut ptr mut void,ref mut second as ptr mut ptr mut void)};
 unsafe{release(first);release(second);};
 return rc;
 }`
	for _, mode := range []string{"out_owned", "out_owned_success"} {
		distinct := strings.Replace(source, "@ffi_out_owned(b)", "@ffi_"+mode+"(b)", 1)
		assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": distinct}))
		repeated := strings.NewReplacer("ref mut second", "ref mut first", "release(second);", "").Replace(distinct)
		r := analyzeText(t, map[string]string{"main.fy": repeated})
		if len(r.Unsupported) != 1 || !strings.Contains(r.Unsupported[0].Feature, "distinct bindings; repeated first") {
			t.Fatalf("%s: %v %v", mode, r.Diagnostics, r.Unsupported)
		}
	}
}

func TestFFIConsumerArgumentPropagation(t *testing.T) {
	const prefix = `module main;
 @ffi_owned(Result) unsafe extern C fn ptr mut void acquire();
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h, i32 code);
 fn Result<i32,i32> step(bool fail){if(fail){return .err(1);}return .ok(2);}
 fn Result<i32,i32> work(bool fail){`
	const acquire = "let ptr mut void raw=unsafe{acquire()};"
	const end = "return .ok(0);}"
	// The first argument names the handle, but C never receives it if the second argument returns early.
	src := prefix + acquire + "unsafe{release(raw,step(fail)?);};" + end
	r := analyzeText(t, map[string]string{"main.fy": src})
	if len(r.Diagnostics) != 0 || len(r.Unsupported) != 1 || r.Unsupported[0].Feature != "owned FFI output raw requires adoption or consumption on every exit: missing" {
		t.Fatalf("expected a single unmet acquisition: %v %v", r.Diagnostics, r.Unsupported)
	}
	at := r.Unsupported[0].Span
	if at.Source != "main.fy" || at.StartByte != strings.LastIndex(src, "acquire()") || at.EndByte != at.StartByte+len("acquire()") {
		t.Fatalf("wrong acquisition span: %+v", at)
	}
	// Resolving the fallible argument first leaves no owned handle on the error edge.
	safe := prefix + "let i32 code=step(fail)?;" + acquire + "unsafe{release(raw,code);};" + end
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": safe}))
}

func TestV21InlineOwnership(t *testing.T) {
	good := `extern C {
    prepare(db: borrow *void, output: out owned **void on success) -> i32 success 0 effects(filesystem)
    finish(handle: consume *void on success) -> i32 success 0
    open() -> owned *void
}`
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": good}))
	for _, decl := range []string{
		"extern C close(handle: *void) -> i32",
		"extern C close(handle: consume i32) -> i32",
		"extern C open(output: out owned *void) -> i32",
		"extern C close(handle: consume *void on success) -> u32 success 0",
	} {
		r := analyzeText(t, map[string]string{"main.fy": decl})
		if len(r.Unsupported) == 0 {
			t.Fatal("incorrectly admitted", decl)
		}
	}
	r := analyzeText(t, map[string]string{"main.fy": `extern C release(handle: consume *void)
twice(h: *void) {
    unsafe {
        release(h)
        release(h)
    }
}`})
	if !hasDiagnosticCode(r, "E1101") {
		t.Fatalf("double consume: %+v %+v", r.Diagnostics, r.Unsupported)
	}
}

func TestCleanupAfterConsume(t *testing.T) {
	const src = `module main;
 @ffi_borrow(h) unsafe extern C fn void inspect(ptr mut void h);
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 resource Handle {ptr mut void h;cleanup{unsafe{release(this.h);inspect(this.h);};}}
 fn i32 main(){return 0;}`
	r := analyzeText(t, map[string]string{"main.fy": src})
	for _, u := range r.Unsupported {
		if strings.Contains(u.Feature, "borrow after consuming") {
			return
		}
	}
	t.Fatalf("missing field state rejection: %v %v", r.Unsupported, r.Diagnostics)
}
