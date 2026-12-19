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
