package cbackend

import (
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

func TestDevelopmentPartitionIsolation(t *testing.T) {
	const include = "#include \"fy_bootstrap.h\"\n"
	functions := []mir.Function{
		{Name: "a::start", Span: hir.Span{Package: 1, Source: "lib.fy"}},
		{Name: "b::work", Span: hir.Span{Package: 2, Source: "lib.fy"}},
		{Name: "b::helper", Span: hir.Span{Package: 2, Source: "lib.fy"}},
	}
	bodies := unitBodies{functions: []string{"a", "b", "c"}}
	before := developmentGroups(functions, bodies, include)
	bodies.functions[0] = strings.Repeat("a", 400<<10)
	after := developmentGroups(functions, bodies, include)
	if len(before) != 2 || len(after) != 2 || before[1] != include+"bc" || !slices.Equal(before[1:], after[1:]) {
		t.Fatal("package boundary changed")
	}
	src := include + "int fy_fn_1(int fy_l_4) { return fy_fn_2(fy_l_4); }"
	protos := []string{"int fy_fn_0(void);\n", "int fy_fn_1(int);\n", "int fy_fn_2(int);\n"}
	got := localPrototypes(src, include, protos)
	if !strings.HasPrefix(got, include+protos[1]+protos[2]) || strings.Contains(got, "fy_fn_0") {
		t.Fatal(got)
	}
	original := stableTokens(got, stableFunctionNames(functions))
	functions = append([]mir.Function{{Name: "a::inserted"}}, functions...)
	shifted := strings.NewReplacer("fy_fn_1", "fy_fn_2", "fy_fn_2", "fy_fn_3", "fy_l_4", "fy_l_50").Replace(got)
	if actual := stableTokens(shifted, stableFunctionNames(functions)); actual != original {
		t.Fatalf("ordinal drift: %q vs %q", actual, original)
	}
}

func TestDevelopmentPrivateTokens(t *testing.T) {
	const retained = `"fy_l_42" /* fy_fn_0 */ other_fy_fn_0 fy_l_42_suffix`
	src := retained + " fy_l_42 fy_l_3 fy_l_42 fy_fn_0"
	if got := stableTokens(src, []string{"fy_fn_stable"}); got != retained+" fy_l_0 fy_l_1 fy_l_0 fy_fn_stable" {
		t.Fatal(got)
	}
}

func TestCompactDevelopmentGroups(t *testing.T) {
	f := []mir.Function{
		{Span: hir.Span{Package: 2, Source: "dep.fy"}},
		{Span: hir.Span{Package: 1, Source: "main.fy"}},
		{Span: hir.Span{Package: 3, Source: "other.fy"}},
		{Span: hir.Span{Package: 1, Source: "work.fy"}},
		{Span: hir.Span{Package: 2, Source: "dep.fy"}, InlineBody: "inline"},
	}
	b := unitBodies{dropHelpers: []string{"drop"}, functions: []string{"dep", "main", "other", "work", "inline"}}
	got := compactDevelopmentGroups(f, b, "#", 1)
	if !slices.Equal(got, []string{"#dropdepother", "#main", "#work"}) {
		t.Fatal(got)
	}
}
