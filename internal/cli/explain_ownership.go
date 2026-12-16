package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runExplainOwnership(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	const usage = "explain ownership <file.fy>:<line> [--paths|--graph] [--json]"
	asJSON := len(args) > 1 && args[len(args)-1] == "--json"
	if asJSON {
		args = args[:len(args)-1]
	}
	graph := len(args) == 2 && args[1] == "--graph"
	if graph {
		args = args[:1]
	}
	paths := len(args) == 2 && args[1] == "--paths"
	if paths {
		args = args[:1]
	}
	if paths || asJSON {
		ctx = semantic.WithFFIPaths(ctx)
	}
	if len(args) != 1 {
		return invocationError(stderr, usage)
	}
	i := strings.LastIndexByte(args[0], ':')
	if i < 1 {
		return invocationError(stderr, usage)
	}
	n, err := strconv.Atoi(args[0][i+1:])
	path := args[0][:i]
	if err != nil || n < 1 || !strings.HasSuffix(path, ".fy") {
		return invocationError(stderr, usage)
	}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return packageFailure(stderr, err)
	}
	id, err := w.RootPackageID()
	if err != nil {
		return packageFailure(stderr, err)
	}
	pkg, ok := w.Package(".")
	if !ok {
		return packageFailure(stderr, fmt.Errorf("missing root package"))
	}
	for _, file := range pkg.Sources {
		if filepath.Join(pkg.SourceRoot, file.Path) != filepath.Clean(ownershipPath(w.Root, path)) {
			continue
		}
		start, end, ok := ownershipLineBounds(file.Bytes, n)
		if !ok {
			return invocationError(stderr, "line outside source file")
		}
		result, err := workspacecompiler.CheckContext(semantic.WithOwnershipUses(ctx), w)
		if err != nil {
			return packageFailure(stderr, err)
		}
		uses := result.Semantic.OwnershipUses
		var ffiPaths []semantic.FFIPath
		if paths || asJSON {
			ffiPaths = result.Semantic.FFIPaths
		}
		line := ownershipLine{id, file.Path, start, end}
		facts := line.selectFacts(uses, ffiPaths)
		review := facts.review(uses, result.Verified)
		if result.Verified && (asJSON || paths) {
			review.addExits(result.MIR, uses, nil, line.contains)
		}
		if len(facts.selected) == 0 && len(facts.paths) == 0 && len(review.CleanupExits) == 0 {
			return packageFailure(stderr, fmt.Errorf("no ownership facts on this line"))
		}
		if graph {
			edges := semantic.OwnerGraph(uses, facts.selected)
			if asJSON {
				byBranch := map[string][]semantic.OwnerLink{}
				for _, u := range facts.selected {
					if u.Branch != "" {
						if _, ok := byBranch[u.Branch]; !ok {
							byBranch[u.Branch] = semantic.BranchOwnerGraph(uses, facts.selected, u.Branch)
						}
					}
				}
				if err := json.NewEncoder(out).Encode(map[string]any{"schema": "fairyc.owner-graph/v1", "branchEdges": byBranch, "verified": result.Verified, "edges": edges, "events": review.Uses, "paths": review.Paths, "cleanupExits": review.CleanupExits}); err != nil {
					return outputError(stderr)
				}
			} else {
				for _, edge := range edges {
					if _, err := fmt.Fprintf(out, "%s -> %s\n", edge.Child, edge.Owner); err != nil {
						return outputError(stderr)
					}
				}
			}
			if !result.Verified {
				return ExitSourceDiagnostics
			}
			return ExitSuccess
		}
		if asJSON {
			return review.write(out, stderr)
		}
		report := facts.text(file.Bytes, uses) + review.exitText()
		if _, err := io.WriteString(out, report); err != nil {
			return outputError(stderr)
		}
		if !result.Verified {
			fmt.Fprintln(stderr, "partial ownership facts; run fairyc check")
			return ExitSourceDiagnostics
		}
		return ExitSuccess
	}
	return packageFailure(stderr, fmt.Errorf("file outside root package sources"))
}

func ownershipLineBounds(source []byte, n int) (int, int, bool) {
	start := 0
	for row := 1; row < n; row++ {
		next := bytes.IndexByte(source[start:], '\n')
		if next < 0 {
			return 0, 0, false
		}
		start += next + 1
	}
	end := bytes.IndexByte(source[start:], '\n')
	if end < 0 {
		end = len(source) - start
	}
	return start, start + end, true
}

type ownershipLine struct {
	id         hir.PackageID
	path       string
	start, end int
}

func (line ownershipLine) contains(at hir.Span) bool {
	owner, src := at.SourceFile()
	return owner == line.id && src == line.path && at.StartByte >= line.start && at.StartByte < line.end
}

type ownershipLineFacts struct {
	line     ownershipLine
	selected []*semantic.OwnershipUse
	bindings []hir.Span
	seen     map[hir.Span]bool
	paths    []semantic.FFIPath
}

func (line ownershipLine) selectFacts(uses []semantic.OwnershipUse, paths []semantic.FFIPath) ownershipLineFacts {
	facts := ownershipLineFacts{seen: map[hir.Span]bool{}, line: line}
	for i := range uses {
		u := &uses[i]
		if !line.contains(u.At) {
			continue
		}
		if u.State != "" {
			if facts.seen[u.Declaration] {
				continue
			}
			facts.seen[u.Declaration] = true
			facts.bindings = append(facts.bindings, u.Declaration)
		}
		facts.selected = append(facts.selected, u)
	}
	for _, p := range paths {
		if p.Package != line.id {
			continue
		}
		match := line.contains(p.At)
		for _, step := range p.Steps {
			match = match || line.contains(step.At)
		}
		if !match {
			continue
		}
		facts.paths = append(facts.paths, p)
	}
	return facts
}

func (facts ownershipLineFacts) review(uses []semantic.OwnershipUse, verified bool) ownershipReview {
	review := newReview("", verified)
	for _, p := range facts.paths {
		review.addPath(p)
	}
	for _, u := range uses {
		if u.State != "" && !facts.seen[u.Declaration] || u.State == "" && !facts.line.contains(u.At) {
			continue
		}
		if u.Unchecked && review.Status == "verified" {
			review.Status = "unchecked"
		}
		event := reviewUse{Branch: u.Branch, Name: u.Name, State: u.State, Parent: u.Parent, Action: u.Action, At: reviewAt(u.At)}
		if u.Owners != nil {
			for _, p := range *u.Owners {
				event.Owners = append(event.Owners, reviewOwner{p.Symbol, p.Name, reviewAt(p.Declaration)})
			}
		}
		if u.State != "" {
			at := reviewAt(u.Declaration)
			event.Declaration = &at
		}
		review.Uses = append(review.Uses, event)
	}
	return review
}

func (facts ownershipLineFacts) text(source []byte, uses []semantic.OwnershipUse) string {
	var b strings.Builder
	for _, p := range facts.paths {
		line := func(at hir.Span) int { return 1 + bytes.Count(source[:at.StartByte], []byte{'\n'}) }
		fmt.Fprintf(&b, "%s %s %s %s:%d\n", p.Kind, p.Name, p.Status, facts.line.path, line(p.At))
		for i, step := range p.Steps {
			if p.Truncated && i == len(p.Steps)-1 {
				fmt.Fprintln(&b, "  …")
			}
			fmt.Fprintf(&b, "  %s %s:%d\n", step.Kind, facts.line.path, line(step.At))
		}
	}
	var traces map[hir.Span]string
	if len(facts.bindings) > 1 {
		traces = semantic.OwnershipTraces(source, uses, facts.bindings)
	}
	for _, u := range facts.selected {
		if u.State == "" {
			fmt.Fprintln(&b, u.Action)
			continue
		}
		fmt.Fprintf(&b, "%s %s", u.Name, u.State)
		if u.Parent != "" {
			fmt.Fprintf(&b, " | depends on %s", u.Parent)
			b.WriteString(semantic.OwnerLocations(source, *u))
		}
		trace := traces[u.Declaration]
		if len(facts.bindings) == 1 {
			trace = semantic.OwnershipTrace(source, uses, u.Declaration, 0)
		}
		fmt.Fprintln(&b, trace)
	}
	return b.String()
}
