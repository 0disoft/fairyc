package cli

import (
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"strings"
	"testing"
)

const assemblyProgram = `module main;

fn i32 main() {
    var i32 result=0;
    var i32 cell=0;
    let source=21;
    var u32 word=0x12345678;
    var i64 wide=3;
    let i64 factor=5;
    unsafe {
        asm {target x86_64; instruction "mov {source}, {result}"; in reg source; out reg result;}
        asm {target x86_64; instruction "add {source}, {result}"; inout reg result; in reg source; clobber cc; clobber rax;}
        asm {target x86_64; instruction "bswap {word}"; inout reg word;}
        asm {target x86_64; instruction "imul {factor}, {wide}"; in reg factor; inout reg wide; clobber cc;}
        assert(word==0x78563412 && wide==15 && result==42);
        let p=ref mut cell as ptr mut i32;
        asm {target x86_64; instruction "mov {result}, ({p})"; in reg result; in reg p; memory write;}
        result=0;
        asm {target x86_64; instruction "mfence"; memory barrier;}
        asm {target x86_64; instruction "mov ({p}), {result}"; in reg p; out reg result; memory read;}
        asm {target x86_64; instruction "pause";}
    }
    assert(cell==42);
    return result;
}`

func TestAssemblyNative(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, assemblyProgram)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
	code, unit, diag := runForTest([]string{"experimental", "emit-workspace-c", "--target", "x86_64-linux-gnu", "--locked"}, root)
	if code != 0 || diag != "" || strings.Count(unit, "__asm__ __volatile__") != 8 || strings.Count(unit, `"memory"`) != 3 || !strings.Contains(unit, `"bswap %0 # fairyc"`) || !strings.Contains(unit, `"cc", "rax"`) {
		t.Fatalf("unexpected output: %d %s %s", code, diag, unit)
	}
}

func TestAssemblyUnsupportedBackends(t *testing.T) {
	checked, err := workspacecompiler.Check(checkedIntegerConversionWorkspace(t, assemblyProgram))
	if err != nil || !checked.Verified {
		t.Fatalf("check: %v %+v", err, checked.Semantic.Diagnostics)
	}
	entry := tokenScannerEntry(t, checked)
	if _, err := interpreter.Execute(checked.MIR, entry); err == nil || !strings.Contains(err.Error(), "inline assembly") {
		t.Fatalf("interpreter: %v", err)
	}
	if _, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0WindowsMSVCProfile()); err == nil || !strings.Contains(err.Error(), "inline assembly") {
		t.Fatalf("MSVC: %v", err)
	}
}

func TestAssemblyOperandOrderAndWraparound(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;

fn i32 main() {
    let i64 delta = 3;
    var i64 wide = 4294967301;
    let u32 one = 1;
    var u32 word = 0;
    var i32 minimum = -2147483648;
    unsafe {
        asm {target x86_64; instruction "sub {delta}, {wide}"; inout reg wide; in reg delta; clobber cc;}
        assert(wide == 4294967298 && delta == 3);
        asm {target x86_64; instruction "sub {one}, {word}"; in reg one; inout reg word; clobber cc;}
        assert(word == 0xffffffff && one == 1);
        asm {target x86_64; instruction "add {one}, {word}"; inout reg word; in reg one; clobber cc;}
        assert(word == 0);
        asm {target x86_64; instruction "neg {minimum}"; inout reg minimum; clobber cc;}
        assert(minimum == -2147483648);
    }
    return 0;
}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 0)
}
