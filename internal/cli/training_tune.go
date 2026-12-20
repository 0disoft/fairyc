package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/llvmbackend"
)

type dispatchInput struct {
	Function            string
	DispatchExplanation *llvmbackend.DispatchDetails
}

type dispatchChoice struct {
	global int
	floors map[string]int
}

func (c dispatchChoice) with(key string, n int) dispatchChoice {
	if key == "" {
		c.global = n
		return c
	}
	c.floors = maps.Clone(c.floors)
	if n == 0 {
		delete(c.floors, key)
	} else {
		c.floors[key] = n
	}
	return c
}

func (c dispatchChoice) args() []string {
	var args []string
	if c.global != 0 {
		args = []string{"--dispatch-min", strconv.Itoa(c.global)}
	}
	if len(c.floors) > 0 {
		b, _ := json.Marshal(c.floors)
		args = append(args, "--dispatch-map", string(b))
	}
	return args
}

// Input and probe order are fixed for the session. Only emitted element
// comparisons distinguish two candidate configurations.
func (c dispatchChoice) signature(inputs []dispatchInput) string {
	var gates []int
	for _, in := range inputs {
		if p := in.DispatchExplanation; p != nil {
			gates = append(gates, p.CandidateElements(in.Function, c.global, c.floors)...)
		}
	}
	return fmt.Sprint(gates)
}

func (s *trainingSession) tune(report map[string]any, base int64) error {
	var inputs []dispatchInput
	if s.plan.ReverseBuildLimit > 0 {
		start := time.Now()
		data, err := s.cli("inspect", "--release", "--json", "--explain-dispatch")
		if err != nil {
			return err
		}
		report["dispatchInspectionNs"] = time.Since(start).Nanoseconds()
		if err = json.Unmarshal([]byte(data), &inputs); err != nil {
			return err
		}
	}
	chosen, err := tuneDispatch(s.plan, inputs, report, base, func(c dispatchChoice) (int64, error) {
		s.dispatch = c.args()
		if err := s.build(); err != nil {
			return 0, err
		}
		_, duration, err := s.measure()
		return duration, err
	})
	s.dispatch = chosen.args()
	return err
}

func tuneDispatch(plan trainingPlan, inputs []dispatchInput, report map[string]any, base int64, measure func(dispatchChoice) (int64, error)) (dispatchChoice, error) {
	chosen := dispatchChoice{floors: map[string]int{}}
	keys := []string{""}
	keys = append(keys, slices.Sorted(maps.Keys(plan.FunctionFloors))...)
	keys = append(keys, slices.Sorted(maps.Keys(plan.VariantFloors))...)
	seen := map[string]bool{}
	if plan.ReverseBuildLimit > 0 {
		seen[chosen.signature(inputs)] = true
		valid := map[string]bool{}
		for _, in := range inputs {
			if p := in.DispatchExplanation; p != nil {
				valid[in.Function] = true
				for _, v := range p.Branches {
					valid[in.Function+"@"+v.Feature] = true
				}
			}
		}
		for _, key := range keys[1:] {
			if !valid[key] {
				return chosen, fmt.Errorf("unknown automatic dispatch candidate %q", key)
			}
		}
	}
	last := base
	forward := map[string]map[int]int64{}
	reverse := map[string]map[int]int64{}
	builds, skipped := 0, 0
	sample := func(key string, back bool) error {
		values := plan.DispatchMinBytes
		if key != "" {
			values = plan.FunctionFloors[key]
			if strings.Contains(key, "@") {
				values = plan.VariantFloors[key]
			}
		}
		samples := map[int]int64{}
		if back {
			values = append([]int{0}, values...)
			reverse[key] = samples
		} else {
			forward[key] = samples
		}
		winner, best := chosen, last
		for _, v := range values {
			if back && builds >= plan.ReverseBuildLimit {
				break
			}
			if _, ok := samples[v]; ok {
				continue
			}
			trial := chosen.with(key, v)
			if plan.ReverseBuildLimit > 0 {
				sig := trial.signature(inputs)
				if seen[sig] {
					skipped++
					continue
				}
				seen[sig] = true
			}
			if back {
				builds++
			}
			n, err := measure(trial)
			if err != nil {
				return err
			}
			samples[v] = n
			if n < best {
				winner, best = trial, n
			}
		}
		if float64(best) < float64(last)*0.97 {
			chosen, last = winner, best
		}
		return nil
	}
	for _, key := range keys {
		if err := sample(key, false); err != nil {
			return chosen, err
		}
	}
	forward[""][0] = base
	if plan.ReverseBuildLimit > 0 {
		start := time.Now()
		report["forwardDispatchOptions"] = chosen.args()
		report["forwardTrainingMedianNs"] = last
		for _, key := range slices.Backward(keys) {
			if builds >= plan.ReverseBuildLimit {
				break
			}
			if err := sample(key, true); err != nil {
				return chosen, err
			}
		}
		report["reverseElapsedNs"] = time.Since(start).Nanoseconds()
		report["reverseBuilds"] = builds
		report["reverseMediansNs"] = reverse
		report["skippedEquivalentCandidates"] = skipped
		report["finalTrainingMedianNs"] = last
	}
	report["dispatchMinBytes"] = chosen.global
	report["dispatchMedianNs"] = forward[""]
	for prefix, group := range map[string]map[string][]int{"function": plan.FunctionFloors, "variant": plan.VariantFloors} {
		if prefix == "variant" && len(group) == 0 {
			continue
		}
		winners := map[string]int{}
		timings := map[string]map[int]int64{}
		for key := range group {
			if n := chosen.floors[key]; n != 0 {
				winners[key] = n
			}
			timings[key] = forward[key]
		}
		report[prefix+"Floors"] = winners
		report[prefix+"MediansNs"] = timings
	}
	return chosen, nil
}
