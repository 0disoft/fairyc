package cli

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/semantic"
)

type reviewDrop struct {
	Type    string         `json:"type"`
	Name    string         `json:"name,omitempty"`
	Parent  string         `json:"parent,omitempty"`
	Binding reviewLocation `json:"binding"`
}
type reviewExit struct {
	Function string         `json:"function"`
	Kind     string         `json:"kind"`
	At       reviewLocation `json:"at"`
	Drops    []reviewDrop   `json:"drops"`
}

// Show the compiler's ordered obligations separately from C contract
// evidence. A verified drop instruction cannot prove a C release succeeded.
func (r *ownershipReview) addExits(p mir.Program, uses []semantic.OwnershipUse, include func(*mir.Function) bool, line func(hir.Span) bool) {
	bindings := map[hir.Span]semantic.OwnershipUse{}
	for _, u := range uses {
		if u.State != "" {
			bindings[u.Declaration] = u
		}
	}
	for i := range p.Functions {
		fn := &p.Functions[i]
		if len(fn.Resources) == 0 || include != nil && !include(fn) {
			continue
		}
		types := map[hir.Span]hir.Type{}
		for _, local := range fn.Resources {
			types[local.Binding] = local.Type
		}
		add := func(at hir.Span, kind string, actions []mir.CleanupAction) {
			match := line == nil || line(at)
			exit := reviewExit{fn.Name, kind, reviewAt(at), []reviewDrop{}}
			for _, a := range actions {
				if a.Kind != "drop" {
					continue
				}
				u := bindings[a.Binding]
				if line != nil && line(a.Binding) {
					match = true
				}
				exit.Drops = append(exit.Drops, reviewDrop{types[a.Binding].String(), u.Name, u.Parent, reviewAt(a.Binding)})
			}
			if match {
				r.CleanupExits = append(r.CleanupExits, exit)
			}
		}
		for _, path := range fn.CleanupPaths {
			add(path.Exit, path.ExitKind, path.Actions)
		}
		for _, branch := range fn.ResultBranches {
			add(branch.Question, "propagate", branch.ErrorCleanupActions)
		}
	}
}
func (r ownershipReview) exitText() string {
	var b strings.Builder
	for _, e := range r.CleanupExits {
		fmt.Fprintf(&b, "cleanup exit %s %s %s@%d", e.Function, e.Kind, e.At.File, e.At.Start)
		for _, d := range e.Drops {
			fmt.Fprintf(&b, " -> drop %s (%s)", d.Name, d.Type)
			if d.Parent != "" {
				fmt.Fprintf(&b, " before %s", d.Parent)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}
