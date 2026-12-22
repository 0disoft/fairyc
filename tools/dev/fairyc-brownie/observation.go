package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
)

// Verify the reviewed division of responsibilities without authorizing
// any foreign implementation. Dynamic order is checked on the linked VM.
func checkObservation(audit []mir.ExecutionAudit, prefix string) error {
	pure := map[string]bool{"ir::admission_cost": true, "ir::destination": true, "ir::projection_stride": true}
	polls := map[string]bool{"vm::execute": true, "bulk::reduce": true, "bulk::fields": true}
	for _, f := range audit {
		name := strings.TrimPrefix(f.Function, prefix)
		if pure[name] {
			if len(f.Effects) != 0 {
				return fmt.Errorf("unexpected execution cost in %s: %v", name, f.Effects)
			}
			delete(pure, name)
		}
		var clock, stop int
		for _, c := range f.Calls {
			if !c.External {
				continue
			}
			switch c.Target {
			case "bc5_expired":
				clock++
			case "bc5_stopped":
				stop++
			}
		}
		if polls[name] {
			if clock != 1 || stop != 1 || !slices.Contains(f.Effects, "unknown") {
				return fmt.Errorf("missing or misclassified observation in %s", name)
			}
			delete(polls, name)
		} else if clock+stop != 0 {
			return fmt.Errorf("unexpected observation in %s", name)
		}
	}
	if len(pure)+len(polls) != 0 {
		return fmt.Errorf("incomplete VM execution graph")
	}
	return nil
}
