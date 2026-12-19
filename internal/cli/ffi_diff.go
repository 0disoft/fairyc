package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type ffiKey struct{ symbol, field string }
type ffiSnapshot struct {
	callers map[string][]string
	probe   string
	root    string
	fields  map[ffiKey]string
}
type ffiChange struct {
	Symbol  string   `json:"symbol"`
	Field   string   `json:"field"`
	Before  string   `json:"before"`
	After   string   `json:"after"`
	Action  string   `json:"action"`
	Callers []string `json:"callers,omitempty"`
}

func captureFFI(ctx context.Context, root, probeModule string) (ffiSnapshot, error) {
	var snapshot ffiSnapshot
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return snapshot, err
	}
	checked, err := workspacecompiler.CheckContext(semantic.WithFFIPaths(ctx), w)
	if err != nil {
		return snapshot, err
	}
	if !checked.Verified {
		return snapshot, fmt.Errorf("FFI comparison requires a verified workspace")
	}
	packages, err := w.SemanticPackages()
	if err != nil {
		return snapshot, err
	}
	rootID, err := w.RootPackageID()
	if err != nil {
		return snapshot, err
	}
	names := map[hir.PackageID]string{}
	for _, p := range packages {
		if p.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		uid := p.PackageUID
		if len(p.Features) > 0 {
			uid += "[" + strings.Join(p.Features, ",") + "]"
		}
		names[p.ID] = uid
	}
	snapshot.root = names[rootID]
	snapshot.fields = map[ffiKey]string{}
	snapshot.callers = map[string][]string{}
	bound := map[hir.SymbolID]string{}
	links := map[hir.SymbolID]string{}
	for _, m := range checked.Semantic.HIR.Modules {
		for _, fn := range m.ForeignFunctions {
			links[fn.Symbol] = fn.LinkName
		}
		if names[m.Package] == "" {
			continue
		}
		if probeModule != "" && m.Package == rootID && m.Path == probeModule {
			snapshot.probe, err = cbackend.FFISignatureProbe(m)
			if err != nil {
				return snapshot, err
			}
		}
		prefix := names[m.Package] + "::" + m.Path + "::"
		if len(m.ForeignFunctions) > 0 {
			signatures, err := cbackend.FFISignatures(m)
			if err != nil {
				return snapshot, fmt.Errorf("%s: %w", m.Path, err)
			}
			for i, fn := range m.ForeignFunctions {
				key := prefix + fn.LinkName
				bound[fn.Symbol] = key
				snapshot.fields[ffiKey{key, "c-signature"}] = signatures[i]
				if fn.Ownership == "unchecked" {
					snapshot.fields[ffiKey{key, "unchecked"}] = "unchecked"
					continue
				}
				for j, mode := range strings.Split(fn.Ownership, ",") {
					if mode == "" {
						continue
					}
					field := "result"
					if j < len(fn.Parameters) {
						field = fmt.Sprintf("parameter[%d]", j)
					}
					snapshot.fields[ffiKey{key, field}] = mode
				}
			}
		}
		for _, fn := range m.Functions {
			if !strings.HasPrefix(fn.BorrowOrigin, "DependsOn(") {
				continue
			}
			key := ffiKey{prefix + fn.Name, "parent"}
			if _, exists := snapshot.fields[key]; exists {
				return snapshot, fmt.Errorf("ambiguous dependent factory %s", key.symbol)
			}
			snapshot.fields[key] = fn.BorrowOrigin
		}
	}
	for _, fn := range checked.MIR.Functions {
		for _, block := range fn.Blocks {
			if name := bound[block.Terminator.Callee]; name != "" {
				snapshot.callers[name] = append(snapshot.callers[name], fn.Name)
			}
		}
	}
	for name, v := range snapshot.callers {
		slices.Sort(v)
		snapshot.callers[name] = slices.Compact(v)
	}
	if probeModule != "" && snapshot.probe == "" {
		return snapshot, fmt.Errorf("root module %q unavailable", probeModule)
	}
	for _, path := range checked.Semantic.FFIPaths {
		if path.Kind != "cleanup" || names[path.Package] == "" {
			continue
		}
		var consumers []string
		for _, id := range path.Consumers {
			name := links[id]
			if name == "" {
				return snapshot, fmt.Errorf("unknown cleanup consumer for %s", path.Name)
			}
			consumers = append(consumers, name)
		}
		slices.Sort(consumers)
		key := ffiKey{names[path.Package] + "::" + path.Module + "::" + path.Name, "cleanup"}
		snapshot.fields[key] = path.Status + ":" + strings.Join(slices.Compact(consumers), ",")
	}
	return snapshot, nil
}

func ffiCallerAction(field, after string) string {
	switch field {
	case "c-layout":
		return "review the C type layout and regenerate affected bindings"
	case "c-signature":
		if after == "" {
			return "replace removed C calls"
		}
		return "check the C header and update call sites"
	case "parent":
		return "review the owner lifetime and child cleanup order"
	case "cleanup":
		return "review the finalizer and all cleanup exits"
	case "unchecked":
		return "review the C contract manually"
	}
	switch hir.OwnershipMode(after) {
	case hir.Owned, hir.OutOwned:
		return "adopt or consume the acquired handle"
	case hir.OutOwnedSuccess:
		return "adopt or consume the handle on success"
	case hir.Consume:
		return "stop using the transferred handle"
	case hir.ConsumeSuccess:
		return "transfer on success and retain on failure"
	case hir.Borrow:
		return "keep the caller responsible for cleanup"
	case hir.Retain:
		return "keep the argument alive for the retention period"
	}
	return "recheck the previous ownership obligation"
}

func runFFIDiff(ctx context.Context, baseline, candidate, module, header string, out, stderr io.Writer) int {
	before, err := captureFFI(ctx, baseline, module)
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("baseline: %w", err))
	}
	after, err := captureFFI(ctx, candidate, module)
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("candidate: %w", err))
	}
	if before.root == "" || before.root != after.root {
		return packageFailure(stderr, fmt.Errorf("different root package identities"))
	}
	if module != "" {
		if code := checkFFIHeader(ctx, baseline, header, before.probe, stderr); code != ExitSuccess {
			return code
		}
		if code := checkFFIHeader(ctx, candidate, header, after.probe, stderr); code != ExitSuccess {
			return code
		}
	}
	changes := []ffiChange{}
	for key := range before.fields {
		if _, ok := after.fields[key]; !ok {
			after.fields[key] = ""
		}
	}
	for key, b := range after.fields {
		if a := before.fields[key]; a != b {
			callers := slices.Concat(before.callers[key.symbol], after.callers[key.symbol])
			slices.Sort(callers)
			changes = append(changes, ffiChange{key.symbol, key.field, a, b, ffiCallerAction(key.field, b), slices.Compact(callers)})
		}
	}
	slices.SortFunc(changes, func(a, b ffiChange) int {
		if a.Symbol != b.Symbol {
			return strings.Compare(a.Symbol, b.Symbol)
		}
		return strings.Compare(a.Field, b.Field)
	})
	report := struct {
		Schema       string      `json:"schema"`
		HeaderModule string      `json:"headerModule,omitempty"`
		Changes      []ffiChange `json:"changes"`
	}{"fairyc.ffi-diff/v1", module, changes}
	if json.NewEncoder(out).Encode(report) != nil {
		return outputError(stderr)
	}
	if len(changes) > 0 {
		return 1
	}
	return ExitSuccess
}
