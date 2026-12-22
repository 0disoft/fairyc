package cli

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type effectMigration struct {
	Schema   string            `json:"schema"`
	Changes  []effectInsertion `json:"changes"`
	Digest   string            `json:"planSha256"`
	accepted string
}

type effectInsertion struct {
	File     string       `json:"file"`
	Function string       `json:"function"`
	Offset   int          `json:"startByte"`
	Effects  []hir.Effect `json:"effects"`
	Insert   string       `json:"insert"`
}

// Only the isolated language 24 snapshot is edited. The normal migration
// comparison must still match every contract except the proposed additions.
func (p *effectMigration) stage(w workspaceloader.Workspace, edits []migrationEdit, expected *mir.Program) error {
	prepared, err := workspacecompiler.Prepare(w)
	if err != nil {
		return err
	}
	checked, err := prepared.Check()
	if err != nil {
		return err
	}
	files := map[string]*migrationEdit{}
	for i := range edits {
		files[filepath.ToSlash(edits[i].Path)] = &edits[i]
	}
	for _, r := range checked.Execution {
		if r.Forbidden == "" {
			continue
		}
		manual := fmt.Errorf("E7103: review %s manually", r.Function)
		if r.Profile != "public" || !hir.ExecutionEffect(r.Forbidden) {
			return manual
		}
		abs, _ := w.DiagnosticLocalSource(r.Span)
		rel, err := filepath.Rel(w.Root, abs)
		if err != nil || !filepath.IsLocal(rel) {
			return manual
		}
		file := filepath.ToSlash(rel)
		e := files[file]
		pos := r.Span.StartByte
		if e == nil || pos < 0 || pos >= len(e.After) || !bytes.HasPrefix(e.After[pos:], []byte("export")) {
			return manual
		}
		i, ok := slices.BinarySearchFunc(expected.Functions, r.Function, func(f mir.Function, name string) int { return strings.Compare(f.Name, name) })
		if !ok || len(expected.Functions[i].Effects) != 0 {
			return manual
		}
		costs := hir.CanonicalEffects(hir.ExecutionEffects(r.Effects))
		names := make([]string, len(costs))
		for j, cost := range costs {
			names[j] = string(cost)
		}
		newline := "\n"
		if bytes.Contains(e.After, []byte("\r\n")) {
			newline = "\r\n"
		}
		p.Changes = append(p.Changes, effectInsertion{file, r.Function, pos, costs, "@effects(" + strings.Join(names, ", ") + ")" + newline})
		expected.Functions[i].Effects = costs
	}
	if len(p.Changes) == 0 {
		return fmt.Errorf("no automatic effect additions available; use --check --json")
	}
	slices.SortFunc(p.Changes, func(a, b effectInsertion) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return cmp.Compare(a.Offset, b.Offset)
	})
	for i := 0; i < len(p.Changes); {
		e := files[p.Changes[i].File]
		var buf bytes.Buffer
		last := 0
		for i < len(p.Changes) && files[p.Changes[i].File] == e {
			c := p.Changes[i]
			buf.Write(e.After[last:c.Offset])
			buf.WriteString(c.Insert)
			last = c.Offset
			i++
		}
		buf.Write(e.After[last:])
		e.After = buf.Bytes()
		if err := os.WriteFile(filepath.Join(w.Root, e.Path), e.After, 0600); err != nil {
			return err
		}
	}
	return nil
}

func (p *effectMigration) confirm(edits []migrationEdit, write bool, out, stderr io.Writer) int {
	p.Schema = "fairyc.migration-effects/v1"
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(p); err != nil {
		return packageFailure(stderr, err)
	}
	// Include unchanged sources, manifests and the lock, including its absence.
	for _, e := range edits {
		if err := enc.Encode([]any{filepath.ToSlash(e.Path), e.Before == nil, sha256.Sum256(e.Before), sha256.Sum256(e.After)}); err != nil {
			return packageFailure(stderr, err)
		}
	}
	p.Digest = fmt.Sprintf("%x", h.Sum(nil))
	if !write {
		if err := json.NewEncoder(out).Encode(p); err != nil {
			return migrationReportFailure(stderr, "no files changed", err)
		}
	} else if p.accepted != p.Digest {
		return packageFailure(stderr, fmt.Errorf("effect plan mismatch; review --plan-effects --json again"))
	}
	return ExitSuccess
}
