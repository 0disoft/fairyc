package cli

import (
	"encoding/json"
	"io"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

func capabilities(args []string, out, stderr io.Writer) int {
	var id target.ID
	jsonFlag, details := false, false
	for len(args) > 0 {
		switch {
		case args[0] == "--target" && len(args) > 1 && args[1] != "" && id == "":
			id = target.ID(args[1])
			args = args[1:]
		case args[0] == "--json" && !jsonFlag:
			jsonFlag = true
		case args[0] == "--features" && !details:
			details = true
		default:
			return invocationError(stderr, "expected capabilities --json [--features] or capabilities --target <id> [--json]")
		}
		args = args[1:]
	}
	if !jsonFlag && id == "" {
		return invocationError(stderr, "expected --json or --target <id>")
	}
	version := "fairyc.capabilities/v1"
	var targets []map[string]any
	for _, t := range backend.Targets() {
		if id != "" && id != t {
			continue
		}
		row := map[string]any{"id": t, "c": backend.Supports(backend.C, t), "native": backend.Supports(backend.Native, t), "interpreter": backend.Supports(backend.Interpreter, t), "parallelC": backend.Policy(backend.C, t, backend.Parallel).Available()}
		if details || id != "" {
			version = "fairyc.capabilities/v2"
			features := map[backend.Kind]map[backend.Feature]backend.Support{}
			for _, k := range []backend.Kind{backend.C, backend.Native, backend.Interpreter} {
				features[k] = backend.Features(k, t)
			}
			row["features"] = features
			if spec, ok := target.Lookup(t); ok && spec.OperatingSystem == "linux" {
				queries, special := []string{}, []string{}
				for _, f := range hardware.Features() {
					if f.Arch != spec.Architecture {
						continue
					}
					queries = append(queries, f.Name)
					if hardware.Specializable(f.Name) {
						special = append(special, f.Name)
					}
				}
				row["hardware"] = map[string]any{"vectorWidths": hardware.Widths(), "cpuQueries": queries, "specializations": special}
			}
		}
		targets = append(targets, row)
	}
	if len(targets) == 0 {
		return invocationError(stderr, "unknown target")
	}
	report := map[string]any{"schemaVersion": version, "languages": []string{sdkstdlib.LanguageRevision, source.LanguageV2}, "defaultLanguage": source.LanguageV2, "targets": targets, "sdkByLanguage": map[string]string{sdkstdlib.LanguageRevision: sdkstdlib.Version, source.LanguageV2: sdkstdlib.NameFirstVersion}, "maxParallelJobs": parallel.MaxJobs}
	if json.NewEncoder(out).Encode(report) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
