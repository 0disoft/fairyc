package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/target"
)

func TestV28Generic(t *testing.T) {
	root, _ := llvmProject(t)
	for _, name := range []string{"main.fy", "storage.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/hardware_generic/src", name))
		if err != nil {
			t.Fatal(err)
		}
		writeV26(t, root, "src/"+name, string(data))
	}
	llvmCLI(t, root, "lock")
	llvmCLI(t, root, "check --locked --cache")
	text := llvmCLI(t, root, "emit --mir")
	if strings.Count(text, `"Name":"fyv2_6_Buffer_3_i32_1_2"`) != 1 || !strings.Contains(text, `"Source":"storage.fy"`) {
		t.Fatal(text)
	}
	for _, kind := range []string{"c", "native"} {
		llvmCLI(t, root, "build --release --backend "+kind)
		runNativeV26(t, root, target.X8664LinuxGNU, 0)
	}
	writeV26(t, root, "src/storage.fy", `export struct Vertex { export x: i32 }
export struct Holder[T, const N: usize] { export data: [N]T }
`)
	const src = `use storage
main() -> i32 {
    v := storage.Holder[storage.Vertex, 1 + 1] { data: [storage.Vertex { x: 3 }, storage.Vertex { x: 4 }] }
    return 0
}
`
	writeV26(t, root, "src/main.fy", src)
	llvmCLI(t, root, "build --backend c")
	for _, bad := range []string{"0", "4097", "1 / 0", "18446744073709551615 + 2"} {
		writeV26(t, root, "src/main.fy", strings.Replace(src, "1 + 1", bad, 1))
		if code, _, _ := runForTest([]string{"check"}, root); code == 0 {
			t.Fatal("invalid dimension", bad)
		}
	}
}

func TestV28Vector(t *testing.T) {
	differentialV25(t, `
main() -> i32 {
    a: vec[8, f32] = simd.splat(2.0)
    b: vec[8, f32] = simd.splat(3.0)
    c := a * b + a
    mask := simd.greater(c, b)
    result := simd.select(mask, c, b)
    assert(simd.extract(result, 3) == 8.0)
    assert(simd.reduce_add(result) == 64.0)
    d: vec[2, f64] = simd.splat(1.25)
    assert(simd.reduce_add(d) == 2.5)
    return 0
}
`, 0, "")
}
func TestV28Atomic(t *testing.T) {
	const src = `
main() -> i32 {
    var counter := atomic.new(0)
    assert(atomic.fetch_add(edit counter, 42, relaxed) == 0)
    assert(atomic.load(view counter, acquire) == 42)
    assert(atomic.compare_exchange(edit counter, 42, 7, acq_rel, acquire))
    var wide: usize = atomic.new(5)
    atomic.store(edit wide, 12, release)
    assert(atomic.exchange(edit wide, 2, seq_cst) == 12)
    var big: u64 = atomic.new(1)
    atomic.store(edit big, 2, release)
    var bits: u64 = 0
    var address: *i32 = null
    var word: u32 = 0
    unsafe {
        p := edit word as *u32
        atomic.store(p, 5, release)
        assert(atomic.load(p, acquire) == 5)
        r := edit bits as *u64
        atomic.store(r, 10, release)
        assert(atomic.load(r, acquire) == 10)
        pp := edit address as **i32
        atomic.store(pp, null, release)
        assert(atomic.load(pp, acquire) == null)
        atomic.fence(seq_cst)
    }
    return 0
}
`
	root, _ := sourceV25(t, src, target.X8664LinuxGNU)
	ir := llvmCLI(t, root, "emit --ir")
	for _, op := range []string{"atomicrmw add", "monotonic", "load atomic", "store atomic", "cmpxchg", "acq_rel acquire", "fence seq_cst", "store atomic ptr", "store atomic i64"} {
		if !strings.Contains(ir, op) {
			t.Fatal(op, ir)
		}
	}
	for _, id := range targetsV25() {
		for _, kind := range []string{"c", "native"} {
			llvmCLI(t, root, "build --release --backend "+kind+" --target "+string(id))
			runNativeV26(t, root, id, 0)
		}
	}
	for _, bad := range []string{"counter = 1", "x := counter", "x := edit counter", "atomic.store(view counter, 1, release)", "atomic.load(view counter, release)"} {
		writeV26(t, root, "src/main.fy", strings.Replace(src, "return 0", bad+"\n    return 0", 1))
		if code, _, diag := runForTest([]string{"check"}, root); code == 0 || !strings.Contains(diag, "atomic") {
			t.Fatalf("%s: %d %s", bad, code, diag)
		}
	}
}

func TestV28Dispatch(t *testing.T) {
	const src = `
@cpu(avx2)
x86(x: i32) -> i32 {
    return x + 1
}

@cpu(rvv)
rv(x: i32) -> i32 {
    return x + 2
}

main() -> i32 {
    if cpu.has(avx2) {
        assert(x86(41) == 42)
    }
    if cpu.has(rvv) {
        assert(rv(40) == 42)
    }
    var x: f32 = 4.0
    unsafe {
        p := edit x as *f32
        simd.scale_f32(p, 1, 2.5)
    }
    assert(x == 10.0)
    return 0
}
`
	root, _ := sourceV25(t, src, target.X8664LinuxGNU)
	for _, id := range targetsV25() {
		for _, kind := range []string{"native", "c"} {
			llvmCLI(t, root, "build --release --backend "+kind+" --target "+string(id))
			runNativeV26(t, root, id, 0)
		}
	}
	// The actual dispatched helper must handle an odd tail at different VLENs.
	writeV26(t, root, "probe.c", cbackend.NativeHardwareSupport(true)+`
int main(void){
 float x[1032];
 for (int i=0;i<1032;i++) x[i]=(float)i;
 fy_scale_f32(x,1031,2.5f);
 for (int i=0;i<1031;i++) if(x[i]!=i*2.5f)return 1;
 if(x[1031]!=1031)return 2;
 return fy_cpu_has_rvv()?7:0;
}
`)
	exe := filepath.Join(root, "probe")
	if os.Getenv("FAIRYC_V25_RV64") == "1" {
		runV25(t, 0, "riscv64-linux-gnu-gcc", "-static", "-march=rv64gc", "-mabi=lp64d", "-O3", filepath.Join(root, "probe.c"), "-o", exe)
		runV25(t, 0, "qemu-riscv64", "-cpu", "rv64,v=false", exe)
		for _, width := range []string{"128", "256", "512"} {
			runV25(t, 7, "qemu-riscv64", "-cpu", "rv64,v=true,vlen="+width+",vext_spec=v1.0", exe)
		}
	}
}
