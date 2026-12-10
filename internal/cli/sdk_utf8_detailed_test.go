package cli

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSDKUTF8Detailed(t *testing.T) {
	inputs := []string{
		"", "\x00Fairy\x7f", "한글é🌱\ufffd\U0010ffff",
		"\xc2", "\xe0", "\xe0\xa0", "\xed\x9f", "\xf0", "\xf0\x90", "\xf0\x90\x80",
		"\xf4\x8f\xbf", "\x80", "\xc0\xaf", "\xc2x", "\xe0\x80", "\xed\xa0",
		"\xf0\x80", "\xf4\x90", "\xf5", "\xf0\x9fx", "\xf0\x9f\x8cx", "\xff",
		"é\xffhealthy", "é한\xed\x9f", "é한\xf4\x90",
	}
	random := rand.New(rand.NewPCG(19, 89))
	var source strings.Builder
	source.WriteString(`module main;
import std::bytes as bytes;
import std::text as text;

fn bool verify(ref u8[] raw, bool valid, usize prefix, bool truncated) {
    let bool detailed = switch (text::validate_utf8_detailed(raw)) {
        case .ok(view): { valid && bytes::equal(text::as_bytes(view), raw) }
        case .err(error): { !valid && error.valid_prefix_len == prefix && error.truncated == truncated }
    };
    let bool legacy = switch (text::validate_utf8(raw)) {
        case .ok(view): { valid && bytes::equal(text::as_bytes(view), raw) }
        case .err(error): { !valid && text::error_status(error) == 2 && text::error_allocation_status(error) == 0 }
    };
    return detailed && legacy;
}

fn i32 main() {
`)
	for _, input := range inputs {
		writeSDKUTF8Case(&source, input)
	}
	for range 128 {
		// Generate a valid prefix, then interrupt a randomly chosen encoding
		// or follow the prefix with arbitrary bytes.
		var input strings.Builder
		for range random.IntN(6) {
			input.WriteRune(rune(random.IntN(utf8.MaxRune + 1)))
		}
		if random.IntN(2) == 0 {
			tail := string(rune(random.IntN(utf8.MaxRune + 1)))
			input.WriteString(tail[:random.IntN(len(tail)+1)])
		} else {
			for range random.IntN(9) {
				input.WriteByte(byte(random.IntN(256)))
			}
		}
		writeSDKUTF8Case(&source, input.String())
	}
	source.WriteString("    return 0;\n}\n")
	runSDKNativeFixture(t, source.String())
}

func TestSDKUTF8DetailedRetainsOwnerLoan(t *testing.T) {
	workspace := checkedIntegerConversionWorkspace(t, `module main;
import std::bytes as bytes;
import std::text as text;

fn i32 consume(bytes::Buffer value) { return 0; }

fn i32 reject_move(bytes::Buffer value) {
    let Result<ref str, text::UTF8Error> validated = text::validate_utf8_detailed(bytes::view(ref value));
    let i32 consumed = consume(value);
    return switch (validated) {
        case .ok(view): { if (view.len == 5) { consumed } else { 1 } }
        case .err(_): { 2 }
    };
}

fn i32 main() { return 0; }
`)
	code, stdout, stderr := runForTest([]string{"check"}, workspace.Root)
	if code != ExitSourceDiagnostics || stdout != "" || !strings.Contains(stderr, "E2105") {
		t.Fatalf("moving the owner of the validated view: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func writeSDKUTF8Case(source *strings.Builder, input string) {
	valid, prefix, truncated := expectedSDKUTF8(input)
	// Put invalid bytes on both sides to detect accidental reads outside the view.
	source.WriteString("    {\n        let ref u8[] padded = b\"\\xff")
	for index := 0; index < len(input); index++ {
		fmt.Fprintf(source, "\\x%02x", input[index])
	}
	fmt.Fprintf(source, "\\xff\";\n        assert(verify(padded[1..%d], %t, %d, %t));\n    }\n",
		len(input)+1, valid, prefix, truncated)
}

func expectedSDKUTF8(input string) (valid bool, prefix int, truncated bool) {
	for prefix < len(input) {
		value, width := utf8.DecodeRuneInString(input[prefix:])
		if value == utf8.RuneError && width == 1 {
			return false, prefix, !utf8.FullRuneInString(input[prefix:])
		}
		prefix += width
	}
	return true, prefix, false
}
