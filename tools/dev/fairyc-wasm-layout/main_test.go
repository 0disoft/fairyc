package main

import "testing"

func TestCompareRejectsMismatchedFacts(t *testing.T) {
	checks := []fact{{"offsetof(Header, len)", 8, false}, {"view.len", 7, true}}
	if err := compare(checks, []byte("[8,7]")); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"[null,7]", "[4,7]", "[8,0]", "[8]", "[8,7,1]", "[8,7] garbage"} {
		if compare(checks, []byte(s)) == nil {
			t.Fatal(s)
		}
	}
}

func TestCompilerMatchesMeasuredWasmLayout(t *testing.T) {
	t.Chdir("../../..")
	checks, err := expectations()
	if err != nil {
		t.Fatal(err)
	}
	// Keep representative measured values in the SDK-independent test suite.
	want := map[string]uint64{
		"sizeof(void *)": 4, "sizeof(Callback)": 4, "sizeof(long)": 4, "sizeof(size_t)": 4, "sizeof(ptrdiff_t)": 4,
		"sizeof(int64_t)": 8, "_Alignof(int64_t)": 8, "offsetof(View, len)": 4, "sizeof(View)": 8,
		"sizeof(Header)": 12, "offsetof(Frame, header)": 4, "offsetof(Frame, stamp)": 16,
		"offsetof(Frame, lanes)": 24, "sizeof(frames[0])": 40, "sizeof(Sprite)": 16,
	}
	for _, c := range checks {
		if measured, ok := want[c.expr]; ok {
			if measured != c.want || c.runtimeOnly {
				t.Errorf("%s: measured %d, check %+v", c.expr, measured, c)
			}
			delete(want, c.expr)
		}
	}
	if len(want) > 0 {
		t.Fatal("missing static assertions", want)
	}
}
