package cli

import (
	"encoding/json"
	"github.com/0disoft/fairyc/internal/hir"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

func capabilities(args []string, out, stderr io.Writer) int {
	var id target.ID
	var operation string
	var kind backend.Kind
	matrix, plans, frames := false, false, false
	jsonFlag, details := false, false
	for len(args) > 0 {
		switch {
		case args[0] == "--frame-contract" && !frames:
			frames = true
		case args[0] == "--lowering" && !plans:
			plans = true
		case args[0] == "--matrix" && !matrix:
			matrix = true
		case args[0] == "--operation" && len(args) > 1 && operation == "":
			operation = strings.Replace(args[1], ".", "::", 1)
			args = args[1:]
			if _, ok := hir.VectorOperation(operation); !ok {
				return invocationError(stderr, "unknown fixed SIMD operation")
			}
		case args[0] == "--backend" && len(args) > 1 && kind == "":
			kind = backend.Kind(args[1])
			args = args[1:]
			if kind != backend.Native && kind != backend.C && kind != backend.Interpreter {
				return invocationError(stderr, "unknown backend")
			}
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
	matrix = plans || matrix || operation != "" || kind != ""
	if frames {
		if !jsonFlag || matrix || details || (id != "" && id != target.Wasm32Emscripten) {
			return invocationError(stderr, "expected capabilities --frame-contract --json [--target wasm32-unknown-emscripten]")
		}
		if json.NewEncoder(out).Encode(map[string]any{"schema": "fairyc.frame-capabilities/v1", "target": target.Wasm32Emscripten, "profiles": cdriver.FrameContracts()}) != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if !matrix && !jsonFlag && id == "" {
		return invocationError(stderr, "expected --json or --target <id>")
	}
	version := "fairyc.capabilities/v1"
	var targets []map[string]any
	ids := backend.Targets()
	if _, registered := target.Lookup(id); registered && !slices.Contains(ids, id) {
		ids = []target.ID{id}
	}
	for _, t := range ids {
		if id != "" && id != t {
			continue
		}
		row := map[string]any{"id": t, "c": backend.Supports(backend.C, t), "native": backend.Supports(backend.Native, t), "interpreter": backend.Supports(backend.Interpreter, t), "parallelC": backend.Policy(backend.C, t, backend.Parallel).Available()}
		if admission := target.Operations(t, target.Host{}); admission.Reason != "" {
			row["admission"] = admission
		}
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
		if matrix {
			version = "fairyc.capabilities/v3"
			row["fixedSIMD"] = vectorMatrix(t, kind, operation)
			if plans {
				version = "fairyc.capabilities/v4"
				row["lowering"] = vectorPlans(t, kind, operation)
			}
		}
		targets = append(targets, row)
	}
	if len(targets) == 0 {
		return invocationError(stderr, "unknown target")
	}
	report := map[string]any{"schemaVersion": version, "languages": []string{sdkstdlib.LanguageRevision, source.LanguageV2, source.LanguageV3, source.LanguageV4}, "defaultLanguage": source.LanguageV3, "targets": targets, "sdkByLanguage": map[string]string{sdkstdlib.LanguageRevision: sdkstdlib.Version, source.LanguageV2: sdkstdlib.NameFirstVersion, source.LanguageV3: sdkstdlib.NameFirstVersion, source.LanguageV4: sdkstdlib.NameFirstVersion}, "maxParallelJobs": parallel.MaxJobs}
	if json.NewEncoder(out).Encode(report) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func vectorMatrix(id target.ID, filter backend.Kind, operation string) map[string]map[backend.Kind][]string {
	rows := map[string]map[backend.Kind][]string{}
	hir.EachVectorOperation(func(op hir.VectorOp) {
		if operation != "" && operation != op.Name {
			return
		}
		row := map[backend.Kind][]string{}
		for _, k := range []backend.Kind{backend.C, backend.Native, backend.Interpreter} {
			if filter != "" && filter != k {
				continue
			}
			shapes := []string{}
			hardware.EachFixed(func(s hardware.Shape) {
				v, _ := hir.SIMDType(s.Name(), true)
				if path := backend.VectorPolicy(k, id, op.Name, v).Path; path != "unsupported" && path != "guarded-only" {
					shapes = append(shapes, s.Name())
				}
			})
			slices.Sort(shapes)
			row[k] = shapes
		}
		rows[strings.Replace(op.Name, "::", ".", 1)] = row
	})
	return rows
}

func vectorPlans(id target.ID, filter backend.Kind, operation string) map[string]map[backend.Kind]map[string]backend.VectorPlan {
	rows := map[string]map[backend.Kind]map[string]backend.VectorPlan{}
	hir.EachVectorOperation(func(op hir.VectorOp) {
		if operation != "" && operation != op.Name {
			return
		}
		row := map[backend.Kind]map[string]backend.VectorPlan{}
		for _, k := range []backend.Kind{backend.Native, backend.C, backend.Interpreter} {
			if filter != "" && filter != k {
				continue
			}
			row[k] = map[string]backend.VectorPlan{}
			hardware.EachFixed(func(s hardware.Shape) {
				v, _ := hir.SIMDType(s.Name(), true)
				row[k][s.Name()] = backend.VectorPolicy(k, id, op.Name, v)
			})
		}
		rows[strings.Replace(op.Name, "::", ".", 1)] = row
	})
	return rows
}
