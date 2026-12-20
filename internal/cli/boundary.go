package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type boundaryReport struct {
	SDKSource  string                           `json:"sdkSource,omitempty"`
	Schema     string                           `json:"schema"`
	Encoding   string                           `json:"encoding"`
	Root       string                           `json:"root"`
	Interfaces map[string]string                `json:"interfaces"`
	Modules    map[string]*hir.BoundaryEvidence `json:"modules"`
}

func captureBoundary(ctx context.Context, root string) (boundaryReport, error) {
	r := boundaryReport{Schema: "fairyc.ownership-review/v2", Encoding: moduleinterface.BoundaryEncoding, Interfaces: map[string]string{}, Modules: map[string]*hir.BoundaryEvidence{}}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return r, err
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return r, err
	}
	if !checked.Verified {
		return r, fmt.Errorf("ownership review requires a verified workspace, run fairyc check")
	}
	coords, err := w.PackageCoordinates()
	if err != nil {
		return r, err
	}
	packages, err := w.SemanticPackages()
	if err != nil {
		return r, err
	}
	rootID, err := w.RootPackageID()
	if err != nil {
		return r, err
	}
	for _, p := range packages {
		if p.SourceKind == workspaceloader.SourceKindSDK {
			r.SDKSource = p.Source.String()
			for _, m := range checked.Semantic.HIR.Modules {
				if m.Package == p.ID {
					r.Modules[p.PackageUID+"::"+m.Path] = m.Boundary
				}
			}
		}
		if p.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		uid := p.PackageUID
		if len(p.Features) > 0 {
			uid += "[" + strings.Join(p.Features, ",") + "]"
		}
		if p.ID == rootID {
			r.Root = uid
		}
		if _, dup := r.Interfaces[uid]; dup {
			return r, fmt.Errorf("ambiguous package %s", uid)
		}
		d, err := moduleinterface.Extract(checked.Semantic.HIR, p.ID, coords)
		if err != nil {
			return r, err
		}
		hash, err := moduleinterface.BoundaryID(d)
		if err != nil {
			return r, err
		}
		r.Interfaces[uid] = hash
		for _, m := range checked.Semantic.HIR.Modules {
			if m.Package == p.ID {
				r.Modules[uid+"::"+m.Path] = m.Boundary
			}
		}
	}
	if r.Root == "" {
		return r, fmt.Errorf("missing root interface")
	}
	return r, nil
}

func runBoundaryReview(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	if len(args) != 1 && len(args) != 2 {
		return invocationError(stderr, "ownership-diff --contracts <workspace> [candidate]")
	}
	for _, dir := range args {
		if dir == "" || strings.HasPrefix(dir, "-") {
			return invocationError(stderr, "expected workspace directory")
		}
	}
	before, err := captureBoundary(ctx, ownershipPath(root, args[0]))
	if err != nil {
		return packageFailure(stderr, err)
	}
	if len(args) == 1 {
		if json.NewEncoder(out).Encode(before) != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	after, err := captureBoundary(ctx, ownershipPath(root, args[1]))
	if err != nil {
		return packageFailure(stderr, err)
	}
	if before.Root != after.Root {
		return packageFailure(stderr, fmt.Errorf("different root package identities"))
	}
	keys := maps.Clone(before.Interfaces)
	maps.Copy(keys, after.Interfaces)
	changes := []string{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if before.Interfaces[key] != after.Interfaces[key] || before.SDKSource != after.SDKSource {
			changes = append(changes, key)
		}
	}
	if json.NewEncoder(out).Encode(map[string]any{"schema": "fairyc.ownership-diff/v3", "before": before, "after": after, "changedPackages": changes}) != nil {
		return outputError(stderr)
	}
	if len(changes) > 0 {
		return 1
	}
	return ExitSuccess
}

// Saved reports are user-selected inputs. The interface identifier checks
// the generation, not the provenance of a report supplied without sources.
func readBoundaryReview(root, path, module string) (*hir.BoundaryEvidence, error) {
	path = ownershipPath(root, path)
	const limit = 8 << 20
	data, err := readFFIHeader(filepath.Dir(path), filepath.Base(path), limit)
	if err != nil {
		return nil, err
	}
	var report boundaryReport
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > limit || dec.Decode(&report) != nil || dec.Decode(new(any)) != io.EOF || report.Schema != "fairyc.ownership-review/v2" || report.Encoding != moduleinterface.BoundaryEncoding || report.Root == "" || !regexp.MustCompile("^"+moduleinterface.BoundaryPrefix+"[0-9a-f]{64}$").MatchString(report.Interfaces[report.Root]) {
		return nil, fmt.Errorf("expected a language 23 ownership review with a v7 root identity")
	}
	// Preserve explicit zero slots and reject duplicate keys in saved CLI output.
	canonical, err := json.Marshal(report)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, data) != nil || !bytes.Equal(compact.Bytes(), canonical) {
		return nil, fmt.Errorf("expected the original ownership-diff --contracts field order and complete fields")
	}
	e := report.Modules[report.Root+"::"+module]
	if e == nil {
		return nil, fmt.Errorf("missing root ownership evidence for %q", module)
	}
	return e, nil
}
