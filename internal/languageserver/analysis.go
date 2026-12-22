package languageserver

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interfacereview"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const sourceNotInProjectDiagnostic = "editor-source-not-in-project"

type sourceKey struct {
	Package hir.PackageID
	Path    string
}
type sourceView struct {
	Path   string
	Text   []byte
	Module *ast.Module
	SDKURI string
}
type lspDiagnostic struct {
	Range              Range                   `json:"range"`
	Severity           int                     `json:"severity"`
	Code               string                  `json:"code"`
	Source             string                  `json:"source"`
	Message            string                  `json:"message"`
	RelatedInformation []diagnosticRelatedInfo `json:"relatedInformation,omitempty"`
}

type diagnosticRelatedInfo struct {
	Location Location `json:"location"`
	Message  string   `json:"message"`
}
type analysis struct {
	callerReviews   map[hir.Span]interfacereview.Verdict
	moduleGraph     *workspacecompiler.ModuleGraph
	leavesChecked   int
	moduleFallback  string
	result          editorSemanticFacts
	files           map[sourceKey]sourceView
	imports         map[sourceKey]hir.PackageID
	diagnostics     map[string][]lspDiagnostic
	positions       map[string]*positionIndex
	definitions     map[string][]definitionSpan
	resolutionRuns  map[string][][]semantic.Resolution
	completion      completionSourceIndex
	clean           bool
	root            string
	snapshot        *workspaceloader.FileSnapshot
	syntaxSnapshot  *workspaceloader.EditorSyntaxSnapshot
	standalone      [sha256.Size]byte
	standaloneValid bool
	lastUsed        uint64
	budgetExceeded  bool
	unsynchronized  bool
	repair          *syntaxRepair
	sourceCharge    int64
	sourceCharged   bool
}

func projectRoot(boundary, startDirectory string) string {
	if boundary == "" || !projectDirectoryPath(boundary, boundary) {
		return ""
	}
	packageDirectory := ""
	for directory := startDirectory; contained(boundary, directory); directory = filepath.Dir(directory) {
		info, err := os.Lstat(filepath.Join(directory, "fairy.toml"))
		if err == nil && info.Mode().IsRegular() {
			if !projectDirectoryPath(boundary, directory) {
				return ""
			}
			packageDirectory = directory
			break
		}
		if sameDocumentPath(directory, boundary) || directory == filepath.Dir(directory) {
			break
		}
	}
	if packageDirectory == "" {
		return ""
	}
	// A member manifest cannot carry the outer catalog. Prefer the nearest explicit
	// workspace whose members name this package directory exactly.
	for directory := filepath.Dir(packageDirectory); contained(boundary, directory); directory = filepath.Dir(directory) {
		if workspaceContainsPackage(directory, packageDirectory) {
			return directory
		}
		if sameDocumentPath(directory, boundary) || directory == filepath.Dir(directory) {
			break
		}
	}
	return packageDirectory
}

func projectDirectoryPath(root, directory string) bool {
	info, err := os.Lstat(root)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false
	}
	relative, err := filepath.Rel(root, directory)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return false
	}
	current := root
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err = os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return false
		}
	}
	return true
}

func workspaceContainsPackage(directory, packageDirectory string) bool {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return false
	}
	defer root.Close()
	file, err := durablefile.OpenRegular(root, projectmanifest.FileName)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > projectmanifest.MaxBytes {
		return false
	}
	contents, err := io.ReadAll(io.LimitReader(file, projectmanifest.MaxBytes+1))
	if err != nil || len(contents) > projectmanifest.MaxBytes {
		return false
	}
	manifest, err := projectmanifest.Parse(contents)
	if err != nil || !manifest.Workspace.Present {
		return false
	}
	packageDirectory = filepath.Clean(packageDirectory)
	for _, member := range manifest.Workspace.Members {
		if filepath.Clean(filepath.Join(directory, filepath.FromSlash(member))) == packageDirectory {
			return true
		}
	}
	return false
}
func (s *server) analyze(d *document, root string) *analysis {
	result, _ := s.analyzeContext(context.Background(), d, root)
	return result
}

type analysisOptions struct {
	callerBaseline        *interfacereview.CallerEvidence
	sourceLimit           int64
	reserveSource         func(int64) (bool, error)
	retainedSyntaxWeight  func() int64
	sdkSourceNavigation   bool
	diagnosticRelatedInfo bool
}

func (options analysisOptions) admitSource(required int64) (bool, error) {
	if options.reserveSource != nil {
		return options.reserveSource(required)
	}
	return required >= 0 && required <= options.sourceLimit, nil
}

func (options analysisOptions) syntaxRoom() int64 {
	if options.retainedSyntaxWeight == nil {
		return maxSessionSyntaxWeight
	}
	return maxSessionSyntaxWeight - options.retainedSyntaxWeight()
}

func (s *server) analyzeContext(ctx context.Context, d *document, root string) (*analysis, error) {
	return analyzeDocument(ctx, d, root, s.docs, analysisOptions{
		sourceLimit:           s.analysisSourceLimit(),
		callerBaseline:        s.callerBaseline,
		reserveSource:         s.reserveAnalysisSource,
		retainedSyntaxWeight:  s.retainedSyntaxWeight,
		sdkSourceNavigation:   s.sdkSourceNavigation,
		diagnosticRelatedInfo: s.diagnosticRelatedInfo,
	})
}

func analyzeDocument(ctx context.Context, d *document, root string, documents map[string]*document, options analysisOptions) (result *analysis, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = nil, canceled
		}
	}()
	ctx = semantic.WithOwnershipUses(ctx)
	ctx = semantic.WithFFIPaths(ctx)
	if previous := d.View; !d.needsFullText && root == "" && previous != nil && previous.root == "" && previous.standaloneValid && previous.standalone == sha256.Sum256(d.Text) {
		return previous, nil
	}
	a := &analysis{root: root, files: map[sourceKey]sourceView{}, imports: map[sourceKey]hir.PackageID{}, diagnostics: map[string][]lspDiagnostic{}}
	if d.needsFullText && root == "" {
		a.unsynchronized = true
		a.add(d.Path, d.Text, 0, 0, "editor-document-unsynchronized", "Document needs full synchronization")
		return a, nil
	}
	if root != "" {
		overlays := map[string][]byte{}
		unsynchronized := map[string]struct{}{}
		for _, opened := range documents {
			if contained(root, opened.Path) {
				overlays[opened.Path] = opened.Text
				if opened.needsFullText {
					unsynchronized[opened.Path] = struct{}{}
				}
			}
		}
		blockProject := func() *analysis {
			view := &analysis{root: root, diagnostics: map[string][]lspDiagnostic{}, unsynchronized: true}
			for filename, text := range overlays {
				view.add(filename, text, 0, 0, "editor-document-unsynchronized", "An open document in this project needs full synchronization")
			}
			return view
		}
		// A rejected edit blocks project facts only when that document is a
		// source in the current graph. Directory containment is not membership.
		usesUnsynchronizedSource := func(files map[sourceKey]sourceView) bool {
			if len(unsynchronized) == 0 {
				return false
			}
			for _, file := range files {
				if _, pending := unsynchronized[file.Path]; pending {
					return true
				}
			}
			return false
		}
		if previous := d.View; previous != nil && previous.root == root && previous.snapshot != nil {
			current, err := previous.snapshot.Matches(ctx, overlays)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err == nil && current {
				if usesUnsynchronizedSource(previous.files) {
					return blockProject(), nil
				}
				return previous, nil
			}
		}
		var previousSyntax *workspaceloader.EditorSyntaxSnapshot
		if d.View != nil && d.View.root == root {
			previousSyntax = d.View.syntaxSnapshot
		}
		if previousSyntax == nil && d.LastClean != nil && d.LastClean.root == root {
			previousSyntax = d.LastClean.syntaxSnapshot
		}
		var lockDigest [sha256.Size]byte
		var lockPresent bool
		readPin := func() (*sdkstdlib.Pin, error) {
			lock, contents, err := lockfile.ReadWithOptions(filepath.Join(root, lockfile.FileName), lockfile.ReadOptions{Context: ctx})
			if errors.Is(err, os.ErrNotExist) {
				return nil, nil
			}
			if err != nil {
				return nil, fmt.Errorf("read editor SDK selection from %s: %w", lockfile.FileName, err)
			}
			lockDigest = sha256.Sum256(contents)
			lockPresent = true
			return lock.SDKPin()
		}
		workspace, parsedSyntax, err := workspaceloader.LoadEditorSyntaxWithSDKPin(ctx, root, overlays, previousSyntax, readPin)
		if err != nil {
			if len(unsynchronized) != 0 {
				return blockProject(), nil
			}
			var load *workspaceloader.LoadError
			if errors.As(err, &load) && len(load.Diagnostics) > 0 {
				filename := load.AbsoluteSourcePath
				if filename == "" {
					filename = filepath.Join(root, filepath.FromSlash(load.Path))
				}
				a.repair = singleSyntaxRepair(filename, load.RelativeSourcePath, load.Diagnostics)
				for _, diag := range load.Diagnostics {
					a.addSourceReport(filename, load.Source, diag.SourceReport())
				}
			}
			// Every open file receives an explicit unavailable diagnostic; no stale clean results.
			for filename, text := range overlays {
				if len(a.diagnostics[filename]) == 0 {
					a.add(filename, text, 0, 0, "workspace-analysis-unavailable", internalDiagnostic(err))
				}
			}
			a.sourceCharge, a.sourceCharged = analysisSourceBytes(a), true
			if retained, err := options.admitSource(a.sourceCharge); err != nil {
				return nil, err
			} else if !retained {
				return analysisBudgetUnavailable(d, root, overlays, options.sourceLimit), nil
			}
			return a, nil
		}
		a.sourceCharge, a.sourceCharged = workspaceSourceBytes(workspace), true
		if retained, err := options.admitSource(a.sourceCharge); err != nil {
			return nil, err
		} else if !retained {
			return analysisBudgetUnavailable(d, root, overlays, options.sourceLimit), nil
		}
		if parsedSyntax.Weight() > 0 && parsedSyntax.Weight() <= options.syntaxRoom() {
			a.syntaxSnapshot = parsedSyntax
		}
		prepared, packages, err := workspacecompiler.PrepareForEditor(workspace)
		if err != nil {
			if len(unsynchronized) != 0 {
				return blockProject(), nil
			}
			a.add(d.Path, d.Text, 0, 0, "editor-analysis-failed", internalDiagnostic(err))
			return a, nil
		}
		for imported := range prepared.Imports() {
			a.imports[sourceKey{imported.FromPackage, imported.ImportPath}] = imported.ToPackage
		}
		for _, p := range packages {
			loaded := p.Package
			for _, file := range loaded.Sources {
				view := sourceView{Text: file.Bytes, Module: file.Module}
				if loaded.SourceKind == workspaceloader.SourceKindSDK {
					if options.sdkSourceNavigation {
						view.SDKURI = sdkSourceURI(file.Path, file.Bytes)
					}
				} else {
					view.Path = loaded.LocalSourcePath(file.Path)
				}
				a.files[sourceKey{p.ID, file.Path}] = view
			}
		}
		if usesUnsynchronizedSource(a.files) {
			return blockProject(), nil
		}
		current := workspaceloader.NewEditorFileSnapshot(workspace, overlays, lockDigest, lockPresent)
		previous := d.View
		if options.callerBaseline != nil {
			previous = nil
		} // Review needs current MIR spans and owner slots.
		if facts, reused := a.checkEditedModules(ctx, prepared, current, previous); reused {
			a.result, a.snapshot = facts, current
		} else {
			result, err := prepared.CheckContext(ctx)
			if err == nil && result.Verified && options.callerBaseline != nil {
				a.callerReviews = interfacereview.ReviewCurrent(ctx, *options.callerBaseline, workspace, result)
			}
			a.result = projectEditorFacts(result)
			if err == nil {
				a.snapshot = current
			} else {
				a.add(d.Path, d.Text, 0, 0, "editor-analysis-failed", internalDiagnostic(err))
			}
		}
		for filename, text := range overlays {
			included := false
			for _, file := range a.files {
				if file.Path == filename {
					included = true
					break
				}
			}
			if !included {
				a.add(filename, text, 0, 0, sourceNotInProjectDiagnostic, "Source is outside the project's resolved source roots or reachable package closure")
			}
		}
	} else {
		parsed, err := frontend.AnalyzeSyntax(source.NewFile(filepath.Base(d.Path), d.Text), source.DefaultLimits())
		if err != nil {
			a.add(d.Path, d.Text, 0, 0, "editor-analysis-failed", internalDiagnostic(err))
			return a, nil
		}
		for _, diag := range parsed.Tree.Diagnostics {
			a.addSourceReport(d.Path, d.Text, diag.SourceReport())
		}
		a.repair = singleSyntaxRepair(d.Path, filepath.Base(d.Path), parsed.Tree.Diagnostics)
		a.files[sourceKey{0, filepath.Base(d.Path)}] = sourceView{Path: d.Path, Text: d.Text, Module: parsed.AST}
		a.sourceCharge, a.sourceCharged = int64(len(d.Text)), true
		if retained, err := options.admitSource(a.sourceCharge); err != nil {
			return nil, err
		} else if !retained {
			return analysisBudgetUnavailable(d, root, nil, options.sourceLimit), nil
		}
		if parsed.AST == nil {
			return a, nil
		}
		result, err := compiler.CheckContext(ctx, []semantic.File{{Path: filepath.Base(d.Path), Module: parsed.AST}})
		a.result = projectEditorFacts(result)
		if err == nil {
			a.standalone, a.standaloneValid = sha256.Sum256(d.Text), true
		}
		if err != nil {
			a.add(d.Path, d.Text, 0, 0, "editor-analysis-failed", internalDiagnostic(err))
		}
	}
	for _, diag := range a.result.Diagnostics {
		f, ok := a.file(diag.Primary)
		if !ok || f.Path == "" {
			continue
		}
		var related []diagnosticRelatedInfo
		if options.diagnosticRelatedInfo && (diag.Code == "E2105" || diag.Code == "E1101" || diag.Code == "E1110" || diag.Code == "E7102" || diag.Code == "E7103") {
			related = a.ownershipRelatedInfo(diag)
		}
		a.addSourceReport(f.Path, f.Text, diag.SourceReport(), related...)
	}
	type obligation struct {
		at   hir.Span
		name string
	}
	var evidence map[obligation][]diagnosticRelatedInfo
	if options.diagnosticRelatedInfo && len(a.result.Unsupported) > 0 {
		evidence = map[obligation][]diagnosticRelatedInfo{}
		for _, p := range a.result.ffiPaths {
			if p.Status == "verified" {
				continue
			}
			key := obligation{p.At, p.Name}
			for _, step := range p.Steps {
				if location, ok := a.sourceLocation(step.At); ok {
					evidence[key] = append(evidence[key], diagnosticRelatedInfo{Location: location, Message: fmt.Sprintf("FFI %s (%s): %s", p.Name, p.Status, step.Kind)})
				}
			}
		}
	}
	for _, u := range a.result.Unsupported {
		if f, ok := a.file(u.Span); ok && f.Path != "" {
			a.addSourceReport(f.Path, f.Text, u.SourceReport(), evidence[obligation{u.Span, u.FFIName}]...)
		}
	}
	for _, diags := range a.diagnostics {
		// An excluded overlay has its own diagnostic and contributes no
		// compiler facts to the shared project analysis.
		if slices.ContainsFunc(diags, func(diag lspDiagnostic) bool { return diag.Code != sourceNotInProjectDiagnostic }) {
			return a, nil
		}
	}
	a.clean = true
	return a, nil
}
func (a *analysis) file(span hir.Span) (sourceView, bool) {
	pkg, path := span.SourceFile()
	f, ok := a.files[sourceKey{pkg, path}]
	return f, ok
}
func (a *analysis) ownershipRelatedInfo(diag semantic.Diagnostic) []diagnosticRelatedInfo {
	var locations []diagnosticRelatedInfo
	for _, related := range diag.Related {
		var message string
		switch related.Role {
		case "declaration", "owner":
			message = "Owner declared here"
		case "execution-call":
			message = "Execution cost crosses this call"
		case "execution-drop":
			message = "Implicit cleanup contributes this cost"
		case "execution-indirect":
			message = "Indirect call has unknown cost"
		case "execution-origin":
			message = "Cost originates here"
		case "effect-declaration":
			message = "Required effects declared here"
		case "dependent":
			message = "Dependent resource acquired here"
		case "move":
			message = "Ownership transferred here"
		case "loan":
			message = "Borrow created here"
		case "last-use":
			// Flow uses the move span as a fallback for loans held by a loop or call.
			if related.Span == diag.Primary {
				continue
			}
			message = "Borrow last used here"
		default:
			continue
		}
		if location, ok := a.sourceLocation(related.Span); ok {
			locations = append(locations, diagnosticRelatedInfo{Location: location, Message: message})
		}
	}
	return locations
}

func (a *analysis) addSourceReport(filename string, text []byte, report diagnostic.SourceReport, related ...diagnosticRelatedInfo) {
	a.add(filename, text, report.Span.StartByte, report.Span.EndByte, report.Code, report.Message, related...)
}

func (a *analysis) add(filename string, text []byte, start, end int, code, message string, related ...diagnosticRelatedInfo) {
	if strings.TrimSpace(message) == "" {
		message = code
	}
	var location Range
	if start != 0 || end != 0 {
		location = a.sourceRange(filename, text, start, end)
	}
	a.diagnostics[filename] = append(a.diagnostics[filename], lspDiagnostic{
		Range: location, Severity: 1, Code: code, Source: "fairyc", Message: message,
		RelatedInformation: related,
	})
}
