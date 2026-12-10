package cli

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func TestSDKFormatI64Decimal(t *testing.T) {
	var source strings.Builder
	source.WriteString(`module main;
import std::num as num;

fn void verify(i64 value, ref u8[] expected, usize capacity) {
    var u8[25] owner = [165; 25];
    let ref mut u8[] output = ref mut owner[2..2 + capacity];
    let bool fits = capacity >= expected.len;
    assert(switch (num::format_i64_decimal(value, output)) {
        case .ok(count): { fits && count == expected.len }
        case .err(error): {
            switch (error) {
                case .BufferTooSmall { .required = required }: { !fits && required == expected.len }
            }
        }
    });

    var usize index = 0;
    while (index < 25) {
        let u8 want = if (fits && index >= 2 && index < 2 + expected.len) {
            expected[index - 2]
        } else { 165 };
        assert(owner[index] == want);
        index += 1;
    }
}

fn void exercise(i64 value, ref u8[] expected) {
    verify(value, expected, 0);
    verify(value, expected, expected.len - 1);
    verify(value, expected, expected.len);
    verify(value, expected, expected.len + 3);
}

fn i32 main() {
`)
	values := []int64{math.MinInt64, math.MinInt64 + 1, math.MaxInt64 - 1, math.MaxInt64, math.MinInt32, math.MaxInt32}
	for digit := int64(-9); digit <= 9; digit++ {
		values = append(values, digit)
	}
	power := int64(1)
	for range 18 {
		power *= 10
		values = append(values, power-1, power, power+1, 1-power, -power, -power-1)
	}
	random := rand.New(rand.NewPCG(42, 123))
	for range 64 {
		values = append(values, int64(random.Uint64()))
	}
	for _, value := range values {
		fmt.Fprintf(&source, "    exercise(%d, b%q);\n", value, strconv.FormatInt(value, 10))
	}
	source.WriteString("    return 0;\n}\n")

	text := source.String()
	checked, err := workspacecompiler.Check(checkedIntegerConversionWorkspace(t, text))
	if err != nil || !checked.Verified {
		t.Fatalf("check: %v %+v %+v", err, checked.Semantic.Diagnostics, checked.Semantic.Unsupported)
	}
	entry := tokenScannerEntry(t, checked)
	// The generated program checks four output capacities per value and scans
	// the entire sentinel buffer after each invocation.
	outcome, err := interpreter.ExecuteWithOptions(checked.MIR, entry, interpreter.Options{
		Context: t.Context(), MaxSteps: 8 * interpreter.DefaultMaxSteps,
	})
	if err != nil || outcome.Kind != interpreter.OutcomeReturn || outcome.Value != 0 {
		t.Fatalf("interpreter: %v %+v", err, outcome)
	}
	for _, profile := range []cbackend.Profile{cbackend.Stage0Profile(), cbackend.Stage0WindowsMSVCProfile()} {
		unit, err := cbackend.Emit(checked.MIR, entry, profile)
		if err != nil {
			t.Fatal(err)
		}
		if len(unit.ForeignSymbols) != 0 {
			t.Fatalf("formatting depends on foreign calls for %s: %v", profile.Target, unit.ForeignSymbols)
		}
	}
	t.Logf("%d values checked against strconv at four capacities", len(values))
	runSDKNativeFixture(t, text)
}

func TestSDKIntegerAppendCompatibility(t *testing.T) {
	runSDKNativeFixture(t, `module main;
import std::bytes as bytes;

fn bool length(Result<usize, bytes::BufferError> result, usize wanted) {
    return switch (result) { case .ok(n): { n == wanted } case .err(_): { false } };
}

fn i32 main() {
    var bytes::Buffer out = bytes::empty();
    assert(length(bytes::append(ref mut out, b"saved:"), 6));
    assert(length(bytes::append_i32(ref mut out, -2147483648), 17));
    assert(length(bytes::append_i64(ref mut out, -9223372036854775808), 37));
    assert(length(bytes::append_u32(ref mut out, 4294967295), 47));
    assert(length(bytes::append_usize(ref mut out, 18446744073709551615), 67));
    assert(bytes::equal(bytes::view(ref out), b"saved:-2147483648-9223372036854775808429496729518446744073709551615"));
    return 0;
}`)
}
