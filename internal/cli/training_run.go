package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/cpu"
)

type trainingSession struct {
	ctx                           context.Context
	root, compiler, program, dest string
	stderr                        io.Writer
	plan                          trainingPlan
	dispatch                      []string
}

func (s *trainingSession) cli(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(s.ctx, 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.compiler, args...)
	cmd.Dir = s.root
	cmd.Stderr = s.stderr
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return string(data), err
}

func (s *trainingSession) build(options ...string) error {
	args := append([]string{"build", "--release", "--backend", "native"}, s.dispatch...)
	_, err := s.cli(append(args, options...)...)
	return err
}
func (s *trainingSession) raw(i int) string { return filepath.Join(s.dest, strconv.Itoa(i)+".profraw") }
func (s *trainingSession) execute(program string, generate, evaluate bool) ([]int64, error) {
	runs, codes := s.plan.Runs, s.plan.ExitCodes
	if evaluate {
		codes = s.plan.EvaluationExitCodes
		if s.plan.EvaluationRuns != nil {
			runs = s.plan.EvaluationRuns
		}
	}
	elapsed := make([]int64, len(runs))
	for i, args := range runs {
		ctx, cancel := context.WithTimeout(s.ctx, time.Minute)
		cmd := exec.CommandContext(ctx, filepath.Join(s.root, program), args...)
		cmd.Dir = s.root
		cmd.Args[0] = s.program // Keep argv[0] identical when running the baseline copy.
		cmd.Stderr = s.stderr
		if generate {
			cmd.Env = append(os.Environ(), "LLVM_PROFILE_FILE="+filepath.Join(s.root, s.raw(i)))
		}
		start := time.Now()
		err := cmd.Run()
		elapsed[i] = time.Since(start).Nanoseconds()
		ctxErr := ctx.Err()
		cancel()
		if ctxErr != nil {
			return nil, ctxErr
		}
		if err != nil && cmd.ProcessState == nil {
			return nil, err
		}
		if code := cmd.ProcessState.ExitCode(); code != codes[i] {
			return nil, fmt.Errorf("run %d exited with %d (expected %d)", i, code, codes[i])
		}
	}
	return elapsed, nil
}
func trainingTotal(row []int64) int64 {
	var total int64
	for _, n := range row {
		total += n
	}
	return total
}
func (s *trainingSession) measure() ([][]int64, int64, error) {
	var rows [][]int64
	var sums []int64
	for range 5 {
		row, err := s.execute(s.program, false, false)
		if err != nil {
			return nil, 0, err
		}
		rows = append(rows, row)
		sums = append(sums, trainingTotal(row))
	}
	slices.Sort(sums)
	return rows, sums[2], nil
}

func (s *trainingSession) tune(report map[string]any, base int64) error {
	chosen := map[string]int{}

	global := []string{}
	setDispatch := func() {
		s.dispatch = slices.Clone(global)
		if len(chosen) > 0 {
			b, _ := json.Marshal(chosen)
			s.dispatch = append(s.dispatch, "--dispatch-map", string(b))
		}
	}
	sample := func(values []int, name string, prior int64) (map[int]int64, int, int64, error) {
		samples := map[int]int64{}
		pick, best := 0, prior
		for _, v := range values {
			if _, ok := samples[v]; ok {
				continue
			}
			if name == "" {
				s.dispatch = []string{"--dispatch-min", strconv.Itoa(v)}
			} else {
				chosen[name] = v
				setDispatch()
				delete(chosen, name)
			}
			if err := s.build(); err != nil {
				return nil, 0, 0, err
			}
			_, duration, err := s.measure()
			if err != nil {
				return nil, 0, 0, err
			}
			samples[v] = duration
			if duration < best {
				best = duration
				pick = v
			}
		}
		if float64(best) >= float64(prior)*0.97 {
			return samples, 0, prior, nil
		}
		return samples, pick, best, nil
	}
	medians, floor, last, err := sample(s.plan.DispatchMinBytes, "", base)
	if err != nil {
		return err
	}
	medians[0] = base
	if floor != 0 {
		global = []string{"--dispatch-min", strconv.Itoa(floor)}
	}
	// Each accepted coordinate stays active while measuring the next one.
	for _, group := range []struct {
		prefix     string
		candidates map[string][]int
	}{
		{"function", s.plan.FunctionFloors}, {"variant", s.plan.VariantFloors},
	} {
		if group.prefix == "variant" && len(group.candidates) == 0 {
			continue
		}
		winners := map[string]int{}
		timings := map[string]map[int]int64{}
		for _, key := range slices.Sorted(maps.Keys(group.candidates)) {
			values, pick, next, err := sample(group.candidates[key], key, last)
			if err != nil {
				return err
			}
			timings[key] = values
			if pick != 0 {
				chosen[key] = pick
				winners[key] = pick
				last = next
			}
		}
		report[group.prefix+"Floors"] = winners
		report[group.prefix+"MediansNs"] = timings
	}
	setDispatch()
	report["dispatchMinBytes"] = floor
	report["dispatchMedianNs"] = medians
	return nil
}

func (s *trainingSession) evaluate(report map[string]any, baseline string) error {
	var rows [2][][]int64
	programs := [2]string{baseline, s.program}
	ratios := make([]float64, 7)
	wins := 0
	for i := range ratios {
		for j := range 2 {
			k := (i + j) % 2
			row, err := s.execute(programs[k], false, true)
			if err != nil {
				return err
			}
			rows[k] = append(rows[k], row)
		}
		ratios[i] = float64(trainingTotal(rows[1][i])) / float64(max(1, trainingTotal(rows[0][i])))
		if ratios[i] < 1 {
			wins++
		}
	}
	if len(s.plan.VariantFloors) > 0 {
		// Weight each evaluation workload equally, regardless of process duration.
		var logSum float64
		for i := range rows[0] {
			for j, base := range rows[0][i] {
				logSum += math.Log(float64(max(1, base)) / float64(max(1, rows[1][i][j])))
			}
		}
		report["evaluationGeomeanSpeedup"] = math.Exp(logSum / float64(len(rows[0])*len(rows[0][0])))
	}
	slices.Sort(ratios)
	middle := ratios[3]
	for i, v := range ratios {
		ratios[i] = math.Abs(v - middle)
	}
	slices.Sort(ratios)
	mad := ratios[3]
	report["evaluationBaselineNs"] = rows[0]
	report["evaluationTrainedNs"] = rows[1]
	report["heldOut"] = s.plan.EvaluationRuns != nil
	report["medianRatio"] = middle
	report["ratioMAD"] = mad
	report["applyProfile"] = middle <= 0.95 && mad <= 0.05 && wins >= 6
	return nil
}

func trainProfile(ctx context.Context, root, exe, plan, dest string, stderr io.Writer) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	p, data, err := readTrainingPlan(filepath.Join(root, plan))
	if err != nil {
		return err
	}
	for key := range p.VariantFloors {
		_, isa, _ := strings.Cut(key, "@")
		if isa == "avx2" && !cpu.X86.HasAVX2 || isa == "avx512f" && !cpu.X86.HasAVX512F {
			return fmt.Errorf("training CPU does not support %s", isa)
		}
	}
	s := trainingSession{ctx: ctx, root: root, compiler: exe, program: filepath.Join("build", p.Program), dest: dest, stderr: stderr, plan: p}
	workspace, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer workspace.Close()
	if dest == trainingDir {
		if err = workspace.MkdirAll("build", 0755); err != nil {
			return err
		}
	}
	if err = workspace.Mkdir(dest, 0700); err != nil {
		return err
	}
	saved := filepath.Join(dest, "plan.json")
	if err = workspace.WriteFile(saved, data, 0600); err != nil {
		return err
	}
	identity := func() (map[string]any, error) { return trainingInputs(ctx, root, exe, filepath.Join(root, saved)) }
	original, err := identity()
	if err != nil {
		return err
	}
	report := maps.Clone(original)
	if err = s.build(); err != nil {
		return err
	}
	before, base, err := s.measure()
	if err != nil {
		return err
	}
	baseline := filepath.Join(dest, "baseline")
	image, err := workspace.ReadFile(s.program)
	if err != nil {
		return err
	}
	if err = workspace.WriteFile(baseline, image, 0700); err != nil {
		return err
	}
	defer workspace.Remove(baseline)
	if err = s.tune(report, base); err != nil {
		return err
	}
	if err = s.build("--pgo-generate"); err != nil {
		return err
	}
	if _, err = s.execute(s.program, true, false); err != nil {
		return err
	}
	profile := filepath.Join(dest, "train.profdata")
	merge := []string{"profile", "merge"}
	for i := range p.Runs {
		merge = append(merge, s.raw(i))
	}
	if _, err = s.cli(append(merge, "--output", profile)...); err != nil {
		return err
	}
	summary, err := s.cli("profile", "inspect", profile)
	if err != nil {
		return err
	}
	if err = s.build("--pgo-use", profile); err != nil {
		return err
	}
	after, trained, err := s.measure()
	if err != nil {
		return err
	}
	if err = s.evaluate(report, baseline); err != nil {
		return err
	}
	current, err := identity()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(original, current) {
		return fmt.Errorf("training inputs changed during measurement")
	}
	hash, err := trainingHash(filepath.Join(root, profile))
	if err != nil {
		return err
	}
	report["schema"] = "fairyc.training/v2"
	report["profileSHA256"] = hash
	report["baselineNs"] = before
	report["trainedNs"] = after
	report["baselineMedianNs"] = base
	report["trainedMedianNs"] = trained
	report["summary"] = summary
	report["buildOptions"] = append(s.dispatch, "--pgo-use", profile)
	data, err = json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return workspace.WriteFile(filepath.Join(dest, "report.json"), data, 0600)
}
