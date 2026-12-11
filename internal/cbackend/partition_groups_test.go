package cbackend

import (
	"slices"
	"strings"
	"testing"
)

func TestPartitionBodyGrowthKeepsLaterGroups(t *testing.T) {
	const include = "header\n"
	const budget = len(include) + 12
	bodies := []string{"aaa", "bbb", "ccc", "ddd", "eee", "fff", "ggg", "hhh", "iii"}
	before := appendPartitionGroups(nil, bodies, include, budget, true)
	bodies[0] += "a"
	after := appendPartitionGroups(nil, bodies, include, budget, true)
	if len(before) != 3 || len(after) != 3 || before[0] == after[0] || !slices.Equal(before[1:], after[1:]) {
		t.Fatalf("growth moved unrelated bodies: %q -> %q", before, after)
	}
}

func TestPartitionGroupsKeepBudgetOrderAndCount(t *testing.T) {
	const include = "header\n"
	for _, bodies := range [][]string{
		nil,
		{"a", "bb", "ccc", "dddd", "eeeee", "f", "g"},
		{"aaaaaaaa", "b", "c", "d", "e", "f", "gggggggg"},
		{"a", "b", "c", "dddddddd", "eeeeeeee", "ffffffff", "gggggggg"},
	} {
		for budget := 1; budget <= len(include)+len(strings.Join(bodies, "")); budget++ {
			greedy := appendPartitionGroups(nil, bodies, include, budget, false)
			stable := appendPartitionGroups(nil, bodies, include, budget, true)
			if len(stable) != len(greedy) {
				t.Fatalf("budget %d: %q vs greedy %q", budget, stable, greedy)
			}
			var joined strings.Builder
			for _, group := range stable {
				body, ok := strings.CutPrefix(group, include)
				if !ok || body == "" || len(group) > budget && !slices.Contains(bodies, body) {
					t.Fatalf("budget %d: invalid group %q", budget, group)
				}
				joined.WriteString(body)
			}
			if joined.String() != strings.Join(bodies, "") {
				t.Fatalf("budget %d: changed body order or content: %q", budget, stable)
			}
		}
	}
}
