package cli

import "testing"
import "strings"

func TestV231Views(t *testing.T) {
	differentialV25(t, `
add(part: edit []i32) {
    for i in 0..part.len {
        part[i] = part[i] + 1
    }
}

sum(part: view []i32) -> i32 {
    var total := 0
    for i in 0..part.len {
        total += part[i]
    }
    return total
}

main() -> i32 {
    var a: [4]i32 = [10, 10, 10, 10]
    add(edit a[1..3])
    return sum(view a)
}
`, 42, "")
	differentialV25(t, `main() -> i32 {
    b: view []u8 = b"ab"
    assert(b[1] == 98)
    var a: [2]i32 = [1, 2]
    empty: view []i32 = view a[2..2]
    assert(empty.len == 0)
    return 42
}
`, 42, "")
	differentialV25(t, `get(a: view []i32, i: usize) -> i32 { return a[i] }
main() -> i32 {
    a: [2]i32 = [1, 2]
    return get(view a, 2)
}
`, 129, "bounds")
}

func TestV232Access(t *testing.T) {
	root, _ := llvmProject(t)
	writeV26(t, root, "src/main.fy", `read(a: view i32) -> i32 { return *a }
relay(a: view i32) -> i32 { return read(a) }
main() -> i32 {
    x := 42
    return relay(view x)
}
`)
	ir := llvmCLI(t, root, "emit --ir")
	if strings.Count(ir, "ptr readonly %a0") != 2 {
		t.Fatal(ir)
	}
	llvmCLI(t, root, "inspect --optimization-report --release")
}
