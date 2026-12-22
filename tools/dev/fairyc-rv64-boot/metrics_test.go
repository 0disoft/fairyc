package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestIRQMetrics(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 70; i++ {
		fmt.Fprintf(&b, "IRQ-CYCLES %016x\n", i)
		switch i {
		case 1:
			b.WriteString("PAGE-RETURN 000000000000000d 0000000040002000\n")
		case 2:
			b.WriteString("PAGE-RETURN 000000000000000c 0000000040000000\n")
		case 3, 6:
			b.WriteString("PAGE-RETURN 000000000000000d 0000000040000000\n")
		case 4:
			b.WriteString("PAGE-RETURN 000000000000000f 0000000040000000\n")
		}
	}
	b.WriteString("000070 000064 000006\nIRQ-STACK 00000000000001f0\nFAIRY-RV64 OK 0000000000000001 0000000000000002\n")
	good := b.String()
	var series irqSeries
	if err := series.add(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{good + good, good[1:], strings.Replace(good, "0001\n", "0000\n", 1), strings.Replace(good, "01f0", "3ff0", 1), strings.Replace(good, "40002000", "40000000", 1), strings.Replace(good, "000006\nIRQ", "000007\nIRQ", 1)} {
		if series.add(bad) == nil {
			t.Fatal("accepted incomplete, overrun or misordered boot")
		}
	}
	if got := *series.summary(); got != (irqSummary{70, 35, 70, 70, 496}) {
		t.Fatal(got)
	}
}

func TestBoardLog(t *testing.T) {
	p := boardProfile{Model: "test fixture", Timer: 10000000, UART: "test-uart"}
	const log = "OpenSBI v1\nPlatform Name : test fixture\nPlatform Console Device : test-uart\nDomain0 Next Address : 0x0000000080200000\nPlatform Timer Device : timer @ 10000000Hz\nDomain0 Next Mode : S-mode\n"
	if err := boardLog(log, p, 0x80200000); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"test fixture", "test-uart", "10000000Hz", "80200000", "S-mode"} {
		if boardLog(strings.Replace(log, key, "changed", 1), p, 0x80200000) == nil {
			t.Fatal(key)
		}
	}
	if boardLog("riscv-virtio,qemu\n"+log, p, 0x80200000) == nil {
		t.Fatal("accepted emulator")
	}
}
