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
	root      string
	templates map[string]templateContract
	items     map[string]moduleinterface.Item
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
	return captureOwnership(ctx, root, false)
}

func CaptureTemplateOwnership(ctx context.Context, root string) (OwnershipSnapshot, error) {
	return captureOwnership(ctx, root, true)
}

func captureOwnership(ctx context.Context, root string, templates bool) (OwnershipSnapshot, error) {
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
	generated := map[string]bool{}
	if templates {
		result.templates = map[string]templateContract{}
		for _, o := range checked.GenericProvenance.Specializations() {
			generated[o.GeneratedName] = true
		}
	}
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
					if !templates {
						return result, fmt.Errorf("public template %s outside ordinary ownership review", fn.Name)
					}
					key := uid + "::" + f.Module.Path + "::" + fn.Name
					if _, ok := result.templates[key]; ok {
						return result, fmt.Errorf("ambiguous public template %s", key)
					}
					contract, e := projectTemplate(fn)
					if e != nil {
						return result, fmt.Errorf("%s: %w", key, e)
					}
					result.templates[key] = contract
				}
			}
		}
		d, err := moduleinterface.Extract(checked.Semantic.HIR, pkg.ID, coords)
		if err != nil {
			return result, err
		}
		for _, m := range d.Modules {
			for _, item := range m.Items {
				if generated[item.Name] {
					continue
				}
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
	for _, key := range unionKeys(before.templates, after.templates) {
		a, b := before.templates[key], after.templates[key]
		if a.signature != b.signature {
			changes = append(changes, OwnershipChange{key, "template-signature", a.signature, b.signature})
		}
		if a.origin != b.origin {
			changes = append(changes, OwnershipChange{key, "template-borrow-origin", a.origin, b.origin})
		}
	}
	return changes, nil
}
