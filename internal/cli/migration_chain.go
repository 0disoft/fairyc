package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/hir"
)

type migrationSnapshot struct {
	SDK        string            `json:"sdk"`
	Generics   map[string]string `json:"genericInterfaces"`
	Interfaces map[string]string `json:"interfaces"`
}

type migrationStage struct {
	Review *migrationReview  `json:"review,omitempty"`
	Lines  map[string][]int  `json:"sourceLines,omitempty"`
	Source migrationSnapshot `json:"source"`
	Target migrationSnapshot `json:"target"`
	Plan   migrationPlan     `json:"plan"`
}

type migrationChain struct {
	Schema   string           `json:"schema"`
	Compiler string           `json:"compiler"`
	Ready    bool             `json:"ready"`
	Stages   []migrationStage `json:"stages"`
}

// Advance only via the exact verified output of the preceding preview.
// No plan or file supplied by the caller is used to authorize writes.
func migrationChainJSON(ctx context.Context, path string, out, stderr io.Writer, trace bool) int {
	info, _ := debug.ReadBuildInfo()
	report := migrationChain{Schema: "fairyc.migration-chain/v1", Compiler: versionText(info)}
	if trace {
		report.Schema = "fairyc.migration-chain/v2"
	}
	parent, err := os.MkdirTemp("", "fairyc-chain-")
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer os.RemoveAll(parent)
	code := ExitFormattingDifference
	for from := 1; from <= 3; from++ {
		next := filepath.Join(parent, fmt.Sprint(from))
		if err := os.Mkdir(next, 0700); err != nil {
			return packageFailure(stderr, err)
		}
		stage := migrationStage{Plan: newMigrationPlan(from), Lines: map[string][]int{}}
		if trace {
			stage.Review = &migrationReview{Status: "manual"}
			if from > 1 {
				stage.Review.sourceLines = report.Stages[0].Lines
			}
		}
		var diag bytes.Buffer
		code = migrateIn(ctx, path, next, false, from, io.Discard, &diag, &stage.Plan, &stage, nil)
		if trace && stage.Plan.Ready {
			stage.Review.Status = "automatic"
		}
		stage.Plan.Reason = strings.ReplaceAll(strings.TrimSpace(diag.String()), parent, "<preview>")
		report.Stages = append(report.Stages, stage)
		if code != ExitFormattingDifference || !stage.Plan.Ready {
			break
		}
		path = next
		report.Ready = from == 3
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return migrationReportFailure(stderr, "no files changed", err)
	}
	return code
}

// Generated resource names contain the package digest. Keep nominal owner,
// declaration and concrete substitutions distinct when comparing two builds.
func migrationResourceName(module, name string, bindings []genericplan.Binding) string {
	raw, _ := json.Marshal([]any{module, name, bindings})
	return fmt.Sprintf("$resource$%x", sha256.Sum256(raw))
}

// Only replace the final nominal component of a verified specialization.
// The package, module and any view/edit prefix remain part of type equality.
func migrationType(t hir.Type, resources map[string]string) hir.Type {
	if len(resources) > 0 && t != (hir.Type{}) {
		text := t.String()
		if i := strings.LastIndex(text, "::"); i >= 0 {
			if canonical, ok := resources[text[i+2:]]; ok {
				return hir.ParseType(text[:i+2] + canonical)
			}
		}
	}
	return t
}
