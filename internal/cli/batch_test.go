package cli

import (
	"archive/zip"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV43BatchPlan(t *testing.T) {
	data, err := os.ReadFile("../../examples/batch/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	root := executionProject(t, "", string(data))
	t.Setenv("PATH", t.TempDir())
	for _, target := range []string{"x86_64-linux-gnu", "x86_64-windows-msvc", "wasm32-unknown-emscripten"} {
		for _, mode := range []string{"aos", "soa"} {
			t.Run(target+"-"+mode, func(t *testing.T) {
				args := strings.Fields("experimental emit-batch --export main::cull --target " + target + " --layout " + mode)
				if code, out, msg := runForTest(args, root); code != 0 {
					t.Fatal(code, out, msg)
				}
				z, err := zip.OpenReader(filepath.Join(root, "build", "batch", target+"-"+mode+".zip"))
				if err != nil {
					t.Fatal(err)
				}
				defer z.Close()
				for _, file := range []string{"batch.c", "batch.h", "batch.json"} {
					if info, err := fs.Stat(z, file); err != nil || info.Size() == 0 {
						t.Fatal(file, err)
					}
				}
				if _, err = fs.Stat(z, "batch.mjs"); (err == nil) != (target == "wasm32-unknown-emscripten") {
					t.Fatal("binding", err)
				}
				raw, err := fs.ReadFile(z, "batch.json")
				if err != nil {
					t.Fatal(err)
				}
				var p struct {
					Schema, Target, Layout, Overlap, OffsetMultiplier string
					Capacity                                          int
					Input, Output                                     struct {
						StrideBytes, AlignmentBytes int
						Fields                      []struct {
							Name, Element                  string
							Length, OffsetBytes, StepBytes int
						}
					}
				}
				if err = json.Unmarshal(raw, &p); err != nil {
					t.Fatal(err)
				}
				if p.Schema != "fairyc.batch/v3" || p.Target != target || p.Layout != mode || p.Capacity != 65536 || p.Overlap != "disjoint" || p.Input.StrideBytes != 16 || p.Input.AlignmentBytes != 4 || p.Output.StrideBytes != 8 || len(p.Input.Fields) != 2 || len(p.Output.Fields) != 2 {
					t.Fatal(string(raw))
				}
				f := p.Input.Fields[1]
				if f.Name != "high" || f.Element != "f32" || f.Length != 2 || f.OffsetBytes != 8 || p.Output.Fields[0].Name != "status" {
					t.Fatal(string(raw))
				}
				if mode == "soa" && (f.StepBytes != 8 || p.OffsetMultiplier != "count") || mode == "aos" && (f.StepBytes != 16 || p.OffsetMultiplier != "one") {
					t.Fatal(string(raw))
				}
			})
		}
	}
}

func TestV43BatchRejections(t *testing.T) {
	const cmd = "experimental emit-batch --target wasm32-unknown-emscripten --export main::run --layout "
	for _, tc := range []struct{ src, layout, want string }{
		{"export run(x: i32) -> i32 { return x }", "aos", "record input and output"},
		{"export struct R { x: u32 }\nexport run(x: R) -> R { return x }", "soa", "status: u32"},
		{"export struct R { status: u32\n addr: usize }\nexport run(x: R) -> R { return x }", "aos", "fixed-width"},
		{"export run(x: i32) -> i32 { return x }", "packed", "expected --layout"},
	} {
		root := executionProject(t, "", tc.src+"\n")
		if c, out, msg := runForTest(strings.Fields(cmd+tc.layout), root); c == 0 || !strings.Contains(msg, tc.want) {
			t.Fatal(c, out, msg, tc.want)
		}
		if _, err := os.Stat(filepath.Join(root, "build", "batch")); !os.IsNotExist(err) {
			t.Fatal("published rejected batch", err)
		}
	}
}

func TestV48Frame(t *testing.T) {
	data, err := os.ReadFile("../../examples/frame/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	root := executionProject(t, "", string(data))
	const cmd = "experimental emit-batch --export main::advance --layout soa --target "
	for _, id := range []string{"x86_64-linux-gnu", "wasm32-unknown-emscripten"} {
		if c, out, msg := runForTest(strings.Fields(cmd+id+" --workers 4"), root); c != 0 {
			t.Fatal(c, out, msg)
		}
		z, err := zip.OpenReader(filepath.Join(root, "build", "batch", id+"-soa-w4.zip"))
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		for _, name := range []string{"batch.c", "batch.h", "batch.json", "worker.mjs", "frame.mjs"} {
			raw, err := fs.ReadFile(z, name)
			web := strings.HasPrefix(id, "wasm")
			if !web && strings.HasSuffix(name, ".mjs") {
				if err == nil {
					t.Fatal(name)
				}
				continue
			}
			if err != nil || len(raw) == 0 || strings.Contains(string(raw), "__CUTS__") || strings.Contains(string(raw), "__PLAN__") {
				t.Fatal(name, err)
			}
			if name == "batch.h" && strings.Contains(string(raw), "fy_frame_run") == web {
				t.Fatal(id)
			}
		}
	}
	for _, args := range []string{"x86_64-linux-gnu --workers 3", "x86_64-linux-gnu --workers 0", "x86_64-windows-msvc --workers 4"} {
		if c, _, msg := runForTest(strings.Fields(cmd+args), root); c == 0 || !strings.Contains(msg, "--workers") {
			t.Fatal(args, c, msg)
		}
	}
	irq := executionProject(t, "kernel.irq", "export struct P { status: u32 }\nexport tick(p: P) -> P { return p }")
	if c, _, msg := runForTest(strings.Fields(strings.Replace(cmd, "advance", "tick", 1)+"x86_64-linux-gnu --workers 2"), irq); c == 0 || !strings.Contains(msg, "frame workers unavailable") {
		t.Fatal(c, msg)
	}
}
