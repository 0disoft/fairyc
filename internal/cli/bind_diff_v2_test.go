//go:build amd64 && (linux || windows)

package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

type reviewedDiff struct {
	Schema, Target    string
	Changes           []bindingChange
	AffectedFunctions []string
	ImpactPaths       []bindingPath
	Unresolved        []bindingUnknown
	AffectedContracts []cdriver.HandleImpact
}

func readDiff(t *testing.T, root, options string, want int) reviewedDiff {
	t.Helper()
	code, out, diag := runForTest(strings.Fields("bind new.h --review --compare-header old.h --diff=v2 "+options), root)
	var got reviewedDiff
	if code != want || diag != "" || json.Unmarshal([]byte(out), &got) != nil || got.Schema != "fairyc.binding-diff/v2" || got.Target == "" || got.ImpactPaths == nil || got.Unresolved == nil {
		t.Fatal(code, out, diag)
	}
	return got
}

func TestBindDiffTypedPaths(t *testing.T) {
	root := t.TempDir()
	const src = `typedef int Row;
struct Row { long id; struct Row *next; };
typedef struct Row Alias;
struct Box { Alias item; };
int read_box(struct Box *box);
int other(Row n);
Alias *get(void);`
	writeWorkspaceFile(t, root, "old.h", src)
	writeWorkspaceFile(t, root, "new.h", strings.Replace(src, "long id", "double id", 1))
	r := readDiff(t, root, "", 1)
	if !slices.Equal(r.AffectedFunctions, []string{"get", "read_box"}) || len(r.ImpactPaths) != 4 || len(r.Unresolved) != 0 {
		t.Fatal(r)
	}
	for i, path := range r.ImpactPaths {
		if path.Side != []string{"baseline", "candidate"}[i/2] {
			t.Fatal(path)
		}
		nodes := []string{"RecordDecl:Row", "TypedefDecl:Alias", "FunctionDecl:get"}
		via := []string{"typedef", "return"}
		if i%2 == 1 {
			nodes = []string{"RecordDecl:Row", "TypedefDecl:Alias", "RecordDecl:Box", "FunctionDecl:read_box"}
			via = []string{"typedef", "field:item", "parameter:1"}
		}
		if !slices.Equal(path.Nodes, nodes) || !slices.Equal(path.Via, via) {
			t.Fatal(path)
		}
	}
	writeWorkspaceFile(t, root, "new.h", strings.Replace(src, "typedef int", "typedef double", 1))
	if got := readDiff(t, root, "", 1); !slices.Equal(got.AffectedFunctions, []string{"other"}) {
		t.Fatal(got)
	}
}

func TestBindDiffRemovedAliasAndExternalReference(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "base.h", "typedef int External;")
	const shared = "#include \"base.h\"\nint untouched(External x);\n"
	writeWorkspaceFile(t, root, "old.h", shared+"typedef int Old; typedef Old Middle; int use(Middle x);")
	writeWorkspaceFile(t, root, "new.h", shared)
	r := readDiff(t, root, "", 1)
	if !slices.Equal(r.AffectedFunctions, []string{"use"}) || len(r.ImpactPaths) != 1 || r.ImpactPaths[0].Side != "baseline" || len(r.Unresolved) != 2 || r.Unresolved[0].Type != "External" || r.Unresolved[1].Owner != "FunctionDecl:untouched" {
		t.Fatal(r)
	}
}

func TestBindDiffTargetAndContract(t *testing.T) {
	root := t.TempDir()
	const src = `struct Data { long width; void *p; };
#ifdef _WIN32
void *create(void); void destroy(void *);
#endif
`
	writeWorkspaceFile(t, root, "old.h", src)
	writeWorkspaceFile(t, root, "new.h", strings.Replace(src, "create(void)", "create(int)", 1))
	writeWorkspaceFile(t, root, "handles.json", `{"schema":"fairyc.handles/v1","resources":[{"type":"DB","factory":"open","acquire":"create","release":"destroy","output":"owned","consume":"consume"}]}`)
	r := readDiff(t, root, "--target x86_64-windows-msvc --contracts handles.json", 1)
	if r.Target != "x86_64-windows-msvc" || len(r.AffectedContracts) != 1 || r.AffectedContracts[0].Resource != "DB" || !slices.Equal(r.AffectedFunctions, []string{"create"}) {
		t.Fatal(r)
	}
	for _, id := range []string{"x86_64-linux-gnu", "riscv64-linux-gnu", "aarch64-linux-gnu"} {
		got := readDiff(t, root, "--target "+id, 0)
		if got.Target != id || len(got.Changes)+len(got.ImpactPaths) != 0 {
			t.Fatal(got)
		}
	}
	writeWorkspaceFile(t, root, "old.h", "struct Data { long width; void *p; }; struct Width { long width; };")
	writeWorkspaceFile(t, root, "new.h", "struct Data { double width; void *p; }; struct Width { double width; };")
	for _, tc := range []struct {
		target string
		bits   int
	}{{"x86_64-linux-gnu", 64}, {"x86_64-windows-msvc", 32}} {
		got := readDiff(t, root, "--target "+tc.target, 1)
		if len(got.Changes) != 2 || got.Changes[0].Before.Layout == nil || !slices.Equal(got.Changes[0].Before.Layout.Fields, []int{0, 64}) || !strings.Contains(got.Changes[0].Before.Members[0].Type, "long") {
			t.Fatal(got)
		}
		if layout := got.Changes[1].Before.Layout; layout == nil || layout.Size != tc.bits {
			t.Fatal(got)
		}
	}
}

func TestBindDiffInvalidOptionsAndNoHostFallback(t *testing.T) {
	root := t.TempDir()
	for _, opts := range []string{"--diff=v2", "--compare-header old.h --diff=v3", "--compare-header old.h --target a --target b", "--target a --compare-target b --compare-header old.h", "--contracts x", "--compare-header ../old.h", "--compare-header old.h --diff=v2 --diff=v2"} {
		if code, out, _ := runForTest(strings.Fields("bind new.h --review "+opts), root); code != ExitInvalidInvocation || out != "" {
			t.Fatal(opts, code, out)
		}
	}
	writeWorkspaceFile(t, root, "old.h", "int work(void);")
	writeWorkspaceFile(t, root, "new.h", "#ifdef _WIN32\n#error no SDK\n#endif\nint work(void);")
	for _, id := range []string{"x86_64-windows-msvc", "invalid-target"} {
		code, out, diag := runForTest(strings.Fields("bind new.h --review --target "+id+" --compare-header old.h"), root)
		if code != ExitBuildFailure || out != "" || diag == "" {
			t.Fatal(code, out, diag)
		}
	}
}

func TestBindDiffAnonymousTagAndCallback(t *testing.T) {
	root := t.TempDir()
	const src = "typedef struct { int x; } Row; struct Row { int y; }; void (*get(void))(struct Row); int other(Row);"
	writeWorkspaceFile(t, root, "old.h", src)
	writeWorkspaceFile(t, root, "new.h", strings.Replace(src, "int y", "double y", 1))
	got := readDiff(t, root, "", 1)
	if !slices.Equal(got.AffectedFunctions, []string{"get"}) || len(got.ImpactPaths) != 2 || !slices.Equal(got.ImpactPaths[0].Via, []string{"signature"}) {
		t.Fatal(got)
	}
}

func TestBindDiffLegacyShapeWithTarget(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"old.h", "new.h"} {
		writeWorkspaceFile(t, root, name, "int same(void);")
	}
	code, out, diag := runForTest(strings.Fields("bind new.h --review --target x86_64-linux-gnu --compare-header old.h"), root)
	if code != 0 || diag != "" || out != "{\"schema\":\"fairyc.binding-diff/v1\",\"changes\":[],\"affectedFunctions\":[],\"affectedContracts\":[]}\n" {
		t.Fatal(code, out, diag)
	}
}
