package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type migrationPlan struct {
	Schema      string                `json:"schema"`
	From        int                   `json:"from"`
	To          int                   `json:"to"`
	Status      string                `json:"comparison"`
	Ready       bool                  `json:"ready"`
	Reason      string                `json:"reason"`
	Files       []migrationChange     `json:"files"`
	Differences []migrationDifference `json:"differences"`
}
type migrationChange struct {
	File   string `json:"file"`
	Before string `json:"beforeSha256"`
	After  string `json:"afterSha256"`
}
type migrationDifference struct {
	File     string `json:"file"`
	Function string `json:"function"`
	Field    string `json:"field"`
	Before   any    `json:"before"`
	After    any    `json:"after"`
	Reason   string `json:"reason"`
}

func newMigrationPlan(from int) migrationPlan {
	return migrationPlan{Schema: "fairyc.migration-plan/v1", From: from, To: from + 1, Status: "unavailable", Files: []migrationChange{}, Differences: []migrationDifference{}}
}

func migrationJSON(ctx context.Context, path string, from int, out, stderr io.Writer) int {
	p := newMigrationPlan(from)
	var diag bytes.Buffer
	code := migrateLanguage(ctx, path, false, from, io.Discard, &diag, &p, nil)
	p.Reason = strings.TrimSpace(diag.String())
	if err := json.NewEncoder(out).Encode(p); err != nil {
		return migrationReportFailure(stderr, "no files changed", err)
	}
	return code
}

func (p *migrationPlan) record(edits []migrationEdit) {
	for _, e := range edits {
		if bytes.Equal(e.Before, e.After) {
			continue
		}
		c := migrationChange{File: filepath.ToSlash(e.Path), After: fmt.Sprintf("%x", sha256.Sum256(e.After))}
		if e.Before != nil {
			c.Before = fmt.Sprintf("%x", sha256.Sum256(e.Before))
		}
		p.Files = append(p.Files, c)
	}
}

func migrationDifferences(original, staged workspaceloader.Workspace, a, b mir.Program) []migrationDifference {
	diffs := []migrationDifference{}
	oldRoot, _ := original.Package(".")
	newRoot, _ := staged.Package(".")
	// Language 24 records visibility even when no execution profile was requested.
	visibilityAdded := oldRoot.Manifest.Package.Language == source.LanguageV3 && newRoot.Manifest.Package.Language == source.LanguageV4
	var file, name string
	locate := func(w workspaceloader.Workspace, span hir.Span, n string) {
		name = n
		file = span.Source
		if path, _ := w.DiagnosticLocalSource(span); path != "" {
			if rel, err := filepath.Rel(w.Root, path); err == nil {
				file = filepath.ToSlash(rel)
			}
		}
	}
	add := func(field string, old, next any, reason string) {
		diffs = append(diffs, migrationDifference{file, name, field, old, next, reason})
	}
	for k := 0; k < max(len(a.ForeignFunctions), len(b.ForeignFunctions)); k++ {
		if k >= len(a.ForeignFunctions) {
			y := b.ForeignFunctions[k]
			locate(staged, y.Span, y.Name)
			add("foreign.name", nil, y.Name, "foreign declaration added")
			continue
		}
		x := a.ForeignFunctions[k]
		locate(original, x.Span, x.Name)
		if k >= len(b.ForeignFunctions) {
			add("foreign.name", x.Name, nil, "foreign declaration removed")
			continue
		}
		y := b.ForeignFunctions[k]
		if x.Name != y.Name {
			add("foreign.name", x.Name, y.Name, "foreign identity or order changed")
			continue
		}
		if x.LinkName != y.LinkName {
			add("foreign.linkName", x.LinkName, y.LinkName, "external symbol changed")
		}
		if !mir.CompatibleForeignSignature(x, y) {
			start := len(diffs)
			if x.Ownership != y.Ownership {
				add("foreign.ownership", x.Ownership, y.Ownership, "foreign ownership changed")
			}
			if x.ABI != y.ABI {
				add("foreign.abi", x.ABI, y.ABI, "calling convention changed")
			}
			if x.ResultType != y.ResultType {
				add("foreign.result", x.ResultType, y.ResultType, "foreign result changed")
			}
			if !slices.Equal(x.ParameterTypes, y.ParameterTypes) {
				add("foreign.parameters", x.ParameterTypes, y.ParameterTypes, "foreign inputs changed")
			}
			if len(diffs) == start {
				add("foreign.signature", x, y, "incompatible foreign signature")
			}
		}
	}
	for k := 0; k < max(len(a.Functions), len(b.Functions)); k++ {
		if k >= len(a.Functions) {
			y := b.Functions[k]
			locate(staged, y.Span, y.Name)
			add("name", nil, y.Name, "function added")
			continue
		}
		x := a.Functions[k]
		locate(original, x.Span, x.Name)
		if k >= len(b.Functions) {
			add("name", x.Name, nil, "function removed")
			continue
		}
		y := b.Functions[k]
		if x.Name != y.Name {
			add("name", x.Name, y.Name, "function identity changed")
			continue
		}
		if x.ResultType != y.ResultType {
			add("result", x.ResultType, y.ResultType, "return type changed")
		}
		if !slices.Equal(x.ParameterTypes, y.ParameterTypes) {
			add("parameters", x.ParameterTypes, y.ParameterTypes, "function inputs changed")
		}
		if x.Execution != y.Execution && !(visibilityAdded && x.Execution == "" && (y.Execution == "public" || y.Execution == "private")) {
			add("execution", x.Execution, y.Execution, "execution profile changed")
		}
		if !slices.Equal(x.Loans, y.Loans) {
			add("loans", x.Loans, y.Loans, "borrow relationships changed")
		}
		if !slices.Equal(x.ReturnOrigins, y.ReturnOrigins) {
			add("returnOrigins", x.ReturnOrigins, y.ReturnOrigins, "returned borrow origins changed")
		}
		if !slices.Equal(x.Effects, y.Effects) {
			add("effects", x.Effects, y.Effects, "declared effects changed")
		}
		if x.DropGlueFor != y.DropGlueFor {
			add("dropGlueFor", x.DropGlueFor, y.DropGlueFor, "drop target changed")
		}
		// Bindings move during rewriting. Match each original resource by ordinal and type.
		actions := func(path string, u, v []mir.CleanupAction) {
			if len(u) != len(v) {
				add(path+".length", len(u), len(v), "cleanup count changed")
			}
			for j := 0; j < min(len(u), len(v)); j++ {
				i, o := u[j], v[j]
				prefix := fmt.Sprintf("%s[%d]", path, j)
				if i.Kind != o.Kind {
					add(prefix+".kind", i.Kind, o.Kind, "cleanup operation changed")
				}
				before := migrationResource(x.Resources, i.Binding)
				after := migrationResource(y.Resources, o.Binding)
				if before != after {
					add(prefix+".resource", before, after, "cleanup target or type changed")
				}
			}
		}
		if len(x.CleanupPaths) != len(y.CleanupPaths) {
			add("cleanup.length", len(x.CleanupPaths), len(y.CleanupPaths), "exit count changed")
		}
		for j := 0; j < min(len(x.CleanupPaths), len(y.CleanupPaths)); j++ {
			i, o := x.CleanupPaths[j], y.CleanupPaths[j]
			path := fmt.Sprintf("cleanup[%d]", j)
			if i.ExitKind != o.ExitKind {
				add(path+".exit", i.ExitKind, o.ExitKind, "exit kind changed")
			}
			actions(path+".actions", i.Actions, o.Actions)
		}
		if len(x.ResultBranches) != len(y.ResultBranches) {
			add("branches.length", len(x.ResultBranches), len(y.ResultBranches), "result branch count changed")
		}
		for j := 0; j < min(len(x.ResultBranches), len(y.ResultBranches)); j++ {
			i, o := x.ResultBranches[j], y.ResultBranches[j]
			path := fmt.Sprintf("branches[%d]", j)
			if i.EvaluationCount != o.EvaluationCount {
				add(path+".evaluations", i.EvaluationCount, o.EvaluationCount, "evaluation count changed")
			}
			if i.SuccessPayload != o.SuccessPayload {
				add(path+".success", i.SuccessPayload, o.SuccessPayload, "success payload changed")
			}
			if i.ErrorPayload != o.ErrorPayload {
				add(path+".error", i.ErrorPayload, o.ErrorPayload, "error payload changed")
			}
			if !slices.Equal(i.ResultTemporaryDeadOn, o.ResultTemporaryDeadOn) {
				add(path+".deadOn", i.ResultTemporaryDeadOn, o.ResultTemporaryDeadOn, "temporary lifetime changed")
			}
			actions(path+".errorCleanup", i.ErrorCleanupActions, o.ErrorCleanupActions)
		}
	}
	return diffs
}

func migrationResource(resources []mir.ResourceLocal, binding hir.Span) string {
	for k, r := range resources {
		if r.Binding == binding {
			return fmt.Sprintf("%d:%v", k, r.Type)
		}
	}
	return "unbound"
}
