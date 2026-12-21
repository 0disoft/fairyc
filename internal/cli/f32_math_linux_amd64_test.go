package cli

import (
	"os"
	"testing"
)

func TestV313F32Math(t *testing.T) {
	src, err := os.ReadFile("../../examples/f32_math/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	differentialV25(t, string(src), 42, "")
}

func TestV313F32Traps(t *testing.T) {
	for _, expr := range []string{
		"(0.0 / 0.0) as i32", "(1.0 / 0.0) as i32", "(-1.0 / 0.0) as i32",
		"(0.0 / 0.0) as u32", "(1.0 / 0.0) as u32", "(-1.0 / 0.0) as u32",
		"2147483648.0 as i32", "-2147483904.0 as i32", "4294967296.0 as u32", "-1.0 as u32",
	} {
		t.Run(expr, func(t *testing.T) {
			differentialV25(t, "main() -> i32 { x := "+expr+"\n assert(x == 0)\n return 0 }", 130, "integer-overflow")
		})
	}
}
