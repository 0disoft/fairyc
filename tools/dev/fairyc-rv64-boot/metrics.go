package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type irqSummary struct {
	Samples int    `json:"samples"`
	P50     uint64 `json:"p50Cycles"`
	P99     uint64 `json:"p99Cycles"`
	Max     uint64 `json:"maxCycles"`
	Stack   uint64 `json:"stackHighWaterBytes"`
}

type irqSeries struct {
	cycles []uint64
	stack  uint64
}

func (s *irqSeries) summary() *irqSummary {
	n := len(s.cycles)
	if n == 0 {
		return nil
	}
	slices.Sort(s.cycles)
	return &irqSummary{n, s.cycles[(n-1)/2], s.cycles[(99*n-1)/100], s.cycles[n-1], s.stack}
}

// Validate the complete UART suffix before incorporating any samples.
// Only the firmware prefix can vary between boards.
func (s *irqSeries) add(log string) error {
	lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	const irq = "IRQ-CYCLES "
	const depth = "IRQ-STACK "
	const counters = "000070 000064 000006"
	if strings.Count(log, "FAIRY-RV64") != 1 || strings.Count(log, "IRQ-CYCLES") != 70 ||
		strings.Count(log, "PAGE-RETURN") != 5 || strings.Count(log, "IRQ-STACK") != 1 ||
		strings.Count(log, counters) != 1 || len(lines) < 78 || !marker.MatchString(lines[len(lines)-1]) {
		return fmt.Errorf("incomplete or duplicated IRQ transcript")
	}
	lines = lines[len(lines)-78:]
	expected := map[int]string{1: "d 0000000040002000", 2: "c 0000000040000000", 3: "d 0000000040000000", 4: "f 0000000040000000", 6: "d 0000000040000000"}
	var cycles [70]uint64
	for i := range cycles {
		value, err := readCounter(lines[0], irq)
		if err != nil {
			return err
		}
		cycles[i] = value
		lines = lines[1:]
		if fault := expected[i+1]; fault != "" {
			if lines[0] != "PAGE-RETURN 000000000000000"+fault {
				return fmt.Errorf("wrong page return at tick %d", i+1)
			}
			lines = lines[1:]
		}
	}
	stack, err := readCounter(lines[1], depth)
	if lines[0] != counters || err != nil || stack < 256 || stack >= 16384-16 || stack%8 != 0 {
		return fmt.Errorf("invalid event accounting or exhausted interrupt stack")
	}
	s.stack = max(s.stack, stack)
	s.cycles = append(s.cycles, cycles[:]...)
	return nil
}

func readCounter(line, prefix string) (uint64, error) {
	raw, ok := strings.CutPrefix(line, prefix)
	n, err := strconv.ParseUint(raw, 16, 64)
	if !ok || len(raw) != 16 || err != nil || n == 0 {
		return 0, fmt.Errorf("invalid %s counter", strings.TrimSpace(prefix))
	}
	return n, nil
}
