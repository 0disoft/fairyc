//go:build amd64 && (linux || windows)

package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func readUpgrade(t *testing.T, root, options string, want int) bindingDetail {
	t.Helper()
	code, out, diag := runForTest(strings.Fields("bind new.h --review --compare-header old.h --diff=v3 --contracts handles.json "+options), root)
	var r struct {
		Schema string
		bindingDetail
	}
	if code != want || diag != "" || json.Unmarshal([]byte(out), &r) != nil || r.Schema != "fairyc.binding-diff/v3" || len(r.Decisions) == 0 {
		t.Fatal(code, out, diag)
	}
	for _, d := range r.Decisions {
		if len(d.Reasons) == 0 {
			t.Fatal(d)
		}
	}
	return r.bindingDetail
}

func TestBindUpgradeExamples(t *testing.T) {
	for _, tc := range []struct{ dir, module, header, release string }{
		{"libpng_resource", "image", "png", "image_close"},
		{"zlib_resource", "stream", "zlib", "stream_end"},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join("..", "..", "examples", tc.dir)
			for _, name := range []string{"fairy.toml", "fairy.lock", "handles.json", "src/main.fy", "src/" + tc.module + ".fy"} {
				writeWorkspaceFile(t, root, name, string(readSourceFixture(t, src, name)))
			}
			old := string(readSourceFixture(t, src, "native/"+tc.header+"_adapter.h"))
			writeWorkspaceFile(t, root, "old.h", old)
			writeWorkspaceFile(t, root, "new.h", old)
			opts := "--module " + tc.module
			r := readUpgrade(t, root, opts, 0)
			if r.Decisions[0].Status != "compatible" || r.Source == nil || !r.Source.Verified || len(r.Source.Resources) != 1 {
				t.Fatal(r.Decisions, r.Source)
			}
			sites := r.Source.Resources[0]
			roles := map[string]bool{}
			for _, call := range sites.Calls {
				if call.At.Start >= call.At.End || call.Role == "factory" && call.At.File != "main.fy" {
					t.Fatal(call)
				}
				roles[call.Role] = true
			}
			drops := false
			for _, exit := range sites.Exits {
				if exit.At.File == "main.fy" && len(exit.Drops) > 0 {
					drops = true
				}
			}
			if sites.Status != "mapped" || !roles["acquire"] || !roles["release"] || !roles["factory"] || !drops || len(sites.Paths) < 2 {
				t.Fatal(sites)
			}
			writeWorkspaceFile(t, root, "new.h", strings.Replace(old, tc.release+"(void *handle)", tc.release+"(void *handle, int flags)", 1))
			next := readUpgrade(t, root, opts, 1)
			if next.Decisions[0].Status != "change_required" || !strings.Contains(next.Decisions[0].Reasons[0], tc.release) || next.Source.Resources[0].Status != "mapped" {
				t.Fatal(next)
			}
			other := readUpgrade(t, root, "--module main", 1)
			if other.Source.Resources[0].Status != "unknown" || len(other.Source.Resources[0].Calls) != 0 {
				t.Fatal(other)
			}
			writeWorkspaceFile(t, root, "src/main.fy", "module main; fn i32 main(){ return missing(); }")
			partial := readUpgrade(t, root, opts, 1)
			if partial.Source.Verified || partial.Source.Reason == "" || len(partial.Source.Resources) != 0 || partial.Decisions[0].Status != "change_required" {
				t.Fatal(partial)
			}
		})
	}
}

func TestBindUpgradeParentAndUnknown(t *testing.T) {
	root := t.TempDir()
	const src = "int start(void **); int stop(void *); int attach(void *, void **); int detach(void *);"
	writeWorkspaceFile(t, root, "old.h", src)
	writeWorkspaceFile(t, root, "handles.json", `{"schema":"fairyc.handles/v2","resources":[
 {"type":"Parent","factory":"open","acquire":"start","release":"stop","effects":[],"output":"out_owned","consume":"consume"},
 {"type":"Child","factory":"child","acquire":"attach","release":"detach","effects":[],"output":"out_owned","consume":"consume","parent":"Parent"}]}`)
	for _, tc := range []struct{ decl, status string }{{"", "change_required"}, {"static int stop(void *);", "unknown"}} {
		writeWorkspaceFile(t, root, "new.h", strings.Replace(src, "int stop(void *);", tc.decl, 1))
		r := readUpgrade(t, root, "--target x86_64-windows-msvc", 1)
		if r.Source != nil || len(r.Decisions) != 2 || r.Decisions[0].Status != tc.status || r.Decisions[1].Status != "unknown" || !strings.Contains(r.Decisions[1].Reasons[0], "Parent") {
			t.Fatal(r)
		}
	}
}
