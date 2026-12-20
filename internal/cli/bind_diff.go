package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"

	"github.com/0disoft/fairyc/internal/bindingreport"
	"github.com/0disoft/fairyc/internal/cdriver"
)

var headerIdentifier = regexp.MustCompile("[a-zA-Z_][a-zA-Z_0-9]*")

type bindingChange struct {
	Symbol string                     `json:"symbol"`
	Field  string                     `json:"field"`
	Before *cdriver.HeaderDeclaration `json:"before"`
	After  *cdriver.HeaderDeclaration `json:"after"`
	Action string                     `json:"action"`
}

// Track references from both versions, including typedef chains and removed
// declarations. C tag and typedef names may coincide, so keep distinct rows.
func compareHeaders(before, after []cdriver.HeaderDeclaration, detail *bindingDetail) ([]bindingChange, map[string]bool) {
	users := map[string][]string{}
	rows := map[string]cdriver.HeaderDeclaration{}
	index := func(decls []cdriver.HeaderDeclaration) map[string]*cdriver.HeaderDeclaration {
		result := map[string]*cdriver.HeaderDeclaration{}
		for _, d := range decls {
			if d.Name == "" {
				continue
			}
			key := d.Kind + ":" + d.Name
			if old := result[key]; old != nil && len(d.Members) == 0 && (d.Kind == "RecordDecl" || d.Kind == "EnumDecl") && len(old.Members) != 0 {
				continue
			}
			rows[key] = d
			result[key] = &d
			if detail != nil {
				continue
			}
			add := func(t string) {
				for _, token := range headerIdentifier.FindAllString(t, -1) {
					users[token] = append(users[token], key)
				}
			}
			add(d.Type)
			for _, m := range d.Members {
				add(m.Type)
			}
		}
		return result
	}
	left, right := index(before), index(after)
	changes := []bindingChange{}
	affected := map[string]bool{}
	queue := []string{}
	seen := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(rows)) {
		if reflect.DeepEqual(left[key], right[key]) {
			continue
		}
		d := rows[key]
		field := "c-layout"
		if d.Kind == "FunctionDecl" {
			field = "c-signature"
		}
		next := ""
		if right[key] != nil {
			next = right[key].Type
		}
		changes = append(changes, bindingChange{Symbol: d.Name, Field: field, Before: left[key], After: right[key], Action: ffiCallerAction(field, next)})
		queue = append(queue, key)
	}
	if detail != nil {
		detail.trace("baseline", left, queue, affected)
		detail.trace("candidate", right, queue, affected)
		return changes, affected
	}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		if seen[key] {
			continue
		}
		seen[key] = true
		d := rows[key]
		if d.Kind == "FunctionDecl" {
			affected[d.Name] = true
			continue
		}
		queue = append(queue, users[d.Name]...)
	}
	return changes, affected
}

func runBindingDiff(ctx context.Context, request bindingReview, root, candidate string, out, stderr io.Writer) int {
	var inputs []bindingreport.Input
	snapshot := func() ([]bindingreport.Input, error) {
		return bindingreport.Snapshot(root, request.baseline, candidate, request.contract)
	}
	if request.editor {
		var e error
		inputs, e = snapshot()
		if e != nil {
			return buildFailure(stderr, e)
		}
	}
	before, err := cdriver.HeaderDeclarations(ctx, request.baseline, request.target)
	if err != nil {
		return buildFailure(stderr, fmt.Errorf("baseline: %w", err))
	}
	after, err := cdriver.HeaderDeclarations(ctx, candidate, request.target)
	if err != nil {
		return buildFailure(stderr, fmt.Errorf("candidate: %w", err))
	}
	schema := "fairyc.binding-diff/v1"
	var detail *bindingDetail
	if request.diff != "" {
		schema = "fairyc.binding-diff/" + request.diff
		target := request.target
		if target == "" {
			host, err := cdriver.HostNativeTarget()
			if err != nil {
				return buildFailure(stderr, err)
			}
			target = string(host)
		}
		detail = &bindingDetail{Target: target, Paths: []bindingPath{}, Unresolved: []bindingUnknown{}}
	}
	changes, affected := compareHeaders(before, after, detail)
	contracts := []cdriver.HandleImpact{}
	if request.diff == "v3" {
		contracts, detail.Decisions, err = cdriver.ReviewHandleUpgrade(ctx, request.baseline, candidate, request.contract, request.target, affected)
		if err != nil {
			return buildFailure(stderr, err)
		}
		if request.module != "" {
			detail.Source = reviewBindingSource(ctx, root, request.module, detail.Decisions, inputs)
			if ctx.Err() != nil {
				return buildFailure(stderr, ctx.Err())
			}
		}
	} else if request.contract != "" {
		contracts, err = cdriver.AffectedHandles(ctx, request.baseline, request.contract, request.target, affected)
		if err != nil {
			return buildFailure(stderr, err)
		}
	}
	if request.editor {
		current, e := snapshot()
		if e != nil {
			return buildFailure(stderr, e)
		}
		if !slices.Equal(current, inputs) {
			return buildFailure(stderr, fmt.Errorf("review inputs changed during analysis"))
		}
	}
	report := struct {
		*bindingDetail
		Schema    string                 `json:"schema"`
		Changes   []bindingChange        `json:"changes"`
		Functions []string               `json:"affectedFunctions"`
		Contracts []cdriver.HandleImpact `json:"affectedContracts"`
	}{detail, schema, changes, append([]string{}, slices.Sorted(maps.Keys(affected))...), contracts}
	if json.NewEncoder(out).Encode(report) != nil {
		return outputError(stderr)
	}
	if len(changes) > 0 {
		return 1
	}
	return ExitSuccess
}
