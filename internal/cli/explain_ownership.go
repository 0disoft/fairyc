package cli

import (
	"bytes"
	"context"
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
	const usage = "explain ownership <file.fy>:<line> [--paths] [--json]"
	asJSON := len(args) > 1 && args[len(args)-1] == "--json"
	if asJSON {
		args = args[:len(args)-1]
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
		start := 0
		for row := 1; row < n; row++ {
			next := bytes.IndexByte(file.Bytes[start:], '\n')
			if next < 0 {
				return invocationError(stderr, "line outside source file")
			}
			start += next + 1
		}
		end := bytes.IndexByte(file.Bytes[start:], '\n')
		if end < 0 {
			end = len(file.Bytes) - start
		}
		result, err := workspacecompiler.CheckContext(semantic.WithOwnershipUses(ctx), w)
		if err != nil {
			return packageFailure(stderr, err)
		}
		uses := result.Semantic.OwnershipUses
		seen := map[hir.Span]bool{}
		var selected []*semantic.OwnershipUse
		var bindings []hir.Span
		for i := range uses {
			u := &uses[i]
			owner, src := u.At.SourceFile()
			if owner != id || src != file.Path || u.At.StartByte < start || u.At.StartByte >= start+end {
				continue
			}
			if u.State != "" {
				if seen[u.Declaration] {
					continue
				}
				seen[u.Declaration] = true
				bindings = append(bindings, u.Declaration)
			}
			selected = append(selected, u)
		}
		var b strings.Builder
		if paths || asJSON {
			review := newReview("", result.Verified)
			onLine := func(at hir.Span) bool {
				owner, src := at.SourceFile()
				return owner == id && src == file.Path && at.StartByte >= start && at.StartByte < start+end
			}
			for _, p := range result.Semantic.FFIPaths {
				if p.Package != id {
					continue
				}
				match := onLine(p.At)
				for _, step := range p.Steps {
					match = match || onLine(step.At)
				}
				if !match {
					continue
				}
				review.addPath(p)
				if !asJSON {
					line := func(at hir.Span) int { return 1 + bytes.Count(file.Bytes[:at.StartByte], []byte{'\n'}) }
					fmt.Fprintf(&b, "%s %s %s %s:%d\n", p.Kind, p.Name, p.Status, file.Path, line(p.At))
					for i, step := range p.Steps {
						if p.Truncated && i == len(p.Steps)-1 {
							fmt.Fprintln(&b, "  …")
						}
						fmt.Fprintf(&b, "  %s %s:%d\n", step.Kind, file.Path, line(step.At))
					}
				}
			}
			if asJSON && (len(selected) > 0 || len(review.Paths) > 0) {
				for _, u := range uses {
					if u.State != "" && !seen[u.Declaration] || u.State == "" && !onLine(u.At) {
						continue
					}
					if u.Unchecked && review.Status == "verified" {
						review.Status = "unchecked"
					}
					event := reviewUse{Name: u.Name, State: u.State, Parent: u.Parent, Action: u.Action, At: reviewAt(u.At)}
					if u.State != "" {
						at := reviewAt(u.Declaration)
						event.Declaration = &at
					}
					review.Uses = append(review.Uses, event)
				}
				return review.write(out, stderr)
			}
		}
		var traces map[hir.Span]string
		if len(bindings) > 1 {
			traces = semantic.OwnershipTraces(file.Bytes, uses, bindings)
		}
		for _, u := range selected {
			if u.State == "" {
				fmt.Fprintln(&b, u.Action)
				continue
			}
			fmt.Fprintf(&b, "%s %s", u.Name, u.State)
			if u.Parent != "" {
				fmt.Fprintf(&b, " | depends on %s", u.Parent)
			}
			trace := traces[u.Declaration]
			if len(bindings) == 1 {
				trace = semantic.OwnershipTrace(file.Bytes, uses, u.Declaration, 0)
			}
			fmt.Fprintln(&b, trace)
		}
		if b.Len() == 0 {
			return packageFailure(stderr, fmt.Errorf("no ownership facts on this line"))
		}
		if _, err := io.WriteString(out, b.String()); err != nil {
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
