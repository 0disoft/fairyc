package cli

import (
	"strings"
	"testing"
)

func TestFixedScratchOwnership(t *testing.T) {
	const edited = `use std.scratch as scratch
main() -> i32 {
    var data: [64]u8 = [0 repeat 64]
    assert(scratch.reset(edit data))
    part := scratch.reserve(edit data, 8, 1)
    assert(scratch.reset(edit data))
    assert(part.len == 8)
    return 0
}
`
	for _, tc := range []struct{ name, code, src string }{
		{"live edit", "E2101", edited},
		{"second reservation", "E2101", strings.Replace(edited, "    assert(scratch.reset(edit data))\n    assert(part", "    assert(scratch.reserve(edit data, 1, 1).len == 1)\n    assert(part", 1)},
		{"live view", "E2101", strings.Replace(edited, "part := scratch.reserve(edit data, 8, 1)", "part := view data[8..16]", 1)},
		{"escape", "E2102", `use std.scratch as scratch
export escape() -> edit []u8 {
    var data: [64]u8 = [0 repeat 64]
    assert(scratch.reset(edit data))
    return scratch.reserve(edit data, 8, 1)
}
main() -> i32 { return 0 }
`},
		{"move owner", "E2105", `use std.scratch as scratch
use std.memory as memory
consume(a: memory.Aligned) {}
probe() -> i32 fails u32 {
    var a := try memory.aligned(64, 16)
    assert(scratch.reset(memory.bytes_mut(edit a)))
    part := scratch.reserve(memory.bytes_mut(edit a), 7, 1)
    consume(move a)
    return part[0] as i32
}
main() -> i32 { return 0 }
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := executionProject(t, "", tc.src)
			if code, out, msg := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(msg, tc.code+":") {
				t.Fatal(code, out, msg)
			}
		})
	}
}
