//go:build amd64 && (linux || windows)

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

const portableBindHeader = `#include <stddef.h>
struct Sample { long value; unsigned long tag; size_t count; };
long update(size_t n, unsigned long value);
struct Pointer { long tag; void *value; };
`

func TestBindHostABI(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "api.h", portableBindHeader)
	code, out, diag := runForTest([]string{"bind", "api.h"}, root)
	width := "64"
	if runtime.GOOS == "windows" {
		width = "32"
	}
	if code != 0 || !strings.Contains(diag, "Pointer") || strings.Contains(out, "struct Pointer") || !strings.Contains(out, "value: i"+width) || !strings.Contains(out, "count: usize") || !strings.Contains(out, "extern C update(arg0: usize, arg1: u"+width+") -> i"+width) {
		t.Fatal(code, out, diag)
	}
	for _, target := range []string{"x86_64-linux-gnu", "x86_64-windows-msvc"} {
		// The fixture uses Clang's built-in stddef.h and requires no target sysroot.
		code, out, diag = runForTest([]string{"bind", "api.h", "--review", "--target", target}, root)
		var report struct{ Declarations []cdriver.HeaderDeclaration }
		if code != 0 || json.Unmarshal([]byte(out), &report) != nil || len(report.Declarations) != 3 {
			t.Fatal(code, out, diag)
		}
		sample := report.Declarations[0]
		offsets := []int{0, 64, 128}
		size := 192
		if target == "x86_64-windows-msvc" {
			offsets = []int{0, 32, 64}
			size = 128
		}
		if sample.Layout == nil || sample.Layout.Size != size || sample.Layout.Alignment != 64 || !slices.Equal(sample.Layout.Fields, offsets) || sample.Candidate == "" {
			t.Fatal(out)
		}
		p := report.Declarations[2]
		if p.Layout == nil || p.Layout.Size != 128 || !slices.Equal(p.Layout.Fields, []int{0, 64}) || p.Candidate != "" {
			t.Fatal(out)
		}
	}
}

func TestBindRejectAmbiguousABI(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "api.h", `#define DECLARE(x) int x(void)
DECLARE(expanded);
#pragma pack(push,1)
struct Packed { unsigned char x; long value; };
#pragma pack(pop)
struct Bits { unsigned int n:3; };
int __vectorcall special(int);
`)
	code, out, diag := runForTest([]string{"bind", "api.h", "--review", "--target", "x86_64-windows-msvc"}, root)
	if code != 0 || strings.Contains(out, "\"candidate\"") || !strings.Contains(out, "macro expansion") || !strings.Contains(out, "calling convention") {
		t.Fatal(code, out, diag)
	}
	code, out, diag = runForTest([]string{"bind", "api.h", "--output", "bad.fy"}, root)
	if code == 0 || out != "" || diag == "" {
		t.Fatal(code, out, diag)
	}
	if _, err := os.Stat(filepath.Join(root, "bad.fy")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestBindHeaderUpgrade(t *testing.T) {
	root := t.TempDir()
	const src = "struct Row { int x; }; typedef struct Row Row; int inspect(Row *p); void *create(void); void destroy(void *); int unchanged(void);"
	writeWorkspaceFile(t, root, "old.h", src)
	writeWorkspaceFile(t, root, "handles.json", `{"schema":"fairyc.handles/v1","resources":[{"type":"DB","factory":"open","acquire":"create","release":"destroy","output":"owned","consume":"consume"}]}`)
	args := strings.Fields("bind new.h --review --compare-header old.h --contracts handles.json")
	for _, diff := range []bool{false, true} {
		next := src
		if diff {
			next = strings.NewReplacer("int x", "double x", "create(void)", "create(int)").Replace(src)
		}
		writeWorkspaceFile(t, root, "new.h", next)
		code, out, diag := runForTest(args, root)
		var report struct {
			Schema            string
			Changes           []bindingChange
			AffectedFunctions []string
			AffectedContracts []cdriver.HandleImpact
		}
		if diag != "" || json.Unmarshal([]byte(out), &report) != nil || report.Schema != "fairyc.binding-diff/v1" {
			t.Fatal(code, out, diag)
		}
		if diff {
			if code != 1 || len(report.Changes) != 2 || !slices.Equal(report.AffectedFunctions, []string{"create", "inspect"}) || len(report.AffectedContracts) != 1 || report.AffectedContracts[0].Resource != "DB" || report.AffectedContracts[0].Consume != "consume" {
				t.Fatal(code, out)
			}
		} else if code != 0 || len(report.Changes)+len(report.AffectedFunctions)+len(report.AffectedContracts) != 0 {
			t.Fatal(code, out)
		}
	}
}

func TestBindAnonymousTypedefUpgrade(t *testing.T) {
	root := t.TempDir()
	const src = `typedef struct { int id; } Row, *RowPtr;
typedef Row Item;
typedef struct { int id; } Unrelated;
int query(Item input);
int read_row(RowPtr p);
int other(Unrelated input);`
	writeWorkspaceFile(t, root, "old.h", src)
	for _, changed := range []bool{false, true} {
		next := src
		if changed {
			next = strings.Replace(src, "int id", "double id", 1)
		}
		writeWorkspaceFile(t, root, "new.h", next)
		code, out, diag := runForTest(strings.Fields("bind new.h --review --compare-header old.h"), root)
		var r struct {
			Changes           []bindingChange
			AffectedFunctions []string
		}
		if diag != "" || json.Unmarshal([]byte(out), &r) != nil {
			t.Fatal(code, out, diag)
		}
		if !changed {
			if code != 0 || len(r.Changes) != 0 || len(r.AffectedFunctions) != 0 {
				t.Fatal(code, out)
			}
			continue
		}
		if code != 1 || len(r.Changes) != 2 || !slices.Equal(r.AffectedFunctions, []string{"query", "read_row"}) {
			t.Fatal(code, out)
		}
		for i, name := range []string{"Row", "RowPtr"} {
			change := r.Changes[i]
			if change.Symbol != name || change.Before == nil || change.After == nil || len(change.Before.Members) != 1 || len(change.After.Members) != 1 || change.Before.Members[0].Type != "int" || change.After.Members[0].Type != "double" {
				t.Fatal(out)
			}
		}
	}
}

func TestBindHeaderConstantChanges(t *testing.T) {
	root := t.TempDir()
	const header = `enum Mode { Ready = -1, Large = 9007199254740992ULL }; enum Mode;
struct Flags { unsigned a:1+2; };
int query(enum Mode m); int flags(struct Flags f);`
	writeWorkspaceFile(t, root, "old.h", header)
	for _, tc := range []struct {
		before, after, fn, oldValue, newValue string
		index                                 int
	}{
		{"1+2", "3", "", "", "", 0},
		{"1+2", "5", "flags", "3", "5", 0},
		{"-1", "-2", "query", "-1", "-2", 0},
		{"9007199254740992", "9007199254740993", "query", "9007199254740992", "9007199254740993", 1},
	} {
		writeWorkspaceFile(t, root, "new.h", strings.Replace(header, tc.before, tc.after, 1))
		code, out, diag := runForTest(strings.Fields("bind new.h --review --compare-header old.h"), root)
		var r struct {
			Changes           []bindingChange
			AffectedFunctions []string
		}
		if diag != "" || json.Unmarshal([]byte(out), &r) != nil {
			t.Fatal(code, out, diag)
		}
		if tc.fn == "" {
			if code != 0 || len(r.Changes) != 0 || len(r.AffectedFunctions) != 0 {
				t.Fatal(code, out)
			}
			continue
		}
		if code != 1 || len(r.Changes) != 1 || !slices.Equal(r.AffectedFunctions, []string{tc.fn}) {
			t.Fatal(code, out)
		}
		c := r.Changes[0]
		if c.Before == nil || c.After == nil || len(c.Before.Members) <= tc.index || len(c.After.Members) <= tc.index || c.Before.Members[tc.index].ConstantValue != tc.oldValue || c.After.Members[tc.index].ConstantValue != tc.newValue {
			t.Fatal(out)
		}
	}
}

func TestBindTargetConstantChanges(t *testing.T) {
	root := t.TempDir()
	writeWorkspaceFile(t, root, "api.h", "enum Size { Width = sizeof(long) };")
	code, out, diag := runForTest(strings.Fields("bind api.h --review --target x86_64-linux-gnu --compare-target x86_64-windows-msvc"), root)
	var report struct{ SameDeclarationsAndLayouts *bool }
	if code != 0 || diag != "" || json.Unmarshal([]byte(out), &report) != nil || report.SameDeclarationsAndLayouts == nil || *report.SameDeclarationsAndLayouts || !strings.Contains(out, `"constantValue":"8"`) || !strings.Contains(out, `"constantValue":"4"`) {
		t.Fatal(code, out, diag)
	}
}
