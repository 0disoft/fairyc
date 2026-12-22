package cli

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type checkJSONReport struct {
	SchemaVersion string                `json:"schemaVersion"`
	Status        string                `json:"status"`
	Lock          *string               `json:"lock"`
	Summary       *checkJSONSummary     `json:"summary"`
	Diagnostics   []checkJSONDiagnostic `json:"diagnostics"`
}

type checkJSONSummary struct {
	Instances    int `json:"instances"`
	SourceFiles  int `json:"sourceFiles"`
	MIRFunctions int `json:"mirFunctions"`
}

type checkJSONDiagnostic struct {
	Code     string             `json:"code"`
	Location *checkJSONLocation `json:"location"`
	Related  []checkJSONRelated `json:"related,omitempty"`
}

type checkJSONRelated struct {
	Role     string             `json:"role"`
	Location *checkJSONLocation `json:"location"`
}

type checkJSONLocation struct {
	Path      string `json:"path"`
	StartByte int    `json:"startByte"`
	EndByte   int    `json:"endByte"`
}

func writeCheckJSON(stdout, stderr io.Writer, lockState string, summary *checkJSONSummary, diagnostics []checkJSONDiagnostic, status int) int {
	report := checkJSONReport{SchemaVersion: "fairyc.check-report/v1", Status: "failed", Summary: summary, Diagnostics: diagnostics}
	if status == ExitSuccess {
		report.Status = "ok"
		report.Diagnostics = []checkJSONDiagnostic{}
	}
	if lockState != "" {
		report.Lock = &lockState
	}
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		return outputError(stderr)
	}
	return status
}

func writeCheckJSONSyntax(stdout, stderr io.Writer, sourceRoot, lockState string, failure *workspaceloader.LoadError) int {
	root, err := filepath.Abs(sourceRoot)
	if err != nil {
		return internalError(stderr)
	}
	diagnostics := make([]checkJSONDiagnostic, 0, len(failure.Diagnostics))
	for _, value := range failure.Diagnostics {
		report := value.SourceReport()
		location := checkJSONSourceLocation(root, failure.AbsoluteSourcePath, report.Span, len(failure.Source))
		diagnostics = append(diagnostics, checkJSONDiagnostic{Code: report.Code, Location: location})
	}
	return writeCheckJSON(stdout, stderr, lockState, nil, diagnostics, ExitSourceDiagnostics)
}

func writeCheckJSONPackageFailure(stdout, stderr io.Writer, lockState string, err error) int {
	code := "workspace-failure"
	var lockErr workspaceLockError
	if errors.As(err, &lockErr) {
		code = "lock-failure"
	}
	return writeCheckJSON(stdout, stderr, lockState, nil, []checkJSONDiagnostic{{Code: code}}, ExitPackageFailure)
}

func writeCheckJSONResult(stdout, stderr io.Writer, workspace workspaceloader.Workspace, lockState string, sourceFiles int, result compiler.Result) int {
	if values := result.Semantic.Diagnostics; len(values) != 0 {
		diagnostics := make([]checkJSONDiagnostic, 0, len(values))
		for _, value := range values {
			item := semanticJSONDiagnostic(workspace, value)
			diagnostics = append(diagnostics, item)
		}
		return writeCheckJSON(stdout, stderr, lockState, nil, diagnostics, ExitSourceDiagnostics)
	}
	if values := result.Semantic.Unsupported; len(values) != 0 {
		diagnostics := make([]checkJSONDiagnostic, 0, len(values))
		for _, value := range values {
			path, size := workspace.DiagnosticLocalSource(value.Span)
			report := value.SourceReport()
			diagnostics = append(diagnostics, checkJSONDiagnostic{Code: report.Code, Location: checkJSONSourceLocation(workspace.Root, path, report.Span, size)})
		}
		return writeCheckJSON(stdout, stderr, lockState, nil, diagnostics, ExitSourceDiagnostics)
	}
	if !result.Verified {
		return internalError(stderr)
	}
	summary := checkJSONSummary{Instances: len(workspace.Graph.Nodes), SourceFiles: sourceFiles, MIRFunctions: len(result.MIR.Functions)}
	return writeCheckJSON(stdout, stderr, lockState, &summary, nil, ExitSuccess)
}

func checkJSONSourceLocation(root, absolute string, span diagnostic.Span, size int) *checkJSONLocation {
	if !filepath.IsAbs(absolute) || !span.Valid(size) {
		return nil
	}
	relative, err := filepath.Rel(root, absolute)
	if err != nil {
		return nil
	}
	path := filepath.ToSlash(relative)
	if packagecontent.ValidatePath(path) != nil {
		return nil
	}
	return &checkJSONLocation{Path: path, StartByte: span.StartByte, EndByte: span.EndByte}
}

func semanticJSONDiagnostic(workspace workspaceloader.Workspace, value semantic.Diagnostic) checkJSONDiagnostic {
	locate := func(span hir.Span, bytes diagnostic.Span) *checkJSONLocation {
		path, size := workspace.DiagnosticLocalSource(span)
		return checkJSONSourceLocation(workspace.Root, path, bytes, size)
	}
	report := value.SourceReport()
	item := checkJSONDiagnostic{Code: report.Code, Location: locate(value.Primary, report.Span)}
	for _, related := range value.Related {
		span := diagnostic.Span{StartByte: related.Span.StartByte, EndByte: related.Span.EndByte}
		item.Related = append(item.Related, checkJSONRelated{Role: related.Role, Location: locate(related.Span, span)})
	}
	return item
}
