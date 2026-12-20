package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"
)

type trainingPlan struct {
	StrictEvaluation                                 bool
	ReverseBuildLimit                                int
	Program                                          string
	Runs, EvaluationRuns                             [][]string
	ExitCodes, EvaluationExitCodes, DispatchMinBytes []int
	FunctionFloors, VariantFloors                    map[string][]int
}

// Preserve v1 plan hashes (sorted keys, ASCII escapes and spaced separators).
func canonicalTrainingJSON(v any) string {
	switch x := v.(type) {
	case map[string]any:
		entries := []string{}
		for _, key := range slices.Sorted(maps.Keys(x)) {
			entries = append(entries, canonicalTrainingJSON(key)+": "+canonicalTrainingJSON(x[key]))
		}
		return "{" + strings.Join(entries, ", ") + "}"
	case []any:
		values := make([]string, len(x))
		for i, item := range x {
			values[i] = canonicalTrainingJSON(item)
		}
		return "[" + strings.Join(values, ", ") + "]"
	case string:
		var b strings.Builder
		b.WriteByte('"')
		for _, r := range x {
			switch {
			case r > 126:
				for _, unit := range utf16.Encode([]rune{r}) {
					fmt.Fprintf(&b, "\\u%04x", unit)
				}
			case r < 32 || r == '"' || r == '\\':
				raw, _ := json.Marshal(string(r))
				b.Write(raw[1 : len(raw)-1])
			default:
				b.WriteRune(r)
			}
		}
		b.WriteByte('"')
		return b.String()
	default:
		raw, _ := json.Marshal(x)
		return string(raw)
	}
}
func readTrainingPlan(path string) (trainingPlan, []byte, error) {
	var p trainingPlan
	data, err := os.ReadFile(path)
	if err != nil {
		return p, nil, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return p, nil, err
	}
	var fields map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err = dec.Decode(&fields); err != nil {
		return p, nil, err
	}
	invalid := fmt.Errorf("invalid training plan")
	if !filepath.IsLocal(p.Program) || filepath.Base(p.Program) != p.Program || p.Program == "." {
		return p, nil, fmt.Errorf("expected a program basename")
	}
	if _, ok := fields["program"].(string); !ok {
		return p, nil, invalid
	}
	for _, key := range []string{"runs", "evaluationRuns", "exitCodes", "evaluationExitCodes", "dispatchMinBytes", "functionFloors", "variantFloors", "dependencies", "strictEvaluation", "reverseBuildLimit"} {
		if v, ok := fields[key]; ok && containsTrainingNull(v) {
			return p, nil, invalid
		}
	}
	validRuns := func(runs [][]string, codes []int) bool {
		if len(runs) < 1 || len(runs) > 64 || codes != nil && len(codes) != len(runs) {
			return false
		}
		for _, v := range codes {
			if v < 0 || v > 255 {
				return false
			}
		}
		return true
	}
	if !validRuns(p.Runs, p.ExitCodes) {
		return p, nil, fmt.Errorf("expected 1..64 runs and one exit code per run")
	}
	if p.ExitCodes == nil {
		p.ExitCodes = make([]int, len(p.Runs))
	}
	eval := p.EvaluationRuns
	if eval == nil {
		eval = p.Runs
		if p.EvaluationExitCodes == nil {
			p.EvaluationExitCodes = p.ExitCodes
		}
	}
	if !validRuns(eval, p.EvaluationExitCodes) {
		return p, nil, fmt.Errorf("invalid evaluation runs or exit codes")
	}
	if p.EvaluationExitCodes == nil {
		p.EvaluationExitCodes = make([]int, len(eval))
	}
	validFloors := func(values []int) bool {
		return len(values) <= 8 && !slices.ContainsFunc(values, func(n int) bool { return n < 1 || n > 1<<30 })
	}
	if !validFloors(p.DispatchMinBytes) || len(p.FunctionFloors) > 16 || len(p.VariantFloors) > 32 {
		return p, nil, invalid
	}
	for name, values := range p.FunctionFloors {
		if name == "" || strings.Contains(name, "@") || len(values) == 0 || !validFloors(values) {
			return p, nil, fmt.Errorf("invalid function floor candidates")
		}
	}
	if p.ReverseBuildLimit < 0 || p.ReverseBuildLimit > 8 {
		return p, nil, fmt.Errorf("reverseBuildLimit must be in 0..8")
	}
	if p.ReverseBuildLimit > 0 && len(p.DispatchMinBytes)+len(p.FunctionFloors)+len(p.VariantFloors) == 0 {
		return p, nil, fmt.Errorf("reverse search requires dispatch candidates")
	}
	if len(p.VariantFloors) > 0 || p.StrictEvaluation || p.ReverseBuildLimit > 0 {
		if p.EvaluationRuns == nil {
			return p, nil, fmt.Errorf("strict evaluation, reverse search or variant tuning requires evaluationRuns")
		}
		for _, run := range p.Runs {
			if slices.ContainsFunc(eval, func(other []string) bool { return slices.Equal(run, other) }) {
				return p, nil, fmt.Errorf("evaluation overlaps training runs")
			}
		}
		for key, values := range p.VariantFloors {
			name, isa, _ := strings.Cut(key, "@")
			if name == "" || (isa != "avx2" && isa != "avx512f") || len(values) == 0 || !validFloors(values) {
				return p, nil, fmt.Errorf("invalid variant floor candidates for %q", key)
			}
		}
	}
	return p, []byte(canonicalTrainingJSON(fields)), nil
}
func containsTrainingNull(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case []any:
		return slices.ContainsFunc(x, containsTrainingNull)
	case map[string]any:
		for _, item := range x {
			if containsTrainingNull(item) {
				return true
			}
		}
	}
	return false
}
