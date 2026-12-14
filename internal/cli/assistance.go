package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func runAssistance(ctx context.Context, args []string, path string, out, stderr io.Writer) int {
	if len(args) == 2 && isHelp(args[1]) {
		return writeHelp(out, stderr)
	}
	if len(args) != 2 || args[0] == "fix" && args[1] != "--preview" || args[0] == "capabilities" && args[1] != "--json" {
		return invocationError(stderr, "expected capabilities --json or fix --preview")
	}
	if args[0] == "capabilities" {
		ids := []target.ID{}
		for _, s := range target.AllNativeSupport() {
			ids = append(ids, s.ID)
		}
		ids = append(ids, target.RISCV64LinuxGNU, target.RISCV64NoneELF)
		var targets []map[string]any
		for _, id := range ids {
			spec, _ := target.Lookup(id)
			targets = append(targets, map[string]any{"id": id, "c": backend.Supports(backend.C, id), "native": backend.Supports(backend.Native, id), "interpreter": backend.Supports(backend.Interpreter, id), "parallelC": spec.OperatingSystem == "linux"})
		}
		if json.NewEncoder(out).Encode(map[string]any{"schemaVersion": "fairyc.capabilities/v1", "languages": []string{sdkstdlib.LanguageRevision, source.LanguageV2}, "defaultLanguage": source.LanguageV2, "targets": targets, "sdkByLanguage": map[string]string{sdkstdlib.LanguageRevision: sdkstdlib.Version, source.LanguageV2: sdkstdlib.NameFirstVersion}, "maxParallelJobs": 64}) != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return packageFailure(stderr, err)
	}
	var edit *checkJSONLocation
	var insert, code string
	var data []byte
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		failure := workspaceSyntaxError(err)
		if failure == nil {
			return pipelineFailure(stderr, err)
		}
		if len(failure.Diagnostics) == 1 {
			d := failure.Diagnostics[0]
			code = d.Code
			if d.Code == "E0007" && d.Repair == diagnostic.RepairInsert && d.Span.StartByte == d.Span.EndByte {
				switch d.Token {
				case ";", ",", ")", "]", "}", ">":
					edit = checkJSONSourceLocation(root, failure.AbsoluteSourcePath, d.Span, len(failure.Source))
					insert = d.Token
					data = failure.Source
					for edit != nil && edit.StartByte > 0 && strings.ContainsRune(" \n\r\t", rune(data[edit.StartByte-1])) {
						edit.StartByte--
						edit.EndByte--
					}
				}
			}
		}
	} else {
		p, err := workspacecompiler.Prepare(w)
		if err != nil {
			return packageFailure(stderr, err)
		}
		r, err := p.Check()
		if err != nil {
			return pipelineFailure(stderr, err)
		}
		if ds := r.Semantic.Diagnostics; len(ds) == 1 {
			d := ds[0]
			code = d.Code
			if elem, mut, ok := hir.BorrowElement(d.ExpectedType); d.Code == "E1006" && ok && !mut && elem == d.ActualType {
				abs, size := w.DiagnosticLocalSource(d.Primary)
				edit = checkJSONSourceLocation(w.Root, abs, d.SourceReport().Span, size)
				if edit != nil {
					edit.EndByte = edit.StartByte
					dir, err := os.OpenRoot(w.Root)
					if err != nil {
						return packageFailure(stderr, err)
					}
					defer dir.Close()
					data, err = migrationRead(dir, filepath.FromSlash(edit.Path), int64(size))
					if err != nil {
						return packageFailure(stderr, err)
					}
					insert = "ref "
					for _, pkg := range w.Packages {
						if pkg.Path == "." && pkg.Manifest.Package.Language == source.LanguageV2 {
							insert = "view "
						}
					}
				}
			}
		}
	}
	edits := []map[string]any{}
	if edit != nil && edit.StartByte >= 0 && edit.StartByte <= len(data) {
		at := edit.StartByte
		next := append(append(data[:at:at], insert...), data[at:]...)
		overlay := map[string][]byte{filepath.Join(root, edit.Path): next}
		if candidate, err := workspaceloader.LoadEditorOverlaysContext(ctx, root, overlay); err == nil && checkLoadedWorkspace(candidate, "unlocked", workspaceCheckOptions{stable: true}, io.Discard, io.Discard) == ExitSuccess {
			edits = append(edits, map[string]any{"location": edit, "insert": insert})
		}
	}
	if ctx.Err() != nil {
		return packageFailure(stderr, ctx.Err())
	}
	if json.NewEncoder(out).Encode(map[string]any{"schemaVersion": "fairyc.fix-preview/v1", "code": code, "edits": edits}) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
