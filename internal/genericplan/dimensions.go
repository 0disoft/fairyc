package genericplan

import (
	"fmt"
	"strconv"
	"strings"
)

// ConcreteArgument holds exactly one resolved type or positive dimension.
// Source spans belong to the caller, never to the specialization identity.
type ConcreteArgument struct {
	Type      TypeID
	Dimension uint64
}

// DimensionPlan belongs to one defining module. Both local and imported
// requests reserve the same stable name before recursively expanding a body.
type DimensionPlan struct {
	names map[string]bool
	depth int
}

func (p *DimensionPlan) Existing(name string) {
	if p.names == nil {
		p.names = map[string]bool{}
	}
	p.names[name] = true
}
func (p *DimensionPlan) Begin(base string, args []ConcreteArgument) (name string, fresh bool) {
	if base == "" || len(base) > 200 || len(args) == 0 {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "fyv2_%d_%s", len(base), base)
	for _, a := range args {
		if (a.Type == "") == (a.Dimension == 0) || a.Dimension > 4096 {
			return "", false
		}
		text := string(a.Type)
		if a.Dimension != 0 {
			text = strconv.FormatUint(a.Dimension, 10)
		}
		fmt.Fprintf(&b, "_%d_%s", len(text), text)
		if b.Len() > 200 {
			return "", false
		}
	}
	name = b.String()
	if p.names[name] {
		return name, false
	}
	if len(p.names) >= 256 || p.depth >= DefaultPlanLimits().MaxExpansionDepth {
		return "", false
	}
	p.Existing(name)
	p.depth++
	return name, true
}
func (p *DimensionPlan) End() { p.depth-- }
