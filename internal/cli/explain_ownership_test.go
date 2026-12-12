package cli

import (
	"strings"
	"testing"
)

func TestExplainOwnershipBinding(t *testing.T) {
	const src = `module main;
resource R {cleanup{}}
fn void look(ref R r){}
fn void take(R r){}
fn void other(){let R item=R{};take(item);}
fn i32 main(){
 let R item=R{};
 look(ref item);
 take(item);
 return 0;
}`
	root := writeWorkspaceSessionFixture(t, src)
	query := func(at string) (int, string, string) { return runForTest([]string{"explain", "ownership", at}, root) }
	code, out, diag := query("src/main.fy:8")
	if code != 0 || diag != "" || out != "item Live\nacquire main.fy:7\nborrow main.fy:8\nmove main.fy:9\n" {
		t.Fatal(code, out, diag)
	}
	for _, bad := range []string{"src/main.fy:0", "src/main.fy:30", "src/main.fy:abc", "src/main.fy"} {
		if code, out, _ := query(bad); code != ExitInvalidInvocation || out != "" {
			t.Fatal(bad, code, out)
		}
	}
	if code, out, _ := query("../main.fy:8"); code != ExitPackageFailure || out != "" {
		t.Fatal(code, out)
	}
	writeWorkspaceFile(t, root, "src/main.fy", strings.Replace(src, "return 0;", "look(ref item);return 0;", 1))
	if code, out, diag := query("src/main.fy:10"); code != ExitSourceDiagnostics || !strings.Contains(out, "item Dead") || !strings.Contains(out, "move main.fy:9") || !strings.Contains(diag, "partial") {
		t.Fatal(code, out, diag)
	}
}

func TestExplainOwnershipReassignment(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
resource R {cleanup{}}
fn void take(R r){}
fn i32 main(){
 var R x=R{};
 take(x);
 x=R{};
 x=R{};
 take(x);
 return 0;
}`)
	const trace = "acquire main.fy:5\nmove main.fy:6\nreacquire main.fy:7\ncleanup and acquire main.fy:8\nmove main.fy:9\n"
	for line, state := range map[string]string{"7": "Dead", "8": "Live", "9": "Live"} {
		code, out, diag := runForTest([]string{"explain", "ownership", "src/main.fy:" + line}, root)
		if code != 0 || diag != "" || out != "x "+state+"\n"+trace {
			t.Fatalf("line %s: %d %q %s", line, code, out, diag)
		}
	}
}

func TestExplainOwnershipInterleavedBindings(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
resource R {cleanup{}}
fn void look(ref R r){}
fn void take(R r){}
fn i32 main(){
 let R a=R{};
 let R b=R{};
 look(ref b);look(ref a);take(b);
 take(a);
 return 0;
}`)
	code, out, diag := runForTest([]string{"explain", "ownership", "src/main.fy:8"}, root)
	const want = "b Live\nacquire main.fy:7\nborrow main.fy:8\nmove main.fy:8\n" +
		"a Live\nacquire main.fy:6\nborrow main.fy:8\nmove main.fy:9\n"
	if code != 0 || diag != "" || out != want {
		t.Fatal(code, out, diag)
	}
}
