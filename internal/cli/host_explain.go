package cli

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/hostlibrary"
	"github.com/0disoft/fairyc/internal/nativeinput"
)

const hostReportSchema = "fairyc.host-build/v1"

type hostBuildReport struct {
	Configuration string   `json:"configurationSha256"`
	Schema        string   `json:"schema"`
	Status        string   `json:"status"`
	Output        string   `json:"output"`
	Comparison    string   `json:"comparison"`
	Changes       []string `json:"changes"`
	hostlibrary.Observation
}

func (r hostBuildReport) validBaseline() bool {
	valid := func(s string) bool { _, err := hex.DecodeString(s); return len(s) == 64 && err == nil }
	p := r.Plan
	if r.Schema != hostReportSchema || r.Status != "published" || p.Target == "" || p.Profile == "" || len(p.Units) == 0 || len(p.Link) == 0 || len(p.Inputs) == 0 || !valid(r.Lock) || !valid(r.Image) || !valid(r.Compiler) || len(r.Preprocessed) != len(p.Units) {
		return false
	}
	if r.Configuration != "" && r.Configuration != p.ConfigurationDigest() {
		return false
	}
	inputs := map[string]bool{}
	for _, f := range p.Inputs {
		if f.Name == "" || inputs[f.Name] || f.Kind == "" || !valid(f.SHA256) {
			return false
		}
		inputs[f.Name] = true
	}
	for _, u := range p.Units {
		if !inputs[u.Source] || !valid(r.Preprocessed[u.Source]) || len(u.Preprocess) == 0 || len(u.Compile) == 0 {
			return false
		}
		delete(inputs, u.Source)
	}
	return true
}

func readHostBaseline(ctx context.Context, root, path string) (*hostBuildReport, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	b, err := nativeinput.Read(dir, path, 1<<20, (nativeinput.LoadOptions{Context: ctx}).WithDefaults())
	if err != nil {
		return nil, err
	}
	var prev hostBuildReport
	if !utf8.Valid(b) || json.Unmarshal(b, &prev) != nil || !prev.validBaseline() {
		return nil, fmt.Errorf("expected a published %s report", hostReportSchema)
	}
	return &prev, nil
}

// A baseline explains observed differences only. Never authorize publication
// or select tool arguments from the baseline.
func hostReport(obs hostlibrary.Observation, prev *hostBuildReport, output, status string) hostBuildReport {
	r := hostBuildReport{Configuration: obs.Plan.ConfigurationDigest(), Schema: hostReportSchema, Status: status, Output: output, Comparison: "unavailable", Changes: []string{}, Observation: obs}
	if prev == nil {
		return r
	}
	a, b := prev.Plan, obs.Plan
	if prev.Compiler != obs.Compiler {
		r.Changes = append(r.Changes, "compiler")
	}
	if a.ConfigurationDigest() != r.Configuration {
		r.Changes = append(r.Changes, "configuration")
	}
	before := make(map[string]hostlibrary.Input)
	for _, f := range a.Inputs {
		before[f.Name] = f
	}
	for _, f := range b.Inputs {
		if before[f.Name] != f {
			r.Changes = append(r.Changes, f.Kind+":"+f.Name)
		}
		delete(before, f.Name)
	}
	if len(before) > 0 {
		r.Changes = append(r.Changes, "removed_inputs")
	}
	if !maps.Equal(prev.Preprocessed, obs.Preprocessed) {
		for _, u := range b.Units {
			if prev.Preprocessed[u.Source] != obs.Preprocessed[u.Source] {
				r.Changes = append(r.Changes, "preprocessed:"+u.Source)
			}
		}
	}
	if prev.Image != obs.Image {
		r.Changes = append(r.Changes, "image")
	}
	if len(r.Changes) == 0 && prev.Lock != obs.Lock {
		r.Changes = append(r.Changes, "lock")
	}
	r.Comparison = "unchanged"
	if len(r.Changes) > 0 {
		r.Comparison = "changed"
	}
	return r
}
