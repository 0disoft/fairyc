package cli

import (
	"os"
	"strings"
	"testing"
)

func TestV229Search(t *testing.T) {
	root, _ := llvmProject(t)
	raw, err := os.ReadFile("../../tools/benchmarks/native/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	_, s, ok := strings.Cut(string(raw), "@cpu(auto)")
	if !ok {
		t.Fatal("missing search kernel")
	}
	body, _, ok := strings.Cut(s, "@cpu(avx2)")
	if !ok {
		t.Fatal("missing kernel boundary")
	}
	writeV26(t, root, "src/main.fy", `@ffi_unchecked
extern C data() -> *u8

@cpu(auto)`+body+`main() -> i32 {
    unsafe {
        p := data()
        assert(search(p, 0) == 0)
        assert(search(p, 31) == 31)
        assert(search(p, 32) == 32)
        assert(search(p, 33) == 32)
        assert(search(p, 4097) == 32)
        p[31] = 10
        assert(search(p, 32) == 31)
        p[0] = 10
        assert(search(p, 4097) == 0)
        p[0] = 0
        p[31] = 0
        p[32] = 0
        assert(search(p, 4097) == 4096)
    }
    return 0
}
`)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["data.c"]}`)
	writeV26(t, root, "data.c", `#include <stdint.h>
uint8_t *data(void){static uint8_t a[4097]={[32]=10,[4096]=10};return a;}`)
	for _, kind := range []string{"native", "c"} {
		llvmCLI(t, root, "build --release --backend "+kind)
		runNativeV26(t, root, targetsV25()[0], 0)
	}
}
