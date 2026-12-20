package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

type reviewLocation struct {
	File  string `json:"file"`
	Start int    `json:"startByte"`
	End   int    `json:"endByte"`
}

func reviewAt(s hir.Span) reviewLocation {
	_, file := s.SourceFile()
	return reviewLocation{file, s.StartByte, s.EndByte}
}

type reviewEvent struct {
	Kind string         `json:"kind"`
	At   reviewLocation `json:"at"`
}
type reviewPath struct {
	reviewEvent
	Name      string        `json:"name"`
	Status    string        `json:"status"`
	Steps     []reviewEvent `json:"steps"`
	Truncated bool          `json:"truncated"`
}
type reviewContract struct {
	source     string
	parameters []hir.ForeignParameter
	Name       string         `json:"name"`
	Ownership  string         `json:"ownership"`
	At         reviewLocation `json:"at"`
}
type reviewOwner struct {
	Symbol      hir.SymbolID   `json:"symbol"`
	Name        string         `json:"name"`
	Declaration reviewLocation `json:"declaration"`
}
type reviewUse struct {
	Branch      string                 `json:"branch,omitempty"`
	Owners      []reviewOwner          `json:"owners,omitempty"`
	Name        string                 `json:"name"`
	State       semantic.ResourceState `json:"state"`
	Parent      string                 `json:"parent,omitempty"`
	Action      string                 `json:"action"`
	At          reviewLocation         `json:"at"`
	Declaration *reviewLocation        `json:"declaration,omitempty"`
}
type ownershipReview struct {
	CleanupExits   []reviewExit     `json:"cleanupExits,omitempty"`
	Schema         string           `json:"schema"`
	Module         string           `json:"module,omitempty"`
	Status         string           `json:"status"`
	SourceVerified bool             `json:"sourceVerified"`
	Header         string           `json:"header"`
	Contracts      []reviewContract `json:"contracts,omitempty"`
	Dependencies   []reviewContract `json:"dependencies,omitempty"`
	Paths          []reviewPath     `json:"paths"`
	Uses           []reviewUse      `json:"uses,omitempty"`
}

func newReview(module string, verified bool) ownershipReview {
	status := "verified"
	if !verified {
		status = "partial"
	}
	return ownershipReview{Schema: "fairyc.ownership-review/v1", Module: module, Status: status, SourceVerified: verified, Header: "not_checked", Paths: []reviewPath{}}
}
func (r *ownershipReview) addPath(p semantic.FFIPath) {
	path := reviewPath{reviewEvent{p.Kind, reviewAt(p.At)}, p.Name, p.Status, []reviewEvent{}, p.Truncated}
	for _, step := range p.Steps {
		path.Steps = append(path.Steps, reviewEvent{step.Kind, reviewAt(step.At)})
	}
	r.Paths = append(r.Paths, path)
	if p.Status != "verified" {
		r.Status = "partial"
	}
}
func (r *ownershipReview) addModule(m hir.Module) {
	if m.Boundary != nil {
		for _, c := range m.Boundary.Contracts {
			if c.Reason != "" && r.Status == "verified" {
				r.Status = "partial"
			}
		}
	}
	for _, fn := range m.ForeignFunctions {
		mode := fn.Ownership
		if mode == "" {
			mode = "scalar"
		}
		if mode == "unchecked" && r.Status == "verified" {
			r.Status = "unchecked"
		}
		r.Contracts = append(r.Contracts, reviewContract{
			Name: fn.LinkName, Ownership: mode, At: reviewAt(fn.Span),
			source: fn.Span.Source, parameters: fn.Parameters,
		})
	}
	for _, fn := range m.Functions {
		if strings.HasPrefix(fn.BorrowOrigin, "DependsOn(") {
			r.Dependencies = append(r.Dependencies, reviewContract{Name: fn.Name, Ownership: fn.BorrowOrigin, At: reviewAt(fn.Span)})
		}
	}
	if len(r.Paths) == 0 && len(r.Contracts) == 0 && len(r.Dependencies) == 0 {
		r.Status = "unchecked"
	}
}

func (r ownershipReview) write(out, stderr io.Writer) int {
	if json.NewEncoder(out).Encode(r) != nil {
		return outputError(stderr)
	}
	if !r.SourceVerified {
		fmt.Fprintln(stderr, "partial ownership facts; run fairyc check")
		return ExitSourceDiagnostics
	}
	return ExitSuccess
}

func runAtlasOwnership(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	if len(args) != 2 || args[1] != "--json" || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return invocationError(stderr, "experimental atlas-ownership <module> --json")
	}
	r := newReview(args[0], true)
	if _, err := checkedFFIModule(ctx, root, args[0], &r); err != nil {
		return packageFailure(stderr, err)
	}
	return r.write(out, stderr)
}
