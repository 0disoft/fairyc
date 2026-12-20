package cli

import (
	"fmt"
	"math"
	"reflect"
	"slices"
)

const evaluationPairs = 7

type trainingStats struct {
	MedianRatio float64 `json:"medianRatio"`
	RatioMAD    float64 `json:"ratioMAD"`
	Wins        int     `json:"wins"`
}

type workloadDecision struct {
	trainingStats
	Index  int    `json:"index"`
	Reason string `json:"reason,omitempty"`
}

type trainingDecision struct {
	trainingStats
	Status    string             `json:"status"`
	Reason    string             `json:"reason,omitempty"`
	Workloads []workloadDecision `json:"workloads"`
}

func pairedStats(rows [2][][]int64, index int) trainingStats {
	var ratios [evaluationPairs]float64
	var stats trainingStats
	for i := range ratios {
		a, b := rows[0][i], rows[1][i]
		if index >= 0 {
			a, b = a[index:index+1], b[index:index+1]
		}
		ratios[i] = float64(trainingTotal(b)) / float64(max(1, trainingTotal(a)))
		if ratios[i] < 1 {
			stats.Wins++
		}
	}
	slices.Sort(ratios[:])
	stats.MedianRatio = ratios[len(ratios)/2]
	for i, v := range ratios {
		ratios[i] = math.Abs(v - stats.MedianRatio)
	}
	slices.Sort(ratios[:])
	stats.RatioMAD = ratios[len(ratios)/2]
	return stats
}

func assessTraining(rows [2][][]int64, strict bool) trainingDecision {
	d := trainingDecision{trainingStats: pairedStats(rows, -1), Status: "apply"}
	switch {
	case d.RatioMAD > 0.05:
		d.Status, d.Reason = "defer", "aggregate-variance"
	case d.MedianRatio > 0.95:
		d.Status, d.Reason = "reject", "insufficient-speedup"
	case d.Wins < 6:
		d.Status, d.Reason = "reject", "insufficient-wins"
	}
	if !strict {
		return d
	}
	for i := range rows[0][0] {
		w := workloadDecision{trainingStats: pairedStats(rows, i), Index: i}
		switch {
		case w.RatioMAD > 0.05:
			w.Reason = "workload-variance"
			d.Status, d.Reason = "defer", w.Reason
		case w.MedianRatio > 1.05:
			w.Reason = "workload-regression"
			if d.Status != "defer" {
				d.Status, d.Reason = "reject", w.Reason
			}
		}
		d.Workloads = append(d.Workloads, w)
	}
	return d
}

func verifyStrictEvaluation(p trainingPlan, r trainingResult) error {
	invalid := fmt.Errorf("invalid strict training evaluation")
	if !r.HeldOut || r.Schema != "fairyc.training/v2" || r.ApplyProfile == nil || r.StrictEvaluation == nil {
		return invalid
	}
	rows := [2][][]int64{r.EvaluationBaselineNs, r.EvaluationTrainedNs}
	for _, matrix := range rows {
		if len(matrix) != evaluationPairs {
			return invalid
		}
		for _, row := range matrix {
			if len(row) != len(p.EvaluationRuns) || slices.ContainsFunc(row, func(n int64) bool { return n <= 0 || n > math.MaxInt64/64 }) {
				return invalid
			}
		}
	}
	d := assessTraining(rows, true)
	if !reflect.DeepEqual(d, *r.StrictEvaluation) || *r.ApplyProfile != (d.Status == "apply") {
		return invalid
	}
	return nil
}
