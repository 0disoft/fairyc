package main

import (
	"fmt"
	"strings"
)

// Ignore firmware probes and TIME ecalls. The supervisor must resume from
// exactly these faults between the numbered interrupts, never after tick 70.
func checkMixed(log, trace string) error {
	const counters = "000070 000064 000006"
	if strings.Count(log, counters) != 1 || !strings.Contains(log, "\n"+counters+"\nFAIRY-RV64 OK ") {
		return fmt.Errorf("unexpected delivered, drained or dropped counts")
	}
	return checkInterleaving(trace)
}

func checkInterleaving(trace string) error {
	faults := map[int]string{
		1: "0000000040002000, desc=load_page_fault",
		2: "0000000040000000, desc=exec_page_fault",
		3: "0000000040000000, desc=load_page_fault",
		4: "0000000040000000, desc=store_page_fault",
		6: "0000000040000000, desc=load_page_fault",
	}
	ticks := 0
	for line := range strings.SplitSeq(trace, "\n") {
		if strings.HasSuffix(line, "desc=s_timer") {
			if faults[ticks] != "" || !strings.Contains(line, "hart:0, async:1, cause:0000000000000005,") {
				return fmt.Errorf("unexpected timer after tick %d", ticks)
			}
			ticks++
		} else if strings.Contains(line, "_page_fault") {
			want := faults[ticks]
			if want == "" || !strings.HasSuffix(line, "tval:0x"+want) || !strings.Contains(line, "hart:0, async:0,") {
				return fmt.Errorf("unexpected fault after tick %d: %s", ticks, line)
			}
			delete(faults, ticks)
		}
	}
	if ticks != 70 || len(faults) != 0 {
		return fmt.Errorf("got %d timer events, missing %d faults", ticks, len(faults))
	}
	return nil
}
