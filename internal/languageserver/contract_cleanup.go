package languageserver

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/0disoft/fairyc/internal/bindingreport"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Decode only the source evidence needed for this explicit request.
type contractSpan struct {
	File  string
	Start int `json:"startByte"`
	End   int `json:"endByte"`
}
type contractReport struct {
	Schema string
	Source struct {
		Package, Module string
		SourceVerified  bool
		Navigation      bindingreport.Navigation
		Resources       []struct {
			Resource, Status string
			Calls            []struct {
				Role, Caller string
				At           contractSpan
			}
			CleanupExits []struct {
				Function string
				At       contractSpan
				Drops    []struct{ Type string }
			}
		}
	}
}

func (s *server) contractCleanup(m message) error {
	var p struct {
		TextDocument struct {
			URI     string
			Version *int
		}
		Position *Position
		Report   contractReport
	}
	if json.Unmarshal(m.Params, &p) != nil || p.TextDocument.Version == nil || p.Position == nil || p.Report.Schema != "fairyc.binding-diff/v3" {
		return s.invalidParams(m.ID, "expected a versioned document, position and binding-diff/v3 report")
	}
	d, err := s.synchronizedDocument(m.ID, p.TextDocument.URI)
	if d == nil {
		return err
	}
	stale := func() error {
		return s.response(m.ID, nil, -32801, "Contract review is stale or incomplete. Save changes and regenerate with --diff=v3 --module <module> --editor.")
	}
	source := p.Report.Source
	nav := source.Navigation
	if d.Version != *p.TextDocument.Version || !source.SourceVerified || len(nav.Inputs) != 3 || source.Module == "" {
		return stale()
	}
	offset, ok := d.positionByte(*p.Position)
	if !ok {
		return s.invalidParams(m.ID, "invalid UTF-16 position")
	}
	if err := s.ensureAnalysis(d); err != nil {
		return err
	}
	if d.View == nil || !d.View.clean || d.View.root == "" {
		return stale()
	}
	root := d.View.root
	var names []string
	for _, in := range nav.Inputs {
		if !filepath.IsLocal(in.Path) {
			return stale()
		}
		names = append(names, filepath.Join(root, filepath.FromSlash(in.Path)))
	}
	current, err := bindingreport.Snapshot(root, names...)
	if err != nil || !slices.Equal(current, nav.Inputs) {
		return stale()
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return stale()
	}
	digest, err := bindingreport.WorkspaceDigest(w)
	if err != nil || digest != nav.Workspace {
		return stale()
	}
	pkg, ok := w.Package(".")
	if !ok || pkg.Manifest.Package.UID != source.Package {
		return stale()
	}
	// Disk input matches the report. Also reject any unsaved project buffers.
	for _, pack := range w.Packages {
		if pack.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		for _, file := range pack.Sources {
			path := pack.LocalSourcePath(file.Path)
			for _, opened := range s.docs {
				if sameDocumentPath(opened.Path, path) && (opened.needsFullText || !bytes.Equal(opened.Text, file.Bytes)) {
					return stale()
				}
			}
		}
	}
	files := map[string][]byte{}
	for _, f := range pkg.Sources {
		files[f.Path] = f.Bytes
	}
	locations := []Location{}
	seen := map[Location]bool{}
	budget := maxMessage - 1024
	for _, resource := range source.Resources {
		if resource.Status != "mapped" {
			continue
		}
		callers := map[string]bool{}
		for _, call := range resource.Calls {
			at := call.At
			if _, ok := files[at.File]; ok && sameDocumentPath(pkg.LocalSourcePath(at.File), d.Path) && at.Start >= 0 && at.Start <= offset && offset < at.End && at.End <= len(d.Text) {
				callers[call.Caller] = true
			}
		}
		if len(callers) == 0 {
			continue
		}
		add := func(at contractSpan) bool {
			text, ok := files[at.File]
			if !ok || at.Start < 0 || at.Start >= at.End || at.End > len(text) || !utf8.RuneStart(text[at.Start]) || at.End < len(text) && !utf8.RuneStart(text[at.End]) {
				return false
			}
			path := pkg.LocalSourcePath(at.File)
			loc := Location{fileURI(path), textRange(text, at.Start, at.End)}
			if !seen[loc] {
				budget -= 6*len(loc.URI) + 128
				if budget < 0 || len(locations) >= maxReferenceLocations {
					return false
				}
				seen[loc] = true
				locations = append(locations, loc)
			}
			return true
		}
		for _, exit := range resource.CleanupExits {
			if !callers[exit.Function] {
				continue
			}
			for _, drop := range exit.Drops {
				if strings.HasSuffix(drop.Type, "::"+source.Module+"::"+resource.Resource) {
					if !add(exit.At) {
						return stale()
					}
					break
				}
			}
		}
		for _, call := range resource.Calls {
			if call.Role == "release" && !add(call.At) {
				return stale()
			}
		}
	}
	return s.response(m.ID, locations, 0, "")
}
