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
	if (len(args) != 1 && (len(args) != 3 || args[1] != "--check" || args[2] == "")) || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return invocationError(stderr, "ffi-wrap <module> [--check <header>]")
	}
	m, err := checkedFFIModule(ctx, root, args[0], nil)
	if err != nil {
		return packageFailure(stderr, err)
	}
	header, err := cbackend.OwnershipHeader(m)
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
	data, err := readFFIHeader(path, int64(len(header)))
	if err != nil {
		return packageFailure(stderr, err)
	}
	if string(data) != header {
		fmt.Fprintln(stderr, "fairyc: wrapper differs from checked ownership contracts")
		return ExitFormattingDifference
	}
	return ExitSuccess
}

func checkedFFIModule(ctx context.Context, root, name string, paths *[]semantic.FFIPath) (hir.Module, error) {
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return hir.Module{}, err
	}
	id, err := w.RootPackageID()
	if err != nil {
		return hir.Module{}, err
	}
	if paths != nil {
		ctx = semantic.WithFFIPaths(ctx)
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return hir.Module{}, err
	}
	if !checked.Verified {
		return hir.Module{}, fmt.Errorf("FFI review requires a verified workspace, run fairyc check")
	}
	for _, m := range checked.Semantic.HIR.Modules {
		if m.Package != id || m.Path != name {
			continue
		}
		if paths != nil {
			for _, path := range checked.Semantic.FFIPaths {
				if path.Package == id && path.Module == name {
					*paths = append(*paths, path)
				}
			}
		}
		return m, nil
	}
	return hir.Module{}, fmt.Errorf("root module %q unavailable", name)
}

func runFFICheck(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	strict := len(args) == 5 && args[4] == "--strict"
	var paths *[]semantic.FFIPath
	probeFor := cbackend.FFIProbe
	if (len(args) == 4 || strict) && args[3] == "--ownership-report" {
		args = args[:3]
		paths = new([]semantic.FFIPath)
		probeFor = cbackend.FFISignatureProbe
	}
	if len(args) != 3 || args[1] != "--header" || args[0] == "" || args[2] == "" || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[2], "-") {
		return invocationError(stderr, "ffi-check <module> --header <header>")
	}
	module, err := checkedFFIModule(ctx, root, args[0], paths)
	if err != nil {
		return packageFailure(stderr, err)
	}
	probe, err := probeFor(module)
	if err != nil {
		return packageFailure(stderr, err)
	}
	path, err := filepath.Abs(ownershipPath(root, args[2]))
	if err != nil {
		return packageFailure(stderr, err)
	}
	const limit = 4 << 20
	data, err := readFFIHeader(path, limit)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if len(data) > limit {
		return packageFailure(stderr, fmt.Errorf("FFI header exceeds 4 MiB"))
	}
	if err := cdriver.CheckFFIHeader(ctx, data, filepath.Dir(path), probe); err != nil {
		return buildFailure(stderr, err)
	}
	if paths != nil {
		report, complete := ffiOwnershipReport(module, *paths)
		if _, err := io.WriteString(out, report); err != nil {
			return outputError(stderr)
		}
		if strict && !complete {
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
func readFFIHeader(path string, limit int64) ([]byte, error) {
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	file, err := durablefile.OpenRegular(dir, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit+1))
}

func ffiOwnershipReport(m hir.Module, paths []semantic.FFIPath) (string, bool) {
	var b strings.Builder
	complete := true
	fmt.Fprintf(&b, "signatures matched: %s (%d declarations)\n", m.Path, len(m.ForeignFunctions))
	for _, fn := range m.ForeignFunctions {
		fmt.Fprintf(&b, "contract %s", fn.LinkName)
		switch fn.Ownership {
		case "unchecked":
			complete = false
			fmt.Fprintf(&b, " @ffi_unchecked %s@%d", fn.Span.Source, fn.Span.StartByte)
		case "":
			b.WriteString(" scalar")
		default:
			for i, slot := range strings.Split(fn.Ownership, ",") {
				if slot == "" {
					continue
				}
				name := "Result"
				if i < len(fn.Parameters) {
					name = fn.Parameters[i].Name
				}
				fmt.Fprintf(&b, " @ffi_%s(%s)", slot, name)
			}
		}
		b.WriteByte('\n')
	}
	for _, p := range paths {
		fmt.Fprintf(&b, "%s %s %s %s@%d\n", p.Kind, p.Name, p.Status, p.At.Source, p.At.StartByte)
		complete = complete && p.Status == "verified"
	}
	for _, fn := range m.Functions {
		if strings.HasPrefix(fn.BorrowOrigin, "DependsOn(") {
			fmt.Fprintf(&b, "dependency %s %s child-before-parent\n", fn.Name, fn.BorrowOrigin)
		}
	}
	b.WriteString("Scope: source paths in this module for non-null owned handles. Success means status zero.\nAssumptions: C honors the declared contracts. External behavior, raw aliases and retention lifetimes are unverified.\n")
	return b.String(), complete
}
