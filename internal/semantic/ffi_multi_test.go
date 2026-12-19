package semantic_test

import (
	"strings"
	"testing"
)

func TestFFIGroupedAdoption(t *testing.T) {
	const source = `module main;
 @ffi_out_owned_success(a) @ffi_out_owned_success(b)
 unsafe extern C fn i32 create(ptr mut ptr mut void a,ptr mut ptr mut void b);
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 @ffi_borrow(h) unsafe extern C fn void inspect(ptr mut void h);
 resource Pair {
 ptr mut void a;
 ptr mut void b;
 cleanup {unsafe{release(this.b);release(this.a);};}
 }
 fn i32 main(){
 var ptr mut void first=null;
 var ptr mut void second=null;
 let i32 rc=unsafe{create(ref mut first as ptr mut ptr mut void,ref mut second as ptr mut ptr mut void)};
 if(rc!=0){return rc;}
 let Pair owner=Pair{.a=first,.b=second};
 return 0;
 }`
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": source}))
	for _, bad := range []string{
		strings.Replace(source, ".b=second", ".b=first", 1),
		strings.Replace(source, "release(this.a);", "", 1),
		strings.Replace(source, "return 0;", "unsafe{inspect(second);};return 0;", 1),
		strings.Replace(source, "release(this.a);", "release(this.a);inspect(this.b);", 1),
	} {
		r := analyzeText(t, map[string]string{"main.fy": bad})
		if len(r.Unsupported) == 0 && !hasDiagnosticCode(r, "E1101") {
			t.Fatal("unreported grouped transfer", bad, r.Diagnostics)
		}
	}
}

func TestFFIReorderedForwarders(t *testing.T) {
	const source = `module main;
 @ffi_consume(child) @ffi_borrow(parent)
 unsafe extern C fn i32 finish(ptr mut void child,ptr mut void parent);
 @ffi_borrow(h) unsafe extern C fn void inspect(ptr mut void h);
 fn i32 wrap(ptr mut void db,ptr mut void row){let i32 code=unsafe{finish(row,db)};return code;}
 fn i32 outer(ptr mut void p,ptr mut void c){return wrap(p,c);}
 fn i32 use(ptr mut void parent,ptr mut void child){
 let i32 status=outer(parent,child);unsafe{inspect(parent);};return status;
 }`
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": source}))
	r := analyzeText(t, map[string]string{"main.fy": strings.Replace(source, "inspect(parent)", "inspect(child)", 1)})
	if !hasDiagnosticCode(r, "E1101") {
		t.Fatal(r.Unsupported, r.Diagnostics)
	}
}

func TestFFIJointConditionalRelease(t *testing.T) {
	const source = `module main;
 @ffi_consume_success(a) @ffi_consume_success(b)
 unsafe extern C fn i32 finish(ptr mut void a,ptr mut void b);
 @ffi_consume(h) unsafe extern C fn void release(ptr mut void h);
 resource Pair{ptr mut void a;ptr mut void b;
 cleanup{let i32 code=unsafe{finish(this.a,this.b)};
 if(code!=0){unsafe{release(this.b);release(this.a);};}
 }}`
	assertCleanTypeResult(t, analyzeText(t, map[string]string{"main.fy": source}))
	for _, bad := range []string{strings.Replace(source, "code!=0", "code==0", 1), strings.Replace(source, "release(this.a);", "", 1)} {
		r := analyzeText(t, map[string]string{"main.fy": bad})
		if len(r.Unsupported) == 0 {
			t.Fatal("missed failure edge", bad)
		}
	}
}
