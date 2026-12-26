package languageserver

import (
	"context"
	"encoding/json"

	"github.com/0disoft/fairyc/internal/hostlibrary"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// Explicit, read-only review. Never run the project's C toolchain in the editor.
func (s *server) hostABI(m message) error {
	var p struct {
		TextDocument struct {
			URI     string
			Version *int
		}
		Baseline   *hostlibrary.Review
		PlanSHA256 *string
	}
	if len(m.Params) > hostlibrary.MaxReview+4096 || json.Unmarshal(m.Params, &p) != nil || p.TextDocument.Version == nil {
		return s.invalidParams(m.ID, "expected versioned document and optional host ABI baseline")
	}
	d, err := s.synchronizedDocument(m.ID, p.TextDocument.URI)
	if d == nil {
		return err
	}
	stale := func() error {
		return s.response(m.ID, nil, -32801, "Stale or unavailable host ABI review. Refresh the document and plan.")
	}
	if d.Version != *p.TextDocument.Version {
		return stale()
	}
	if err = s.ensureAnalysis(d); err != nil {
		return err
	}
	if d.View == nil || !d.View.clean || d.View.root == "" {
		return stale()
	}
	root := d.View.root
	overlays := map[string][]byte{}
	for _, opened := range s.docs {
		if contained(root, opened.Path) {
			if opened.needsFullText {
				return stale()
			}
			overlays[opened.Path] = opened.Text
		}
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	w, err := workspaceloader.LoadEditorOverlaysContext(ctx, root, overlays)
	if err != nil {
		return stale()
	}
	r, err := hostlibrary.ReviewABI(ctx, root, w, p.Baseline, p.PlanSHA256)
	if err != nil {
		return stale()
	}
	return s.response(m.ID, r, 0, "")
}
