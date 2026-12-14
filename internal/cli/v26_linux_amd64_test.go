package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func writeV26(t *testing.T, root, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func runNativeV26(t *testing.T, root string, id target.ID, want int) {
	t.Helper()
	if id == target.RISCV64LinuxGNU {
		runV25(t, want, "qemu-riscv64", "-cpu", "rv64,v=false", filepath.Join(root, "build", string(id), "native-backend"))
		return
	}
	runV25(t, want, filepath.Join(root, "build/native-backend"))
}

func TestV26Foreign(t *testing.T) {
	root, _ := llvmProject(t)
	for _, file := range []string{"src/main.fy", "bridge.c", "fairy.linux.json"} {
		data, err := os.ReadFile(filepath.Join("../../examples/native_ffi", file))
		if err != nil {
			t.Fatal(err)
		}
		writeV26(t, root, file, string(data))
	}
	llvmCLI(t, root, "lock --native")
	for _, cmd := range []string{"check --backend interpreter", "check --backend native --target riscv64-none-elf"} {
		if code, _, diag := runForTest(strings.Fields(cmd), root); code == 0 || !strings.Contains(diag, "extern") {
			t.Fatal(cmd, diag)
		}
	}
	ir := llvmCLI(t, root, "emit --ir")
	if !strings.Contains(ir, "declare void @update(ptr sret(") || !strings.Contains(ir, "byval(") {
		t.Fatal(ir)
	}
	llvmCLI(t, root, "build --backend c --locked")
	runNativeV26(t, root, target.X8664LinuxGNU, 0)
	for _, id := range targetsV25() {
		opts := " --locked --target " + string(id)
		llvmCLI(t, root, "check --backend native"+opts)
		llvmCLI(t, root, "build --backend native --release --cache"+opts)
		runNativeV26(t, root, id, 0)
	}
	writeV26(t, root, "src/main.fy", `extern C bump(value: borrow *i32)

main() -> i32 {
    var value: i32 = 0
    unsafe {
        bump(edit value as *i32)
    }
    return value
}
`)
	writeV26(t, root, "bridge.c", "#include \"delta.h\"\nvoid bump(int *n){ *n += DELTA; }\n")
	for _, id := range targetsV25() {
		for _, v := range []string{"3", "7"} {
			writeV26(t, root, "delta.h", "#define DELTA "+v+"\n")
			out := llvmCLI(t, root, "build --backend native --cache --target "+string(id))
			if v == "7" && !strings.Contains(out, "reused 1") {
				t.Fatal(out)
			}
			runNativeV26(t, root, id, int(v[0]-'0'))
		}
	}
	writeV26(t, root, "bridge.c", "int other(void){ return 0; }\n")
	if code, _, diag := runForTest(strings.Fields("build --backend native --cache"), root); code == 0 || !strings.Contains(diag, "bump") {
		t.Fatal(diag)
	}
	runNativeV26(t, root, target.X8664LinuxGNU, 7)
}

func TestV26Memory(t *testing.T) {
	const src = `
main() -> i32 {
    var a: i64 = 0
    var b: i64 = 0
    unsafe {
        p := edit a as *i64
        q := edit b as *i64
        *p = 42
        end := ptr_offset(p, 1)
        assert(ptr_distance(p, end) == -1)
        assert(ptr_with_addr(end, ptr_to_addr(p)) == p)
        mem.copy_raw(q, p, 8)
        assert(*q == 42)
        restored := ptr_from_addr@[i64](ptr_to_addr(q))
        assert(*restored == 42)
        var empty: *i64 = null
        mem.copy_raw(empty, empty, 0)
        assert(mem.compare(empty, empty, 0) == 0)
        mem.move(p, p, 8)
        mem.zero(q, 8)
        mem.set(q, 1, 8)
        assert(mem.compare(q, p, 1) == -1)
        bytes := ptr_byte_offset(q, 1)
        mem.write_unaligned@[u32](bytes, 255)
        assert(mem.read_unaligned@[u32](bytes) == 255)
        mem.volatile_write@[i64](p, 99)
        mem.compiler_barrier()
        assert(mem.volatile_read@[i64](p) == 99)
        assert(mem.byte_swap@[u32](1) == 16777216)
    }
    return 0
}
`
	root, _ := sourceV25(t, src, target.X8664LinuxGNU)
	llvmCLI(t, root, "build --backend c")
	runNativeV26(t, root, target.X8664LinuxGNU, 0)
	ir := llvmCLI(t, root, "emit --ir")
	for _, op := range []string{"load volatile i64", "store volatile i64", "align 1", "llvm.memmove", "llvm.memcpy", "llvm.bswap", "fence syncscope"} {
		if !strings.Contains(ir, op) {
			t.Fatal(op)
		}
	}
	for _, id := range targetsV25() {
		for _, opts := range []string{"", " --release --cache"} {
			llvmCLI(t, root, "build --backend native --target "+string(id)+opts)
			runNativeV26(t, root, id, 0)
		}
	}
	for _, bad := range []string{"mem.copy_raw(p, p, count())", "mem.copy_raw(empty, p, count())", "write(empty)"} {
		writeV26(t, root, "src/main.fy", "count() -> usize { return 1 }\nwrite(p: *i64) { unsafe { mem.volatile_write@[i64](p, 1) } }\n"+strings.Replace(src, "mem.copy_raw(empty, empty, 0)", bad, 1))
		for _, backend := range []string{"c", "native"} {
			llvmCLI(t, root, "build --release --backend "+backend)
			cmd := exec.Command(filepath.Join(root, "build/native-backend"))
			cmd.Dir = root
			if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGABRT {
				t.Fatalf("%s %s: %v", backend, bad, err)
			}
		}
	}
}
