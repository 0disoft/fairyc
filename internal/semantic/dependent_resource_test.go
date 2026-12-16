package semantic_test

import (
	"strings"
	"testing"
)

func TestDependentResource(t *testing.T) {
	const prefix = `module main;
 resource DB{i32 value;cleanup{}}
 resource Stmt{i32 value;cleanup{}}
 @depends_on(db)
 pub fn Stmt prepare(ref DB db){return Stmt{.value=db.value};}
 @closes(child) fn void finish(Stmt child){}
 fn void close(DB db){}
 fn void use(ref Stmt s){}
 fn void consume(Stmt s){}
 fn void replace(ref mut DB db){}
 fn void DB::reset(ref mut DB this){this.value=1;}
 fn i32 main(){var DB db=DB{.value=1};
 `
	for _, test := range []struct{ body, want string }{
		{"let s=prepare(ref db);use(ref s);", ""},
		{"var s=prepare(ref db);use(ref s);", ""},
		{"var s=prepare(ref db);s=Stmt{.value=2};", "cannot be replaced"},
		{"var s=prepare(ref db);consume(s);", "cannot escape"},
		{"var s=prepare(ref db);close(db);", "depends on"},
		{"let ref DB a=ref db;let b=a;let s=prepare(b);close(db);", "depends on"},
		{"let a=ref db;let s=prepare(a);let t=prepare(a);finish(s);close(db);", "depends on"},
		{"let a=ref db;let s=prepare(a);let t=prepare(a);finish(s);finish(t);close(db);", ""},
		{"let s=prepare(ref db);if(true){return 1;}finish(s);close(db);", ""},
		{"let s=prepare(ref db);if(true){finish(s);}else{finish(s);}close(db);", ""},
		{"let s=prepare(ref db);finish(s);use(ref s);", "E1101"},
		{"let s=prepare(ref db);if(true){finish(s);}close(db);", "E1104"},
		{"if(true){let s=prepare(ref db);use(ref s);}close(db);", ""},
		{"let s=prepare(ref db);if(true){close(db);}", "depends on"},
		{"let s=prepare(ref db);close(db);", "depends on"},
		{"let s=prepare(ref db);db=DB{.value=2};", "depends on"},
		{"let s=prepare(ref db);replace(ref mut db);", "depends on"},
		{"let s=prepare(ref db);db.reset();", "depends on"},
		{"let s=prepare(ref db);discard finish(s);close(db);", "cannot escape"},
		{"let s=prepare(ref db);consume(s);", "cannot escape"},
		{"consume(prepare(ref db));", "bind a dependent"},
	} {
		r := analyzeText(t, map[string]string{"main.fy": prefix + test.body + "return 0;}"})
		if test.want == "" {
			assertCleanTypeResult(t, r)
			if r.HIR.Modules[0].Functions[0].BorrowOrigin != "DependsOn(0)" {
				t.Fatal("missing public origin")
			}
			continue
		}
		found := false
		for _, d := range r.Diagnostics {
			if d.Code == "E1110" && len(d.Related) == 2 && d.Related[1].Role == "owner" && d.Related[0].Role == "dependent" {
				found = found || strings.Contains(d.SourceReport().Message, test.want)
			}
			found = found || d.Code == test.want
		}
		for _, u := range r.Unsupported {
			found = found || strings.Contains(u.Feature, test.want)
		}
		if !found {
			t.Fatalf("%s: %+v %+v", test.body, r.Diagnostics, r.Unsupported)
		}
	}
}

func TestDependentInvalidClose(t *testing.T) {
	for _, decl := range []string{
		"pub fn void finish(R x){}",
		"fn void finish(R x){return;}",
		"fn void finish(ref R x){}",
		"fn void finish(R other){}",
		"fn R finish(R x){return x;}",
	} {
		r := analyzeText(t, map[string]string{"main.fy": "module main; resource R{cleanup{}} @closes(x) " + decl + " fn i32 main(){return 0;}"})
		if len(r.Unsupported) == 0 || !strings.Contains(r.Unsupported[0].Feature, "@closes") {
			t.Fatalf("%s: %+v %+v", decl, r.Diagnostics, r.Unsupported)
		}
	}
}

func TestMultipleParents(t *testing.T) {
	const src = `module main;
 resource DB{i32 value;cleanup{}}
 resource Stmt{i32 value;cleanup{}}
 @depends_on(a,b)
 fn Stmt combine(ref DB a,ref DB b){return Stmt{.value=a.value+b.value};}
 @closes(child) fn void finish(Stmt child){}
 fn void close(DB db){}
 fn i32 main(){var DB a=DB{.value=1};var DB b=DB{.value=2};
 let s=combine(ref a,ref b);
 `
	for _, name := range []string{"a", "b"} {
		r := analyzeText(t, map[string]string{"main.fy": src + "close(" + name + ");return 0;}"})
		if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "E1110" {
			t.Fatal(name, r.Diagnostics, r.Unsupported)
		}
	}
	r := analyzeText(t, map[string]string{"main.fy": src + "finish(s);close(a);close(b);return 0;}"})
	assertCleanTypeResult(t, r)
	if r.HIR.Modules[0].Functions[0].BorrowOrigin != "DependsOn(0,1)" {
		t.Fatal("missing parents")
	}
}
