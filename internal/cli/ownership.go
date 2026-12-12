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
	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/interfacereview"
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
	if len(args) != 2 || args[0] == "" || args[1] == "" || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return invocationError(stderr, "ownership-diff requires two workspace directories")
	}
	before, err := interfacereview.CaptureOwnership(ctx, ownershipPath(root, args[0]))
	if err != nil {
		return packageFailure(stderr, fmt.Errorf("baseline: %w", err))
	}
	after, err := interfacereview.CaptureOwnership(ctx, ownershipPath(root, args[1]))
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
	}{"fairyc.ownership-diff/v1", changes}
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
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return packageFailure(stderr, err)
	}
	id, err := w.RootPackageID()
	if err != nil {
		return packageFailure(stderr, err)
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if !checked.Verified {
		return packageFailure(stderr, fmt.Errorf("wrapper requires a verified workspace, run fairyc check"))
	}
	for _, m := range checked.Semantic.HIR.Modules {
		if m.Package != id || m.Path != args[0] {
			continue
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
		dir, err := os.OpenRoot(filepath.Dir(path))
		if err != nil {
			return packageFailure(stderr, err)
		}
		defer dir.Close()
		f, err := durablefile.OpenRegular(dir, filepath.Base(path))
		if err != nil {
			return packageFailure(stderr, err)
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, int64(len(header))+1))
		if err != nil {
			return packageFailure(stderr, err)
		}
		if string(data) != header {
			fmt.Fprintln(stderr, "fairyc: wrapper differs from checked ownership contracts")
			return ExitFormattingDifference
		}
		return ExitSuccess
	}
	return packageFailure(stderr, fmt.Errorf("root module %q unavailable", args[0]))
}
