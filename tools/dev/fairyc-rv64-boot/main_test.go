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

func TestIRQChecks(t *testing.T) {
	const good = "S-mode\nIRQ\n100000 035999\nFAIRY-RV64 OK 0000000000000001 0000000000000001\n"
	if err := checkIRQLog(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{good + good, strings.Replace(good, "035999", "036000", 1), strings.Replace(good, "IRQ", "", 1)} {
		if checkIRQLog(bad) == nil {
			t.Fatal("accepted invalid counters")
		}
	}
	const code = "8000: csrrw sp,sscratch,sp\n8004: fence\n8008: wfi\n800c: ecall\n8010: sret\n"
	if err := checkIRQCode(code); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"fadd.s", "c.fld", "vsetvli", "<unknown>", "jal __atomic_load_8", "jal pthread_mutex_lock"} {
		if checkIRQCode(code+"8014: "+op+"\n") == nil {
			t.Fatal(op)
		}
	}
}
