package cli

import (
	"bytes"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type migrationReview struct {
	Status      string            `json:"status"`
	Diagnostics []migrationEffect `json:"diagnostics,omitempty"`
	sourceLines map[string][]int
}

type migrationEffect struct {
	Code     string          `json:"code"`
	Function string          `json:"function"`
	Effect   hir.Effect      `json:"effect"`
	Path     []string        `json:"path"`
	Sites    []migrationSite `json:"sites"`
}

type migrationSite struct {
	Role     string `json:"role"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"convertedLine,omitempty"`
	Original int    `json:"originalLine,omitempty"`
}

// Use the analyzed snapshot, including SDK edges. Only local files with
// an actual first-stage mapping have a corresponding language 21 line.
func (r *migrationReview) capture(w workspaceloader.Workspace, reports []mir.ExecutionSummary) {
	locate := func(role string, span hir.Span) migrationSite {
		s := migrationSite{Role: role}
		name, data, ok := w.DiagnosticSource(span.SourceFile())
		if !ok || span.StartByte < 0 || span.StartByte > len(data) {
			return s
		}
		s.File = name
		s.Line = 1 + bytes.Count(data[:span.StartByte], []byte{'\n'})
		if absolute, _ := w.DiagnosticLocalSource(span); absolute != "" {
			rel, err := filepath.Rel(w.Root, absolute)
			if err == nil && filepath.IsLocal(rel) {
				s.File = filepath.ToSlash(rel)
				if lines := r.sourceLines[s.File]; s.Line <= len(lines) {
					s.Original = lines[s.Line-1]
				}
			}
		}
		return s
	}
	for _, report := range reports {
		if report.Forbidden == "" {
			continue
		}
		d := migrationEffect{Code: "E7103", Function: report.Function, Effect: report.Forbidden, Path: report.Path, Sites: []migrationSite{locate("declaration", report.Span)}}
		for _, site := range report.Trace {
			d.Sites = append(d.Sites, locate(site.Role, site.Span))
		}
		r.Diagnostics = append(r.Diagnostics, d)
	}
}
