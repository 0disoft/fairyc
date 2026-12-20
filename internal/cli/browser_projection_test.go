package cli

import (
	"os"
	"strings"
	"testing"
)

func TestV314BrowserProjection(t *testing.T) {
	src, err := os.ReadFile("../../examples/webgpu_projection/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	root := boundaryProject(t, "v3")
	t.Setenv("PATH", t.TempDir())
	flags := "experimental build-lib --target wasm32-unknown-emscripten --cc emcc --f32-bits --export main::screen_x=fairy_x --export main::screen_y=fairy_y --export main::bearing=fairy_bearing --export main::distance=fairy_distance --output build/math.zip"
	putBoundary(t, root, string(src))
	if code, out, msg := runForTest(strings.Fields(flags), root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, "require emcc") {
		t.Fatal(code, out, msg)
	}
	for _, name := range []string{"other", "sinf", "atan2f", "sqrtf", "cosf"} {
		body := strings.ReplaceAll("extern C NAME(x: i32) -> i32\nexport test_call(x: i32) -> i32 { return unsafe { NAME(x) } }\n", "NAME", name)
		putBoundary(t, root, body)
		args := strings.Fields("experimental build-lib --target wasm32-unknown-emscripten --cc emcc --f32-bits --export main::test_call=fairy_test --output build/math.zip")
		if code, out, msg := runForTest(args, root); code != ExitBuildFailure || out != "" || !strings.Contains(msg, "extern "+name) {
			t.Fatal(name, code, out, msg)
		}
	}
}
