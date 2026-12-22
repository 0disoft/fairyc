package cli

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV46EngineMath(t *testing.T) {
	src, err := os.ReadFile("../../examples/engine_math/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	root := executionProject(t, "", string(src))
	if c, out, msg := runForTest([]string{"lock"}, root); c != 0 {
		t.Fatal(c, out, msg)
	}
	for _, tc := range []struct {
		target, layout, fn, flag string
		vector                   bool
	}{
		{"x86_64-linux-gnu", "soa", "integrate", "", true},
		{"x86_64-linux-gnu", "soa", "transform", "--scalar", false},
		{"x86_64-linux-gnu", "aos", "integrate", "--simd128", false},
		{"wasm32-unknown-emscripten", "soa", "transform", "", false},
		{"wasm32-unknown-emscripten", "soa", "transform", "--simd128", true},
		{"wasm32-unknown-emscripten", "soa", "integrate", "--simd128", true},
	} {
		t.Run(tc.target+tc.layout+tc.fn+tc.flag, func(t *testing.T) {
			args := strings.Fields("experimental emit-batch --locked --target " + tc.target + " --layout " + tc.layout + " --export main::" + tc.fn + " " + tc.flag)
			if c, out, msg := runForTest(args, root); c != 0 {
				t.Fatal(c, out, msg)
			}
			suffix := strings.TrimPrefix(tc.flag, "-")
			z, err := zip.OpenReader(filepath.Join(root, "build", "batch", tc.target+"-"+tc.layout+suffix+".zip"))
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			code, err := fs.ReadFile(z, "batch.c")
			if err != nil {
				t.Fatal(err)
			}
			header, err := fs.ReadFile(z, "batch.h")
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(header, []byte("#define FY_BATCH_LANES 4")) != tc.vector || bytes.Contains(code, []byte("#define FY_VECTOR_ROWS 1")) != tc.vector {
				t.Fatal("wrong dispatch", tc)
			}
		})
	}
	if c, _, msg := runForTest(strings.Fields("experimental emit-batch --layout soa --target x86_64-linux-gnu --export main::integrate --simd128 --scalar"), root); c == 0 || !strings.Contains(msg, "choose either") {
		t.Fatal(c, msg)
	}
}

func TestV46FallibleBatchStaysScalar(t *testing.T) {
	data, err := os.ReadFile("../../examples/batch/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	root := executionProject(t, "", string(data))
	for _, fn := range []string{"move_row", "checked_row", "cull", "cull3"} {
		if c, out, msg := runForTest(strings.Fields("experimental emit-batch --target x86_64-linux-gnu --layout soa --simd128 --export main::"+fn), root); c != 0 {
			t.Fatal(c, out, msg)
		}
		z, err := zip.OpenReader(filepath.Join(root, "build/batch/x86_64-linux-gnu-soa-simd128.zip"))
		if err != nil {
			t.Fatal(err)
		}
		header, err := fs.ReadFile(z, "batch.h")
		z.Close()
		if err != nil || !bytes.Contains(header, []byte("#define FY_BATCH_LANES 1")) {
			t.Fatal(fn, err)
		}
	}
}
