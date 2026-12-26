package hostlibrary

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/bindingreport"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const reviewSchema = "fairyc.host-abi/v1"
const MaxReview = 1 << 20

type Location struct {
	Package hir.PackageID `json:"package"`
	File    string        `json:"file"`
	Start   int           `json:"startByte"`
	End     int           `json:"endByte"`
}
type Signature struct {
	Kind       string   `json:"kind"`
	Symbol     string   `json:"symbol"`
	Function   string   `json:"function"`
	Convention string   `json:"callingConvention"`
	Params     []string `json:"parameters"`
	Result     string   `json:"result"`
	At         Location `json:"at"`
	Effects    []string `json:"effects"`
}
type Change struct {
	Symbol string   `json:"symbol"`
	Kind   string   `json:"kind"`
	Effect string   `json:"effect,omitempty"`
	At     Location `json:"at"`
	Reason string   `json:"manualReview"`
}
type Review struct {
	Schema     string               `json:"schema"`
	Unverified []string             `json:"unverifiedExternal"`
	Target     string               `json:"target"`
	Inputs     string               `json:"inputsSha256"`
	Plan       string               `json:"planSha256"`
	Functions  []Signature          `json:"functions"`
	Evidence   []mir.ExecutionAudit `json:"evidence"`
	ABI        []Change             `json:"abiChanges"`
	Effects    []Change             `json:"effectChanges"`
}

func signature(kind, name, fn string, params []hir.Type, result hir.Type, span hir.Span) Signature {
	pkg, file := span.SourceFile()
	s := Signature{kind, name, fn, "C", []string{}, result.String(), Location{pkg, file, span.StartByte, span.EndByte}, []string{}}
	for _, t := range params {
		s.Params = append(s.Params, t.String())
	}
	return s
}

// Plan identity excludes comparison results. A previous diff cannot authorize
// a build or influence the current call graph.
func (r Review) hash() string {
	r.Plan = ""
	r.ABI = nil
	r.Effects = nil
	data, _ := json.Marshal(r)
	return digest(data)
}

func ReviewABI(ctx context.Context, root string, w workspaceloader.Workspace, base *Review, expected *string) (*Review, error) {
	if base != nil && (base.Schema != reviewSchema || base.Target != hostTarget() || base.Plan != base.hash() || len(base.Functions) == 0) {
		return nil, fmt.Errorf("invalid host ABI baseline")
	}
	p, err := Load(ctx, root)
	if err != nil {
		return nil, err
	}
	if p.profile != "cabi" || len(p.exports) == 0 {
		return nil, fmt.Errorf("ABI review requires cabi exports")
	}
	id, err := w.RootPackageID()
	if err != nil {
		return nil, err
	}
	exports, err := p.exportRoots(id)
	if err != nil {
		return nil, err
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return nil, err
	}
	if !checked.Verified {
		return nil, fmt.Errorf("ABI review needs verified Fairy sources")
	}
	src, err := bindingreport.WorkspaceDigest(w)
	if err != nil {
		return nil, err
	}
	hashes := map[string]string{}
	for name, data := range p.files {
		hashes[name] = digest(data)
	}
	inputs, _ := json.Marshal([]any{src, hashes})
	r := &Review{Schema: reviewSchema, Target: hostTarget(), Inputs: digest(inputs), ABI: []Change{}, Effects: []Change{}}
	functions := map[string]*mir.Function{}
	for i := range checked.MIR.Functions {
		f := &checked.MIR.Functions[i]
		functions[f.Name] = f
	}
	var roots []string
	used := map[string]bool{}
	for _, e := range exports {
		f := functions[e.Function]
		if f == nil || used[e.Symbol] || slices.Contains(roots, e.Function) {
			return nil, fmt.Errorf("invalid host export %q", e.Symbol)
		}
		if !cbackend.HostSignatureSupported(f.ParameterTypes, f.ResultType, false) {
			return nil, fmt.Errorf("host export %q requires fixed-width integer parameters and result", e.Symbol)
		}
		used[e.Symbol] = true
		roots = append(roots, e.Function)
		r.Functions = append(r.Functions, signature("export", e.Symbol, f.Name, f.ParameterTypes, f.ResultType, f.Span))
	}
	slices.Sort(roots)
	r.Evidence = mir.AuditExecutionRoots(checked.MIR, roots)
	slices.SortFunc(r.Evidence, func(a, b mir.ExecutionAudit) int { return strings.Compare(a.Function, b.Function) })
	graph := map[string]mir.ExecutionAudit{}
	imports := map[string]bool{}
	for _, a := range r.Evidence {
		graph[a.Function] = a
		for _, c := range a.Calls {
			if c.External {
				imports[c.Target] = true
			}
		}
	}
	for i, s := range r.Functions {
		if _, ok := graph[s.Function]; !ok {
			return nil, fmt.Errorf("missing execution audit for %s", s.Symbol)
		}
		r.Functions[i].Effects = costs(graph, s.Function, p.imports)
	}
	for _, f := range checked.MIR.ForeignFunctions {
		if imports[f.LinkName] {
			if !slices.Contains(p.imports, f.LinkName) {
				continue
			}
			if used[f.LinkName] || f.ABI != "C" {
				return nil, fmt.Errorf("unexpected host import %q", f.LinkName)
			}
			if !cbackend.HostSignatureSupported(f.ParameterTypes, f.ResultType, true) {
				return nil, fmt.Errorf("host import %q requires fixed-width integer parameters and an integer or void result", f.LinkName)
			}
			used[f.LinkName] = true
			delete(imports, f.LinkName)
			r.Functions = append(r.Functions, signature("import", f.LinkName, f.Name, f.ParameterTypes, f.ResultType, f.Span))
		}
	}
	r.Unverified = slices.Sorted(maps.Keys(imports))
	// A removed call must be reviewable before updating the manifest.
	// EmitHostLibrary still requires an exact match for publication.
	slices.SortFunc(r.Functions, func(a, b Signature) int { return strings.Compare(a.Symbol, b.Symbol) })
	r.Plan = r.hash()
	if expected != nil && *expected != r.Plan {
		return nil, fmt.Errorf("stale host ABI plan")
	}
	if base != nil {
		r.compare(base)
	}
	if data, err := json.Marshal(r); err != nil || len(data) >= MaxReview {
		return nil, fmt.Errorf("ABI review exceeds 1 MiB")
	}
	return r, p.Recheck(ctx, root)
}

func costs(graph map[string]mir.ExecutionAudit, root string, declared []string) []string {
	set := map[string]bool{}
	for _, e := range graph[root].Effects {
		set[string(e)] = true
	}
	queue := []string{root}
	seen := map[string]bool{root: true}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, c := range graph[name].Calls {
			if c.External {
				if slices.Contains(declared, c.Target) {
					set["host:"+c.Target] = true
				} else {
					set["external:"+c.Target] = true
				}
			} else if !seen[c.Target] {
				seen[c.Target] = true
				queue = append(queue, c.Target)
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

func (r *Review) compare(base *Review) {
	prev := map[string]Signature{}
	for _, s := range base.Functions {
		prev[s.Symbol] = s
	}
	for _, s := range r.Functions {
		old, ok := prev[s.Symbol]
		delete(prev, s.Symbol)
		if !ok {
			r.ABI = append(r.ABI, Change{s.Symbol, "added", "", s.At, "review new C symbol"})
		} else if old.Kind != s.Kind || old.Convention != s.Convention || old.Result != s.Result || !slices.Equal(old.Params, s.Params) {
			r.ABI = append(r.ABI, Change{s.Symbol, "changed", "", s.At, "update C callers and definitions"})
		}
		for _, cost := range s.Effects {
			if !slices.Contains(old.Effects, cost) {
				r.Effects = append(r.Effects, Change{s.Symbol, "added", cost, s.At, "review expanded execution requirements"})
			}
		}
		for _, cost := range old.Effects {
			if !slices.Contains(s.Effects, cost) {
				r.Effects = append(r.Effects, Change{s.Symbol, "removed", cost, old.At, "confirm reduced execution requirements"})
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(prev)) {
		s := prev[name]
		r.ABI = append(r.ABI, Change{name, "removed", "", s.At, "review consumers of removed C symbol"})
		for _, cost := range s.Effects {
			r.Effects = append(r.Effects, Change{name, "removed", cost, s.At, "confirm reduced execution requirements"})
		}
	}
}
