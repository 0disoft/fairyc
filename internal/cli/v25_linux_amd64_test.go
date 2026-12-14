package cli

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/cruntime"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

func runV25(t *testing.T, want int, cmd string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, cmd, args...)
	out, err := c.CombinedOutput()
	if c.ProcessState == nil || c.ProcessState.ExitCode() != want || len(out) != 0 {
		t.Fatalf("%s %v expected %d: %v %s", cmd, args, want, err, out)
	}
}

func sourceV25(t *testing.T, src string, id target.ID) (string, loweredWorkspace) {
	t.Helper()
	root, _ := llvmProject(t)
	if err := os.WriteFile(filepath.Join(root, "src/main.fy"), []byte(src+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var diag bytes.Buffer
	w, code := lowerWorkspaceExecutable(root, false, workspaceCompilePolicy{stableDiagnostics: true, selection: id}, "differential", &diag)
	if code != 0 {
		t.Fatalf("lower: %s", diag.String())
	}
	return root, w
}

func differentialV25(t *testing.T, src string, want int, trap string) {
	t.Helper()
	root, w := sourceV25(t, src, target.X8664LinuxGNU)
	p := w.program
	if err := backend.Check(p, backend.Interpreter, target.X8664LinuxGNU); err != nil {
		t.Fatal(err)
	}
	result, err := interpreter.Execute(p, w.entryName)
	if err != nil || result.TrapCategory != trap || trap == "" && (result.Kind != interpreter.OutcomeReturn || int(result.Value) != want) || len(result.Stdout)+len(result.Stderr) != 0 {
		t.Fatalf("interpreter: %+v %v", result, err)
	}
	c, err := cbackend.Emit(p, w.entryName, cbackend.Stage0Profile())
	if err != nil {
		t.Fatal(err)
	}
	rt, err := cruntime.ScalarSource(cruntime.NativeTrapExitBase)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"unit.c": c.Source, "rt.c": rt} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(root, "prog")
	for _, cc := range []string{"gcc", "clang"} {
		runV25(t, 0, cc, "-std=c11", "-O2", filepath.Join(root, "unit.c"), filepath.Join(root, "rt.c"), "-o", exe)
		runV25(t, want, exe)
	}
	for _, id := range targetsV25() {
		m, err := llvmbackend.Generate(p, w.entryName, id)
		if err != nil {
			t.Fatal(err)
		}
		output, err := cdriver.LLVM(t.Context(), m, "build", cdriver.LLVMOptions{Release: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, output.Image, 0700); err != nil {
			t.Fatal(err)
		}
		if id == target.X8664LinuxGNU {
			runV25(t, want, exe)
		} else {
			runV25(t, want, "qemu-riscv64", "-cpu", "rv64,v=false", exe)
		}
	}
}
func targetsV25() []target.ID {
	ids := []target.ID{target.X8664LinuxGNU}
	if os.Getenv("FAIRYC_V25_RV64") == "1" {
		ids = append(ids, target.RISCV64LinuxGNU)
	}
	return ids
}

// Independent integer oracles, batched to amortize real compiler invocations.
// Replay any batch with -run TestV25Differential/batch_N.
func TestV25Differential(t *testing.T) {
	for batch := 0; batch < 16; batch++ {
		t.Run(fmt.Sprintf("batch_%02d", batch), func(t *testing.T) {
			r := rand.New(rand.NewPCG(25, uint64(batch)))
			var s strings.Builder
			s.WriteString(`@layout(C)
struct Pair {
    x: i32
    y: i32
}
plus(p: Pair) -> i32 { return p.x + p.y }
index(a: i32, b: i32, i: usize) -> i32 {
    data: [2]i32 = [a, b]
    return data[i]
}
lanes(a: i32, b: i32, i: usize) -> i32 {
    v := simd.add(simd.splat_i32x4(a), simd.splat_i32x4(b))
    return simd.extract(v, i)
}
main() -> i32 {
`)
			for i := 0; i < 64; i++ {
				a, b := r.IntN(20001)-10000, r.IntN(9999)+1
				var expr string
				var want int
				switch i % 8 {
				case 0:
					expr = fmt.Sprintf("plus(Pair { x: %d, y: %d })", a, b)
					want = a + b
				case 1:
					k := r.IntN(2)
					expr = fmt.Sprintf("index(%d, %d, %d)", a, b, k)
					want = []int{a, b}[k]
				case 2:
					k := r.IntN(6)
					expr = fmt.Sprintf("lanes(%d, %d, %d)", a, b, k)
					if k < 4 {
						want = a + b
					}
				case 3:
					expr = fmt.Sprintf("(%d * %d)", a, b)
					want = a * b
				case 4:
					expr = fmt.Sprintf("(%d / %d)", a, b)
					want = a / b
				case 5:
					expr = fmt.Sprintf("(%d %% %d)", a, b)
					want = a % b
				case 6:
					expr = fmt.Sprintf("(%d >> %d)", a, b%13)
					want = a >> (b % 13)
				case 7:
					expr = fmt.Sprintf("(%d << %d)", a, b%13)
					want = a << (b % 13)
				}
				fmt.Fprintf(&s, "    assert(%s == %d)\n", expr, want)
			}
			fmt.Fprintf(&s, "    return %d\n}", batch+1)
			differentialV25(t, s.String(), batch+1, "")
		})
	}
}
func TestV25Traps(t *testing.T) {
	for _, tc := range []struct {
		expr, trap string
		status     int
	}{
		{"2147483647 + x", "integer-overflow", 130}, {"42 / (x - 1)", "division-by-zero", 131}, {"-2147483648 / -x", "signed-division-overflow", 132}, {"x << 32", "invalid-shift", 133}, {"x << 31", "integer-overflow", 130},
	} {
		t.Run(tc.trap, func(t *testing.T) {
			differentialV25(t, "f(x: i32) -> i32 { return "+tc.expr+" }\nmain() -> i32 { return f(1) }", tc.status, tc.trap)
		})
	}
	differentialV25(t, "main() { assert(false) }", 134, "assertion-failed")
	differentialV25(t, "at(i: usize) -> i32 {\n    data: [2]i32 = [1, 2]\n    return data[i]\n}\nmain() -> i32 { return at(2) }", 129, "bounds")
}

func TestV25Preflight(t *testing.T) {
	root, _ := llvmProject(t)
	llvmCLI(t, root, "lock")
	for _, k := range []string{"c", "native", "interpreter"} {
		llvmCLI(t, root, "check --backend "+k+" --locked")
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatal("check created build products")
	}
	report := llvmCLI(t, root, "doctor --target riscv64-linux-gnu --json")
	if !strings.Contains(report, `"preview":true`) {
		t.Fatal(report)
	}
	code, _, _ := runForTest(strings.Fields("check --backend c --target riscv64-none-elf"), root)
	if code == 0 {
		t.Fatal("admitted C bare metal")
	}
	data, err := os.ReadFile("../../examples/hardware/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src/main.fy"), data, 0600); err != nil {
		t.Fatal(err)
	}
	llvmCLI(t, root, "check --backend c")
	for _, cmd := range []string{"check --backend native", "build --backend native", "check --backend interpreter"} {
		code, _, diag := runForTest(strings.Fields(cmd), root)
		// LLVM now lowers the atomics. Slice and thread operations still
		// require C, while the interpreter must reject both raw atomics.
		if code == 0 || strings.Contains(cmd, "interpreter") && (!strings.Contains(diag, "atomic::load.acquire") || !strings.Contains(diag, "atomic::store.release")) || !strings.Contains(cmd, "interpreter") && (!strings.Contains(diag, "thread::sum") || !strings.Contains(diag, "simd::sum") || strings.Contains(diag, "atomic::")) {
			t.Fatalf("%s: %s", cmd, diag)
		}
	}
}

func TestV25RecordInterop(t *testing.T) {
	src, err := os.ReadFile("../../examples/abi_records/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	program := strings.Replace(string(src), "main() -> i32 {", `spill(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64, g: i64, p: Packet) -> Packet {
    return Packet { header: p.header, time: a + b + c + d + e + f + g + p.time }
}

main() -> i32 {`, 1)
	program = strings.Replace(program, "return 0", `assert(spill(1, 2, 3, 4, 5, 6, 7, packet).time == 69)
    assert(result.values[1] == 9)
    return 0`, 1)
	for _, id := range targetsV25() {
		t.Run(string(id), func(t *testing.T) {
			root, w := sourceV25(t, program, id)
			m, err := llvmbackend.Generate(w.program, w.entryName, id)
			if err != nil {
				t.Fatal(err)
			}
			names := map[string]string{}
			var entry []llvmbackend.Unit
			for _, u := range m.Units {
				_, name, _ := strings.Cut(u.Name, "::main::")
				names[name] = u.Symbol
				if u.Symbol == "main" {
					entry = append(entry, u)
				}
			}
			if len(entry) != 1 || len(names) != 4 {
				t.Fatal(names)
			}
			prefix := fmt.Sprintf(`#include <stdint.h>
typedef struct { uint32_t id; uint16_t flags,length; } Header;
typedef struct { Header header; int64_t time; } Packet;
typedef struct { Packet packet; int32_t values[2]; } Envelope;
extern Packet stamp(Packet) __asm__("%s");
extern Envelope update(Envelope) __asm__("%s");
extern Packet spill(int64_t,int64_t,int64_t,int64_t,int64_t,int64_t,int64_t,Packet) __asm__("%s");
`, names["stamp"], names["update"], names["spill"])
			caller := `int __wrap_main(void) {
  Envelope e = {{{17,3,2},41},{7,9}};
  Packet p = stamp(e.packet);
  if (p.time != 42 || p.header.flags != 3 || p.header.length != 2) return 1;
  Envelope r = update(e);
  if (r.values[0]!=7 || r.values[1]!=9 || r.packet.time!=42 || r.packet.header.id!=17) return 2;
  return spill(1,2,3,4,5,6,7,e.packet).time == 69 ? 0 : 3;
}`
			callee := `Packet stamp(Packet p){p.time++;return p;}
Envelope update(Envelope e){ e.packet=stamp(e.packet);return e; }
Packet spill(int64_t a,int64_t b,int64_t c,int64_t d,int64_t e,int64_t f,int64_t g,Packet p){
 p.time+=a+b+c+d+e+f+g;return p;
}`
			for _, reverse := range []bool{false, true} {
				units, source := m.Units, caller
				args := []string{"-O2"}
				if reverse {
					units, source = entry, callee
				} else {
					args = append(args, "-Wl,--wrap=main")
				}
				ir, c, obj, exe := filepath.Join(root, "unit.ll"), filepath.Join(root, "probe.c"), filepath.Join(root, "unit.o"), filepath.Join(root, "probe")
				if err := os.WriteFile(ir, []byte(m.IR(units)), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(c, []byte(prefix+source), 0600); err != nil {
					t.Fatal(err)
				}
				clang := []string{"-Wno-override-module", "--target=" + string(id), "-O2", "-c", ir, "-o", obj}
				gcc := "gcc"
				if id == target.RISCV64LinuxGNU {
					gcc = "riscv64-linux-gnu-gcc"
					args = append(args, "-static", "-march=rv64gc", "-mabi=lp64d")
					clang = append(clang, "-march=rv64gc", "-mabi=lp64d")
				}
				runV25(t, 0, "clang", clang...)
				runV25(t, 0, gcc, append(args, c, obj, "-o", exe)...)
				if id == target.RISCV64LinuxGNU {
					runV25(t, 0, "qemu-riscv64", "-cpu", "rv64,v=false", exe)
				} else {
					runV25(t, 0, exe)
				}
			}
		})
	}
}
