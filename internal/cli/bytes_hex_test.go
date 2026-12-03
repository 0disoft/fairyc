package cli

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func TestBytesDecodeLowerHex(t *testing.T) {
	const source = `module main;
import std::bytes as bytes;

fn void success(ref u8[] source, ref mut u8[] output, usize expected) {
    assert(switch (bytes::decode_lower_hex(source, output)) {
        case .ok(count): { count == expected }
        case .err(_): { false }
    });
}

fn void invalid_digit(ref u8[] source, usize expected) {
    var u8[3] output = [17, 34, 51];
    assert(switch (bytes::decode_lower_hex(source, ref mut output)) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .InvalidDigit { .offset = offset }: { offset == expected }
                case .OddLength: { false }
                case .OutputTooSmall: { false }
            }
        }
    });
    assert(bytes::equal(ref output, b"\x11\x22\x33"));
}

fn i32 main() {
    var u8[3] output = [17, 34, 51];
    success(b"", ref mut output, 0);
    assert(bytes::equal(ref output, b"\x11\x22\x33"));
    success(b"00ff", ref mut output, 2);
    assert(bytes::equal(ref output, b"\x00\xff\x33"));

    var u8[8] all = [0, 0, 0, 0, 0, 0, 0, 0];
    success(b"0123456789abcdef", ref mut all, 8);
    assert(bytes::equal(ref all, b"\x01\x23\x45\x67\x89\xab\xcd\xef"));

    var u8[1] short = [123];
    assert(switch (bytes::decode_lower_hex(b"00x", ref mut short)) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .InvalidDigit { .offset = _ }: { false }
                case .OddLength: { true }
                case .OutputTooSmall: { false }
            }
        }
    });
    assert(short[0] == 123);
    assert(switch (bytes::decode_lower_hex(b"00xz", ref mut short)) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .InvalidDigit { .offset = _ }: { false }
                case .OddLength: { false }
                case .OutputTooSmall: { true }
            }
        }
    });
    assert(short[0] == 123);

    invalid_digit(b"00xz", 2);
    invalid_digit(b"00fF", 3);
    invalid_digit(b"\xff0", 0);
    return 0;
}`
	checked, err := workspacecompiler.Check(checkedIntegerConversionWorkspace(t, source))
	if err != nil || !checked.Verified {
		t.Fatalf("check: %v %+v %+v", err, checked.Semantic.Diagnostics, checked.Semantic.Unsupported)
	}
	entry := tokenScannerEntry(t, checked)
	outcome, err := interpreter.Execute(checked.MIR, entry)
	if err != nil || outcome.Kind != interpreter.OutcomeReturn || outcome.Value != 0 {
		t.Fatalf("interpreter: %v %+v", err, outcome)
	}

	linuxUnit, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0Profile())
	if err != nil {
		t.Fatal(err)
	}
	windowsUnit, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0WindowsMSVCProfile())
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range []cbackend.Unit{linuxUnit, windowsUnit} {
		if len(unit.ForeignSymbols) != 0 {
			t.Fatalf("%s decode needs foreign calls: %v", unit.Target, unit.ForeignSymbols)
		}
	}
	if runtime.GOARCH != "amd64" {
		return
	}
	switch runtime.GOOS {
	case "linux":
		runLinuxSDKHelperExecution(t, linuxUnit)
	case "windows":
		for _, profile := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
			t.Run(profile.Name, func(t *testing.T) {
				var diagnostics bytes.Buffer
				artifact, code := compileWindowsProgram(checked.MIR, entry, target.X8664WindowsMSVC, profile, &diagnostics)
				if code != ExitSuccess {
					t.Fatalf("native build: %s", diagnostics.String())
				}
				result, err := cdriver.ExecuteWindowsMSVCTarget(artifact)
				if err != nil || result.ExitCode != 0 || result.Stdout != "" || result.Stderr != "" {
					t.Fatalf("native execution: %v %+v", err, result)
				}
			})
		}
	}
}
