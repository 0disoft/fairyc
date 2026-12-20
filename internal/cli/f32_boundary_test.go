package cli

import (
	"strings"
	"testing"
)

func TestV313F32Restrictions(t *testing.T) {
	root := boundaryProject(t, "v3")
	for _, tc := range []struct{ src, reason string }{
		{"const X: i32 = 2147483648.0 as i32", "E4303"},
		{"const X: u32 = -1.0 as u32", "E4303"},
		{"const X: i32 = (0.0 / 0.0) as i32", "E4303"},
		{"const X: f32 = 1.0 / 0.0", "E4303"},
		{"f(x: f64) -> f64 { return x + x }", "checked arithmetic on f64"},
		{"f(x: f32) -> f32 { return x % x }", "checked division on f32"},
		{"f(x: f32) -> f32 { return x + 1 }", "E1006"},
	} {
		putBoundary(t, root, tc.src+"\nmain() -> i32 { return 0 }\n")
		if code, _, msg := runForTest([]string{"check"}, root); code == ExitSuccess || !strings.Contains(msg, tc.reason) {
			t.Fatalf("%s: %d %s", tc.src, code, msg)
		}
	}
}
