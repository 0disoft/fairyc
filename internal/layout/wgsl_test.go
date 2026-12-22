package layout

import "testing"

func TestWGSL(t *testing.T) {
	for _, space := range []string{"storage", "uniform"} {
		fields, size, err := WGSL(space, []WGSLField{{1, 0}, {3, 0}, {1, 0}, {2, 3}})
		if err != nil {
			t.Fatal(err)
		}
		if fields[1] != (WGSLMember{16, 12, 16, 16}) || fields[2].Offset != 28 {
			t.Fatal(fields)
		}
		stride, want := uint32(8), uint32(64)
		if space == "uniform" {
			stride, want = 16, 80
		}
		if fields[3] != (WGSLMember{32, 3 * stride, stride, stride}) || size != want {
			t.Fatal(space, fields, size)
		}
	}
	for _, bad := range []WGSLField{{0, 1}, {5, 1}, {1, 65537}} {
		if _, _, err := WGSL("storage", []WGSLField{bad}); err == nil {
			t.Fatal(bad)
		}
	}
}
