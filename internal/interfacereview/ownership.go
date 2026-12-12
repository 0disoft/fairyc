package interfacereview

import (
	"context"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type OwnershipSnapshot struct {
	root  string
	items map[string]moduleinterface.Item
}

type OwnershipChange struct {
	Symbol string `json:"symbol"`
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// CaptureOwnership projects every reachable local package in one checked
// workspace. Reject incomplete coverage instead of reporting false removals.
func CaptureOwnership(ctx context.Context, root string) (OwnershipSnapshot, error) {
	var result OwnershipSnapshot
	w, err := workspaceloader.LoadContext(ctx, root)
	if err != nil {
		return result, err
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		return result, err
	}
	if !checked.Verified {
		return result, fmt.Errorf("ownership review requires a verified workspace, run fairyc check")
	}
	coords, err := w.PackageCoordinates()
	if err != nil {
		return result, err
	}
	packages, err := w.SemanticPackages()
	if err != nil {
		return result, err
	}
	rootID, err := w.RootPackageID()
	if err != nil {
		return result, err
	}
	result.items = map[string]moduleinterface.Item{}
	for _, pkg := range packages {
		if pkg.SourceKind != workspaceloader.SourceKindLocal {
			continue
		}
		uid := pkg.PackageUID
		if len(pkg.Features) > 0 {
			uid += "[" + strings.Join(pkg.Features, ",") + "]"
		}
		if pkg.ID == rootID {
			result.root = uid
		}
		loaded, ok := w.Package(pkg.Path)
		if !ok {
			return result, fmt.Errorf("missing package %s", uid)
		}
		for _, f := range loaded.Sources {
			for _, fn := range f.Module.Functions {
				if fn.Public && len(fn.TypeParameters) > 0 {
					return result, fmt.Errorf("public template %s outside ordinary ownership review", fn.Name)
				}
			}
		}
		d, err := moduleinterface.Extract(checked.Semantic.HIR, pkg.ID, coords)
		if err != nil {
			return result, err
		}
		for _, m := range d.Modules {
			for _, item := range m.Items {
				if item.Kind != "function" && item.Kind != "foreign-function" {
					continue
				}
				key := uid + "::" + m.Path + "::" + item.Name
				if _, ok := result.items[key]; ok {
					return result, fmt.Errorf("ambiguous public symbol %s", key)
				}
				result.items[key] = item
			}
		}
	}
	return result, nil
}

func CompareOwnership(before, after OwnershipSnapshot) ([]OwnershipChange, error) {
	if before.root == "" || before.root != after.root {
		return nil, fmt.Errorf("different root package identities")
	}
	changes := []OwnershipChange{}
	for _, key := range unionKeys(before.items, after.items) {
		a, b := before.items[key], after.items[key]
		for _, field := range changedFields(a, b) {
			switch field {
			case "ffi-ownership":
				changes = append(changes, OwnershipChange{key, field, a.Ownership, b.Ownership})
			case "borrow-origin":
				changes = append(changes, OwnershipChange{key, field, a.BorrowOrigin, b.BorrowOrigin})
			}
		}
	}
	return changes, nil
}
