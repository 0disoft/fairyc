package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/repair"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type previewEdit struct {
	Location checkJSONLocation `json:"location"`
	Insert   string            `json:"insert"`
	Code     string            `json:"code,omitempty"`
	SHA256   string            `json:"sha256,omitempty"`
}

func runAssistance(ctx context.Context, args []string, path string, out, stderr io.Writer) int {
	if len(args) == 2 && isHelp(args[1]) {
		return writeHelp(out, stderr)
	}
	if args[0] == "capabilities" {
		return capabilities(args[1:], out, stderr)
	}
	all := slices.Equal(args, []string{"fix", "--preview", "--all"})
	if !all && !slices.Equal(args, []string{"fix", "--preview"}) {
		return invocationError(stderr, "expected fix --preview [--all]")
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	version := "fairyc.fix-preview/v1"
	if all {
		version = "fairyc.fix-preview/v2"
	}
	var code string
	edits := []previewEdit{}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		failure := workspaceSyntaxError(err)
		if failure == nil {
			return pipelineFailure(stderr, err)
		}
		if len(failure.Diagnostics) == 1 {
			d := failure.Diagnostics[0]
			code = d.Code
			data := failure.Source
			loc := checkJSONSourceLocation(root, failure.AbsoluteSourcePath, d.Span, len(data))
			if insert, ok := repair.Punctuation(d); ok && insert != "" && loc != nil {
				at := repair.InsertionOffset(data, loc.StartByte)
				loc.StartByte, loc.EndByte = at, at
				candidate := slices.Concat(data[:at], []byte(insert), data[at:])
				if r, ok := probePreview(ctx, root, failure.AbsoluteSourcePath, candidate); ok && r.Verified {
					edits = append(edits, previewEdit{*loc, insert, code, fmt.Sprintf("%x", sha256.Sum256(data))})
				}
			}
		}
	} else {
		r, err := workspacecompiler.CheckContext(ctx, w)
		if err != nil {
			return pipelineFailure(stderr, err)
		}
		ds := r.Semantic.Diagnostics
		if len(ds) == 1 {
			code = ds[0].Code
		}
		if len(ds) > 0 && (len(ds) == 1 || all && len(ds) <= 4) && len(r.Semantic.Unsupported) == 0 {
			edits = append(edits, semanticPreview(ctx, w, ds, all)...)
		}
	}
	if ctx.Err() != nil {
		return packageFailure(stderr, ctx.Err())
	}
	if !all {
		for i := range edits {
			edits[i].SHA256 = ""
			edits[i].Code = ""
		}
	}
	if json.NewEncoder(out).Encode(map[string]any{"schemaVersion": version, "code": code, "edits": edits}) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func probePreview(ctx context.Context, root, path string, data []byte) (compiler.Result, bool) {
	w, err := workspaceloader.LoadEditorOverlaysContext(ctx, root, map[string][]byte{path: data})
	if err != nil {
		return compiler.Result{}, false
	}
	r, err := workspacecompiler.CheckContext(ctx, w)
	return r, err == nil && len(r.Semantic.Unsupported) == 0
}

// Require independent diagnostics and a verified combined overlay. Offsets
// refer to one immutable local source, in descending application order.
func semanticPreview(ctx context.Context, w workspaceloader.Workspace, ds []semantic.Diagnostic, all bool) []previewEdit {
	abs, size := w.DiagnosticLocalSource(ds[0].Primary)
	if abs == "" {
		return nil
	}
	var file *workspaceloader.SourceFile
	for _, p := range w.Packages {
		if p.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		for i := range p.Sources {
			if p.LocalSourcePath(p.Sources[i].Path) == abs {
				file = &p.Sources[i]
				break
			}
		}
	}
	if file == nil || file.Module == nil {
		return nil
	}
	data := file.Bytes
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	var edits []previewEdit
	for i, d := range ds {
		if path, _ := w.DiagnosticLocalSource(d.Primary); path != abs || d.Code != "E1006" && !(all && d.Code == "E7102") {
			return nil
		}
		loc := checkJSONSourceLocation(w.Root, abs, d.SourceReport().Span, size)
		fixes := repair.Candidates(file.Module, data, d)
		if loc == nil || len(fixes) != 1 {
			return nil
		}
		fix := fixes[0]
		if fix.At < 0 || fix.At > size {
			return nil
		}
		loc.StartByte, loc.EndByte = fix.At, fix.At
		if len(ds) > 1 {
			result, ok := probePreview(ctx, w.Root, abs, slices.Concat(data[:fix.At], []byte(fix.Text), data[fix.At:]))
			if !ok || !repair.Preserves(ds, i, result.Semantic.Diagnostics, d.Primary, fix) {
				return nil
			}
		}
		edits = append(edits, previewEdit{*loc, fix.Text, d.Code, digest})
	}
	slices.SortFunc(edits, func(a, b previewEdit) int { return b.Location.StartByte - a.Location.StartByte })
	for i, e := range edits {
		at := e.Location.StartByte
		if i > 0 && edits[i-1].Location.StartByte == at {
			return nil
		}
		data = slices.Concat(data[:at], []byte(e.Insert), data[at:])
	}
	if result, ok := probePreview(ctx, w.Root, abs, data); !ok || !result.Verified {
		return nil
	}
	return edits
}
