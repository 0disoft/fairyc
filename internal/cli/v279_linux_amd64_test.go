package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestV279Auto(t *testing.T) {
	root, _ := llvmProject(t)
	if s := llvmCLI(t, root, "inspect --compatibility --json"); !strings.Contains(s, `"compatible":true`) {
		t.Fatal(s)
	}
	llvmCLI(t, root, "build --backend auto --release")
	llvmStatus(t, filepath.Join(root, "build/native-backend"), 42)
	writeV26(t, root, "src/main.fy", "main() -> i32 { return missing() }")
	if code, _, msg := runForTest(strings.Fields("build --backend auto"), root); code == 0 || strings.Contains(msg, "auto selected C") {
		t.Fatal(code, msg)
	}
}
