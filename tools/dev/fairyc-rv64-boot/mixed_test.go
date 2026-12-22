package main

import (
	"strings"
	"testing"
)

func TestMixedTranscript(t *testing.T) {
	const log = "S-mode\n000070 000064 000006\nFAIRY-RV64 OK 0000000000000001 0000000000000001\n"
	const tick = "hart:0, async:1, cause:0000000000000005, epc:0x80200000, tval:0x0000000000000000, desc=s_timer\n"
	const fault = "hart:0, async:0, cause:000000000000000d, epc:0x80200000, tval:0x0000000040000000, desc=load_page_fault\n"
	guard := strings.Replace(fault, "40000000", "40002000", 1)
	nx := strings.NewReplacer("000d,", "000c,", "load_page", "exec_page").Replace(fault)
	ro := strings.NewReplacer("000d,", "000f,", "load_page", "store_page").Replace(fault)
	trace := tick + guard + tick + nx + tick + fault + tick + ro + tick + tick + fault + strings.Repeat(tick, 64)
	if err := checkMixed(log, trace); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		tick + trace, strings.TrimPrefix(trace, tick), trace + fault,
		strings.Replace(trace, guard, fault, 1), strings.Replace(trace, nx, ro, 1),
		strings.Replace(trace, tick+tick+fault, tick+fault+tick, 1),
	} {
		if checkMixed(log, bad) == nil {
			t.Fatal("accepted invalid trap trace")
		}
	}
	for _, bad := range []string{log + log, strings.Replace(log, "000006", "000005", 1)} {
		if checkMixed(bad, trace) == nil {
			t.Fatal("accepted invalid UART counts")
		}
	}
}
