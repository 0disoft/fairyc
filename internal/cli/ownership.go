package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interfacereview"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func ownershipPath(root, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(root, name)
}

func runOwnershipDiff(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "--callers" {
		return runCallerReview(ctx, args[1:], root, out, stderr)
	}
	if len(args) > 0 && args[0] == "--contracts" {
		return runBoundaryReview(ctx, args[1:], root, out, stderr)
	}
	if len(args) >= 3 && args[2] == "--ffi" {
		const usage = "ownership-diff <baseline> <candidate> --ffi [--module <module> --header <relative-header>] --json"
		module, header := "", ""
		if len(args) == 8 && args[3] == "--module" && args[5] == "--header" {
			module, header = args[4], args[6]
			if module == "" || strings.HasPrefix(module, "-") || strings.HasPrefix(header, "-") || !filepath.IsLocal(header) {
				return invocationError(stderr, usage)
			}
		} else if len(args) != 4 {
			return invocationError(stderr, usage)
		}
		if args[len(args)-1] != "--json" {
			return invocationError(stderr, usage)
		}
		if args[0] == "" || args[1] == "" || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
			return invocationError(stderr, usage)
		}
		return runFFIDiff(ctx, ownershipPath(root, args[0]), ownershipPath(root, args[1]), module, header, out, stderr)
	}
	capture := interfacereview.CaptureOwnership
	schema := "fairyc.ownership-diff/v1"
	if len(args) > 0 && args[0] == "--templates" {
		capture = interfacereview.CaptureTemplateOwnership
		schema = "fairyc.ownership-diff/v2"
		args = args[1:]
	}
	if len(args) != 2 || args[0] == "" || args[1] == "" || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return invocationError(stderr, "ownership-diff requires two workspace directories")
	}
	before, err := capture(ctx, ownershipPath(root, args[0]))
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("baseline: %w", err))
	}
	after, err := capture(ctx, ownershipPath(root, args[1]))
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("candidate: %w", err))
	}
	changes, err := interfacereview.CompareOwnership(before, after)
	if err != nil {
		return packageFailure(stderr, err)
	}
	report := struct {
		Schema  string                            `json:"schema"`
		Changes []interfacereview.OwnershipChange `json:"changes"`
	}{schema, changes}
	if json.NewEncoder(out).Encode(report) != nil {
		return outputError(stderr)
	}
	if len(changes) > 0 {
		return 1
	}
	return ExitSuccess
}

func runFFIWrap(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	results := len(args) > 1 && args[1] == "--results"
	review := ""
	if results {
		args = append([]string{args[0]}, args[2:]...)
		if len(args) >= 3 && args[1] == "--review" && args[2] != "" {
			review = args[2]
			args = append([]string{args[0]}, args[3:]...)
		}
	}
	if (len(args) != 1 && (len(args) != 3 || args[1] != "--check" || args[2] == "")) || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return invocationError(stderr, "ffi-wrap <module> [--check <header>]")
	}
	var m hir.Module
	var err error
	if review != "" {
		m.Boundary, err = readBoundaryReview(root, review, args[0])
	} else {
		m, err = checkedFFIModule(ctx, root, args[0], nil)
	}
	if err != nil {
		return packageFailure(stderr, err)
	}
	var header string
	if results {
		header, err = cbackend.HandleResultHeader(m.Boundary)
	} else {
		header, err = cbackend.OwnershipHeader(m)
	}
	if err != nil {
		return packageFailure(stderr, err)
	}
	if len(args) == 1 {
		if _, err := io.WriteString(out, header); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	path := ownershipPath(root, args[2])
	data, err := readFFIHeader(filepath.Dir(path), filepath.Base(path), int64(len(header)))
	if err != nil {
		return packageFailure(stderr, err)
	}
	if string(data) != header {
		fmt.Fprintln(stderr, "fairyc: wrapper differs from checked ownership contracts")
		return ExitFormattingDifference
	}
	return ExitSuccess
}

func checkedFFIModule(ctx context.Context, root, name string, review *ownershipReview) (hir.Module, error) {
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return hir.Module{}, err
	}
	id, err := w.RootPackageID()
	if err != nil {
		return hir.Module{}, err
	}
	if review != nil {
		ctx = semantic.WithOwnershipUses(semantic.WithFFIPaths(ctx))
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return hir.Module{}, err
	}
	if review != nil {
		for _, path := range checked.Semantic.FFIPaths {
			if path.Package == id && path.Module == name {
				review.addPath(path)
			}
		}
		if !checked.Verified && len(review.Paths) > 0 {
			review.SourceVerified = false
			review.Status = "partial"
			return hir.Module{}, nil
		}
	}
	if !checked.Verified {
		return hir.Module{}, fmt.Errorf("FFI review requires a verified workspace, run fairyc check")
	}
	for _, m := range checked.Semantic.HIR.Modules {
		if m.Package != id || m.Path != name {
			continue
		}
		if review != nil {
			review.addModule(m)
			review.addExits(checked.MIR, checked.Semantic.OwnershipUses, func(f *mir.Function) bool {
				pkg, file := f.Span.SourceFile()
				return pkg == id && file == m.SourcePath
			}, nil)
		}
		return m, nil
	}
	return hir.Module{}, fmt.Errorf("root module %q unavailable", name)
}

func runFFICheck(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	asJSON := (len(args) == 5 || len(args) == 6 && args[4] == "--strict") && args[3] == "--ownership-report" && args[len(args)-1] == "--json"
	if asJSON {
		args = args[:len(args)-1]
	}
	strict := len(args) == 5 && args[4] == "--strict"
	var review *ownershipReview
	probeFor := cbackend.FFIProbe
	if (len(args) == 4 || strict) && args[3] == "--ownership-report" {
		args = args[:3]
		r := newReview(args[0], true)
		review = &r
		probeFor = cbackend.FFISignatureProbe
	}
	if len(args) != 3 || args[1] != "--header" || args[0] == "" || args[2] == "" || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[2], "-") {
		return invocationError(stderr, "ffi-check <module> --header <header>")
	}
	module, err := checkedFFIModule(ctx, root, args[0], review)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if review != nil && !review.SourceVerified {
		if asJSON {
			return review.write(out, stderr)
		}
		return packageFailure(stderr, fmt.Errorf("FFI review requires a verified workspace, run fairyc check"))
	}
	probe, err := probeFor(module)
	if err != nil {
		return packageFailure(stderr, err)
	}
	// Standalone ffi-check accepts an explicitly selected external header.
	path := ownershipPath(root, args[2])
	if code := checkFFIHeader(ctx, filepath.Dir(path), filepath.Base(path), probe, stderr); code != ExitSuccess {
		return code
	}
	if review != nil {
		review.Header = "matched"
		if asJSON {
			if code := review.write(out, stderr); code != ExitSuccess {
				return code
			}
		} else {
			report := review.text()
			if _, err := io.WriteString(out, report); err != nil {
				return outputError(stderr)
			}
		}
		if strict && review.Status != "verified" {
			return packageFailure(stderr, fmt.Errorf("FFI ownership review incomplete"))
		}
		return ExitSuccess
	}
	if _, err := fmt.Fprintf(out, "ffi-check ok: %s (%d declarations)\n", module.Path, len(module.ForeignFunctions)); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

// The extra byte allows ffi-wrap to report drift and ffi-check to reject
// oversized input without loading the rest of the file.
func readFFIHeader(root, name string, limit int64) ([]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	file, err := durablefile.OpenRegular(dir, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit+1))
}

func (r ownershipReview) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "signatures matched: %s (%d declarations)\n", r.Module, len(r.Contracts))
	for _, fn := range r.Contracts {
		fmt.Fprintf(&b, "contract %s", fn.Name)
		switch fn.Ownership {
		case "unchecked":
			fmt.Fprintf(&b, " @ffi_unchecked %s@%d", fn.source, fn.At.Start)
		case "scalar":
			b.WriteString(" scalar")
		default:
			for i, slot := range strings.Split(fn.Ownership, ",") {
				if slot == "" {
					continue
				}
				name := "Result"
				if i < len(fn.parameters) {
					name = fn.parameters[i].Name
				}
				fmt.Fprintf(&b, " @ffi_%s(%s)", slot, name)
			}
		}
		b.WriteByte('\n')
	}
	for _, p := range r.Paths {
		fmt.Fprintf(&b, "%s %s %s %s@%d\n", p.Kind, p.Name, p.Status, p.At.File, p.At.Start)
	}
	for _, dep := range r.Dependencies {
		fmt.Fprintf(&b, "dependency %s %s child-before-parent\n", dep.Name, dep.Ownership)
	}
	b.WriteString(r.exitText())
	b.WriteString("Scope: source paths in this module for non-null owned handles. Success means status zero.\nAssumptions: C honors the declared contracts. External behavior, raw aliases and retention lifetimes are unverified.\n")
	return b.String()
}

func checkFFIHeader(ctx context.Context, root, header, probe string, stderr io.Writer) int {
	// Resolve the entire relative path under the caller's root. For a diff,
	// this is the workspace, even when the header is in a subdirectory.
	root, err := filepath.Abs(root)
	if err != nil {
		return packageFailure(stderr, err)
	}
	const limit = 4 << 20
	header = filepath.Clean(header)
	data, err := readFFIHeader(root, header, limit)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if len(data) > limit {
		return packageFailure(stderr, fmt.Errorf("FFI header exceeds 4 MiB"))
	}
	if err := cdriver.CheckFFIHeader(ctx, data, filepath.Join(root, filepath.Dir(header)), probe); err != nil {
		return buildFailure(stderr, err)
	}
	return ExitSuccess
}
