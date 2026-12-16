package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV220AArch64(t *testing.T) {
	root, _ := llvmProject(t)
	const flags = " --target aarch64-linux-gnu"
	ir := llvmCLI(t, root, "emit --ir"+flags)
	if !strings.Contains(ir, "aarch64-linux-gnu") {
		t.Fatal(ir)
	}
	asm := llvmCLI(t, root, "inspect --function fib --asm --registers"+flags)
	if !strings.Contains(asm, "w0") {
		t.Fatal(asm)
	}
	if os.Getenv("FAIRYC_ARM64") == "1" {
		llvmCLI(t, root, "build --backend native --release"+flags)
		runV25(t, 42, "qemu-aarch64", filepath.Join(root, "build/aarch64-linux-gnu/native-backend"))
	}
}
