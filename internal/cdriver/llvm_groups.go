package cdriver

import (
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"slices"
	"strings"
)

// Group only within one source, so unrelated edits leave the other object
// identities intact. A group's complete IR including declarations is hashed.
func llvmGroups(units []llvmbackend.Unit) [][]llvmbackend.Unit {
	var groups [][]llvmbackend.Unit
	bySource := map[string]int{}
	var costs []int
	for _, u := range units {
		i, ok := bySource[u.Source]
		cost := len(u.Body) + u.Blocks*128
		limit := 4
		if strings.HasPrefix(u.Source, "std/") {
			limit = 12
		}
		if !ok || len(units) < 12 || len(groups[i]) >= limit || costs[i]+cost > 128<<10 {
			i = len(groups)
			bySource[u.Source] = i
			groups = append(groups, nil)
			costs = append(costs, 0)
		}
		groups[i] = append(groups[i], u)
		costs[i] += cost
	}
	order := make([]int, len(groups))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return costs[j] - costs[i] })
	result := make([][]llvmbackend.Unit, len(groups))
	for i, j := range order {
		result[i] = groups[j]
	}
	return result
}
