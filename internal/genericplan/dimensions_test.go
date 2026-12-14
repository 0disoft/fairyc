package genericplan

import "testing"

func TestDimensionPlan(t *testing.T) {
	var p DimensionPlan
	args := []ConcreteArgument{{Type: "Vertex"}, {Dimension: 4096}}
	first, fresh := p.Begin("Buffer", args)
	if !fresh || first == "" {
		t.Fatal("missing specialization")
	}
	if next, fresh := p.Begin("Buffer", args); fresh || next != first {
		t.Fatal("duplicate specialization")
	}
	p.End()
	for _, bad := range []ConcreteArgument{{}, {Dimension: 4097}, {Type: "i32", Dimension: 4}} {
		if key, _ := p.Begin("Buffer", []ConcreteArgument{bad}); key != "" {
			t.Fatal(bad)
		}
	}
	for i := 1; i <= 255; i++ {
		if _, fresh := p.Begin("Buffer", []ConcreteArgument{{Dimension: uint64(i)}}); !fresh {
			t.Fatal(i)
		}
		p.End()
	}
	if key, _ := p.Begin("Buffer", []ConcreteArgument{{Dimension: 256}}); key != "" {
		t.Fatal("exceeded module budget")
	}
}
