package cli

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Keep the browser fixture tied to verified Fairy arithmetic even on hosts
// without an SDK. The WebGPU readback itself is checked by verify.mjs.
func TestV310MoveXFrame(t *testing.T) {
	const dir = "../../examples/webgpu_move_x/"
	source, err := os.ReadFile(dir + "src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dir + "expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		First, Last1000 string
		Delta           int32
	}
	if err = json.Unmarshal(data, &expected); err != nil || expected.Delta != -3 {
		t.Fatal(expected, err)
	}
	root := boundaryProject(t, "v3")
	for _, tc := range []struct {
		x, delta, want, y int32
		record            string
	}{
		{10, expected.Delta, 7, 20, expected.First},
		{51, expected.Delta, 48, 4, expected.Last1000},
		{2147483647, 1, 0, 0, ""},
	} {
		putBoundary(t, root, string(source)+fmt.Sprintf("\nmain() -> i32 { return move_x_v1(%d, %d) }\n", tc.x, tc.delta))
		w, err := workspaceloader.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		r, err := workspacecompiler.CheckForTarget(w, target.Wasm32Emscripten)
		if err != nil || !r.Verified {
			t.Fatal(err, r.Semantic.Diagnostics, r.Semantic.Unsupported)
		}
		id, err := w.RootPackageID()
		if err != nil {
			t.Fatal(err)
		}
		out, err := interpreter.Execute(r.MIR, hir.QualifiedModulePath(id, "main")+"::main")
		if err != nil {
			t.Fatal(err)
		}
		if tc.x == 2147483647 {
			if out.Kind != interpreter.OutcomeTrap || out.TrapCategory != "integer-overflow" {
				t.Fatal(out)
			}
			continue
		}
		if out.Kind != interpreter.OutcomeReturn || out.Value != tc.want {
			t.Fatal(tc, out)
		}
		var bytes []byte
		for _, n := range []int32{out.Value, tc.y, 8, 8} {
			bytes = binary.LittleEndian.AppendUint32(bytes, uint32(n))
		}
		if got := hex.EncodeToString(bytes); got != strings.ReplaceAll(tc.record, " ", "") {
			t.Fatal(got, tc.record)
		}
	}
}
