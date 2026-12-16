package cli

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cstdlibcontract"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
	"io"
	"slices"
	"strings"
)

func inspectCompatibility(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	id := target.X8664LinuxGNU
	locked := false
	for len(args) > 0 {
		switch args[0] {
		case "--json", "--runtime":
		case "--locked":
			locked = true
		case "--target":
			if len(args) < 2 {
				return invocationError(stderr, "expected target")
			}
			id = target.ID(args[1])
			args = args[1:]
		default:
			return invocationError(stderr, "expected inspect --compatibility [--locked] [--target ID] [--json]")
		}
		args = args[1:]
	}
	if !backend.Supports(backend.Native, id) {
		return invocationError(stderr, "unsupported native target")
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	ws, state, digest, code := loadForLowering(root, locked, policy, stderr)
	if code != 0 {
		return code
	}
	w, code := lowerFromSnapshot(ws, state, digest, policy, "compatibility", stderr)
	if code != 0 {
		return code
	}
	p, status := reachableSDK(w.program, ws, w.sdkStorage)
	symbols, rt := []string{}, []string{}
	for _, f := range p.ForeignFunctions {
		symbols = append(symbols, f.LinkName)
		if strings.HasPrefix(f.LinkName, "fy_") {
			rt = append(rt, f.LinkName)
		}
	}
	slices.Sort(symbols)
	components, ce := cstdlibcontract.ComponentsForSymbols(rt)
	_, err := llvmbackend.GenerateWorkspace(p, w.entryName, id, true, nil, w.sdkStorage, 0, nil, sdkPackage(ws))
	items := []backend.Blocker{}
	var blocked *backend.Incompatible
	if errors.As(err, &blocked) {
		items = blocked.Items
	} else if err != nil {
		items = append(items, backend.Blocker{Reason: err.Error()})
	}
	counts := map[string]int{}
	for _, b := range items {
		counts[b.Reason]++
	}
	report := map[string]any{"schema": "fairyc.compatibility/v1", "target": id, "projection": status, "compatible": err == nil, "blockers": items, "count": len(items), "byReason": counts, "symbols": slices.Compact(symbols), "runtime": components, "removedFunctions": len(w.program.Functions) - len(p.Functions), "removedRecords": len(w.program.StructTypes) - len(p.StructTypes), "removedSymbols": len(w.program.ForeignFunctions) - len(p.ForeignFunctions)}
	if ce != nil {
		report["runtimeError"] = ce.Error()
	}
	if json.NewEncoder(out).Encode(report) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
