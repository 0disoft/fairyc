package cabi

import (
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/target"
)

func TestAAPCS64PreviewPlan(t *testing.T) {
	spec, _ := target.Lookup(target.AArch64LinuxGNU)
	engine, err := New(spec)
	if err != nil {
		t.Fatal(err)
	}
	i64 := layout.Type{Kind: layout.KindLanguageScalar, Name: "i64"}
	pair := layout.Type{Kind: layout.KindStruct, Fields: []layout.Field{
		{Name: "left", Type: i64}, {Name: "right", Type: i64},
	}}
	scalars := slices.Repeat([]layout.Type{i64}, 7)
	plan, err := engine.Plan(Signature{Result: &pair, Parameters: append(scalars, pair, i64)})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Return.Classification.SizeBytes != 16 || !slices.Equal(plan.Return.Registers, []Register{"x0", "x1"}) ||
		!slices.Equal(plan.Arguments[6].Registers, []Register{"x6"}) ||
		plan.Arguments[7].Kind != LocationStack || plan.Arguments[8].Kind != LocationStack {
		t.Fatalf("unexpected AAPCS64 layout: %+v", plan)
	}
	plan, err = engine.Plan(Signature{Parameters: []layout.Type{pair, i64}})
	if err != nil || !slices.Equal(plan.Arguments[0].Registers, []Register{"x0", "x1"}) ||
		!slices.Equal(plan.Arguments[1].Registers, []Register{"x2"}) {
		t.Fatalf("unexpected register assignment: %+v, %v", plan, err)
	}
	tooBig := layout.Type{Kind: layout.KindStruct, Fields: append(slices.Clone(pair.Fields), layout.Field{Name: "other", Type: i64})}
	if _, err := engine.Classify(tooBig); err == nil || !strings.Contains(err.Error(), "16 bytes") {
		t.Fatalf("large ARM64 record accepted: %v", err)
	}
}
