package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func executionReport(ctx context.Context, root string, out, stderr io.Writer, trace bool) int {
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return pipelineFailure(stderr, err)
	}
	if w.Packages[0].Manifest.Package.Language != source.LanguageV4 {
		return invocationError(stderr, "effects requires fairyc-language/24")
	}
	result, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return pipelineFailure(stderr, err)
	}
	if !result.Verified && len(result.Execution) == 0 {
		return checkLoadedWorkspace(w, "unlocked", workspaceCheckOptions{stable: true}, io.Discard, stderr)
	}
	report := map[string]any{"schema": "fairyc.execution/v1", "language": source.LanguageV4, "accepted": result.Verified, "functions": result.Execution}
	if trace {
		report["schema"] = "fairyc.execution/v2"
		type traced struct {
			checkJSONDiagnostic
			Message string `json:"message"`
		}
		diagnostics := []traced{}
		for _, d := range result.Semantic.Diagnostics {
			diagnostics = append(diagnostics, traced{semanticJSONDiagnostic(w, d), d.SourceReport().Message})
		}
		report["diagnostics"] = diagnostics
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return outputError(stderr)
	}
	if !result.Verified {
		fmt.Fprintln(stderr, "fairyc: execution contract rejected")
		return ExitSourceDiagnostics
	}
	return ExitSuccess
}
