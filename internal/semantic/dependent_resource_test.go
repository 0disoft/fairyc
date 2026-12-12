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
 fn void close(DB db){}
 fn void use(ref Stmt s){}
 fn void consume(Stmt s){}
 fn void replace(ref mut DB db){}
 fn void DB::reset(ref mut DB this){this.value=1;}
 fn i32 main(){var DB db=DB{.value=1};
 `
	for _, test := range []struct{ body, want string }{
		{"let s=prepare(ref db);use(ref s);", ""},
		{"if(true){let s=prepare(ref db);use(ref s);}close(db);", ""},
		{"let s=prepare(ref db);if(true){close(db);}", "depends on"},
		{"let s=prepare(ref db);close(db);", "depends on"},
		{"let s=prepare(ref db);db=DB{.value=2};", "depends on"},
		{"let s=prepare(ref db);replace(ref mut db);", "depends on"},
		{"let s=prepare(ref db);db.reset();", "depends on"},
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
		for _, u := range r.Unsupported {
			found = found || strings.Contains(u.Feature, test.want)
		}
		if !found {
			t.Fatalf("%s: %+v %+v", test.body, r.Diagnostics, r.Unsupported)
		}
	}
}
