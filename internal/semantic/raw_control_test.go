package semantic_test

import "testing"

func TestRawOriginControlFlow(t *testing.T) {
	const prefix = "module main;fn void f(bool cond){var i32 x=1;var i32 y=2;unsafe{var p=ref mut x as ptr mut i32;"
	const useX = "let r=ref x;*p=9;discard *r;"
	const useY = "let r=ref y;*p=9;discard *r;"
	const update = "p=ref mut y as ptr mut i32;"
	for _, tc := range []struct{ name, body, want string }{
		{"straight block", "{" + update + "};" + useY, "E2101"},
		{"old owner released", "{" + update + "};" + useX, ""},
		{"copy survives rebind", "let q=p;" + update + "let r=ref x;*q=9;discard *r;", "E2101"},
		{"else sees input", "if(cond){" + update + "}else{" + useX + "}", "E2101"},
		{"else retains null", "p=null;if(cond){" + update + "}else{discard *p;}", "null"},
		{"both update", "if(cond){" + update + "}else{" + update + "};" + useY, "E2101"},
		{"unchanged alternative", "let q=p;if(cond){p=q;};" + useX, "E2101"},
		{"same branch value", "let q=if(cond){p}else{p};let r=ref x;*q=9;discard *r;", "E2101"},
		{"switch input", "let Option<i32> o=.none;switch(o){case .some(n):{p=null;}case .none:{" + useX + "}};", "E2101"},
		{"match result", "let Option<i32> o=.none;let q=switch(o){case .some(n):{p}case .none:{p}};let r=ref x;*q=9;discard *r;", "E2101"},
		{"nested alternative", "if(cond){if(cond){p=null;}else{p=null;}}else{p=null;};discard *p;", "null"},
		{"address block", "var a=ptr_to_addr(p);{a=0;};let q=ptr_from_addr<i32>(a);discard *q;", "null"},
		{"loop loan", "while(cond){" + useX + "break;}", "E2101"},
		{"loop may skip", "while(cond){p=null;break;}if(!cond){discard *p;}", ""},
		{"short circuit", "discard cond && {p=null;true};if(!cond){discard *p;}", ""},
		{"nested unsafe", "let r=ref x;unsafe{*p=9;}discard *r;", "E2101"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := analyzeText(t, map[string]string{"main.fy": prefix + tc.body + "}}"})
			switch tc.want {
			case "":
				assertCleanTypeResult(t, got)
			case "null":
				if len(got.Diagnostics) != 0 || len(got.Unsupported) != 1 || got.Unsupported[0].Feature != "dereference of a known null pointer" {
					t.Fatalf("expected null rejection: %+v %+v", got.Diagnostics, got.Unsupported)
				}
			default:
				if len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != tc.want || len(got.Unsupported) != 0 {
					t.Fatalf("want %s, got %+v %+v", tc.want, got.Diagnostics, got.Unsupported)
				}
			}
		})
	}
}
