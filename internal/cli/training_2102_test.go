package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

func TestV2102Plan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	for _, tc := range []struct {
		extra string
		valid bool
	}{
		{`"strictEvaluation":true`, false},
		{`"strictEvaluation":true,"evaluationRuns":[["a"]]`, false},
		{`"strictEvaluation":true,"evaluationRuns":[["b"]]`, true},
		{`"reverseBuildLimit":1`, false},
		{`"reverseBuildLimit":9,"evaluationRuns":[["b"]]`, false},
		{`"reverseBuildLimit":8,"evaluationRuns":[["b"]]`, true},
		{`"reverseBuildLimit":null`, false},
		{`"strictEvaluation":false`, true},
	} {
		data := `{"program":"x","runs":[["a"]],"dispatchMinBytes":[32],` + tc.extra + "}"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := readTrainingPlan(path); (err == nil) != tc.valid {
			t.Fatal(data, err)
		}
	}
}

func TestV2102Strict(t *testing.T) {
	for _, tc := range []struct {
		short          []int64
		status, reason string
	}{
		{[]int64{105}, "apply", ""},
		{[]int64{106}, "reject", "workload-regression"},
		{[]int64{80, 90, 90, 100, 110, 110, 120}, "defer", "workload-variance"},
	} {
		var rows [2][][]int64
		for i := range evaluationPairs {
			rows[0] = append(rows[0], []int64{10000, 100})
			rows[1] = append(rows[1], []int64{8000, tc.short[i%len(tc.short)]})
		}
		if assessTraining(rows, false).Status != "apply" {
			t.Fatal("legacy aggregate changed")
		}
		d := assessTraining(rows, true)
		if d.Status != tc.status || d.Workloads[1].Reason != tc.reason {
			t.Fatal(d)
		}
		apply := d.Status == "apply"
		p := trainingPlan{EvaluationRuns: [][]string{{"a"}, {"b"}}}
		r := trainingResult{Schema: "fairyc.training/v2", HeldOut: true, StrictEvaluation: &d, ApplyProfile: &apply, EvaluationBaselineNs: rows[0], EvaluationTrainedNs: rows[1]}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var saved trainingResult
		if err = json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if err = verifyStrictEvaluation(p, saved); err != nil {
			t.Fatal(err)
		}
		*saved.ApplyProfile = !apply
		if verifyStrictEvaluation(p, saved) == nil {
			t.Fatal("accepted inconsistent decision")
		}
		saved.ApplyProfile = &apply
		saved.EvaluationTrainedNs[0] = nil
		if verifyStrictEvaluation(p, saved) == nil {
			t.Fatal("accepted incomplete measurements")
		}
	}
}

func TestV2102Reverse(t *testing.T) {
	var inputs []dispatchInput
	for _, name := range []string{"a", "b"} {
		f := mir.Function{Name: name, ParameterTypes: []hir.Type{hir.TypeUSize}}
		p := llvmbackend.ExplainDispatch(target.X8664LinuxGNU, &f, 0, nil)
		inputs = append(inputs, dispatchInput{name, &p})
	}
	plan := trainingPlan{ReverseBuildLimit: 1, DispatchMinBytes: []int{1, 32, 64, 96}, FunctionFloors: map[string][]int{"a": {128, 128}}}
	report := map[string]any{}
	var trials []string
	chosen, err := tuneDispatch(plan, inputs, report, 100, func(c dispatchChoice) (int64, error) {
		trials = append(trials, c.signature(inputs))
		if len(trials) > 4 {
			t.Fatal("exceeded budget")
		}
		return []int64{90, 95, 80, 70}[len(trials)-1], nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(trials, []string{"[1024 64 1024 64]", "[1024 96 1024 96]", "[1024 128 1024 64]", "[1024 128 1024 32]"}) {
		t.Fatal(trials)
	}
	if chosen.global != 0 || chosen.floors["a"] != 128 || report["reverseBuilds"] != 1 || report["finalTrainingMedianNs"] != int64(70) {
		t.Fatal(chosen, report)
	}
}

func TestV2102DefaultTuning(t *testing.T) {
	plan := trainingPlan{DispatchMinBytes: []int{32, 32}, FunctionFloors: map[string][]int{"f": {128}}, VariantFloors: map[string][]int{"f@avx2": {256}}}
	report := map[string]any{}
	calls := 0
	c, err := tuneDispatch(plan, nil, report, 100, func(c dispatchChoice) (int64, error) {
		calls++
		if calls == 3 && c.floors["f"] != 128 {
			t.Fatal(c)
		}
		return []int64{97, 90, 80}[calls-1], nil
	})
	if err != nil || calls != 3 || c.global != 0 || c.floors["f@avx2"] != 256 || report["reverseBuilds"] != nil {
		t.Fatal(err, c, report)
	}
}
