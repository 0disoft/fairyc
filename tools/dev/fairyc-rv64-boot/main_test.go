package main

import (
	"strings"
	"testing"
)

func TestBootTranscript(t *testing.T) {
	const log = "OpenSBI v1.8\nDomain0 Next Mode : S-mode\nPlatform Timer Device : aclint-mtimer @ 10000000Hz\nFAIRY-RV64 OK 00000000000000aa 000000000000000b\n"
	if a, b, err := observe(log); err != nil || a != 170 || b != 11 {
		t.Fatal(a, b, err)
	}
	for _, bad := range []string{log + log, log + "FAIRY-RV64 FAIL\n", strings.ReplaceAll(log, "S-mode", "U-mode"), strings.ReplaceAll(log, "10000000", "20000000"), strings.ReplaceAll(log, "b\n", "0\n"), strings.ReplaceAll(log, "aa ", "xx ")} {
		if _, _, err := observe(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
