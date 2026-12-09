package cli

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestSDKAppendLowerHex(t *testing.T) {
	runSDKNativeFixture(t, `module main;
import std::bytes as bytes;

fn bool odd(Result<usize, bytes::HexAppendError> result) {
    return switch (result) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .OddLength: { true }
                case .LimitExceeded: { false }
                case .InvalidDigit { .offset = _ }: { false }
                case .Allocation { .status = _ }: { false }
            }
        }
    };
}

fn bool limited(Result<usize, bytes::HexAppendError> result) {
    return switch (result) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .OddLength: { false }
                case .LimitExceeded: { true }
                case .InvalidDigit { .offset = _ }: { false }
                case .Allocation { .status = _ }: { false }
            }
        }
    };
}

fn bool invalid(Result<usize, bytes::HexAppendError> result, usize expected) {
    return switch (result) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .OddLength: { false }
                case .LimitExceeded: { false }
                case .InvalidDigit { .offset = offset }: { offset == expected }
                case .Allocation { .status = _ }: { false }
            }
        }
    };
}

fn bool count(Result<usize, bytes::HexAppendError> result, usize expected) {
    return switch (result) { case .ok(n): { n == expected } case .err(_): { false } };
}

fn i32 main() {
    var bytes::Buffer output = bytes::empty();
    assert(count(bytes::append_lower_hex(ref mut output, b"", 0), 0));
    assert(bytes::capacity(ref output) == 0);
    assert(bytes::append(ref mut output, b"saved").is_ok);
    let usize capacity = bytes::capacity(ref output);
    assert(odd(bytes::append_lower_hex(ref mut output, b"x", 0)));
    assert(limited(bytes::append_lower_hex(ref mut output, b"00xz", 6)));
    assert(limited(bytes::append_lower_hex(ref mut output, b"", 4)));
    assert(invalid(bytes::append_lower_hex(ref mut output, b"00000000000000fF", 16), 15));
    assert(bytes::capacity(ref output) == capacity);
    assert(bytes::equal(bytes::view(ref output), b"saved"));
    assert(count(bytes::append_lower_hex(ref mut output, b"00ff", 7), 2));
    assert(bytes::capacity(ref output) == capacity);
    assert(count(bytes::append_lower_hex(ref mut output, b"0123456789abcdef", 15), 8));
    assert(bytes::equal(bytes::view(ref output), b"saved\x00\xff\x01\x23\x45\x67\x89\xab\xcd\xef"));
    return 0;
}`)
}

func runSDKNativeFixture(t *testing.T, source string) {
	t.Helper()
	if _, err := cdriver.HostNativeTarget(); err != nil {
		t.Skip(err)
	}
	for _, profile := range []string{"development", "release"} {
		t.Run(profile, func(t *testing.T) {
			root := checkedIntegerConversionWorkspace(t, source).Root
			args := []string{"run"}
			if profile == "release" {
				args = append(args, "--release")
			}
			code, stdout, stderr := runForTest(args, root)
			if code != ExitSuccess || stderr != "" || strings.TrimSpace(stdout) != "" {
				t.Fatalf("native fixture: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}
