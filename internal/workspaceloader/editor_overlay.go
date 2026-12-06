package workspaceloader

import (
	"context"
	"fmt"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"path/filepath"
	"strings"
)

// LoadEditorOverlays applies immutable unsaved .fy contents to the ordinary local
// loader. Manifests, SDK ownership, graph resolution and disk contents remain unchanged.
func LoadEditorOverlays(root string, overlays map[string][]byte) (Workspace, error) {
	return LoadEditorOverlaysContext(context.Background(), root, overlays)
}

func LoadEditorOverlaysContext(ctx context.Context, root string, overlays map[string][]byte) (Workspace, error) {
	return loadEditorOverlays(ctx, root, overlays, nil, nil)
}

// LoadEditorSyntaxContext rebuilds the workspace from current inputs and can
// reuse checked syntax trees for files with identical paths and bytes.
func LoadEditorSyntaxContext(ctx context.Context, root string, overlays map[string][]byte, previous *EditorSyntaxSnapshot) (Workspace, *EditorSyntaxSnapshot, error) {
	return LoadEditorSyntaxWithSDKPin(ctx, root, overlays, previous, nil)
}

// LoadEditorSyntaxWithSDKPin validates the selected SDK independently of local
// source digests, which may differ from the lock during an editor session.
func LoadEditorSyntaxWithSDKPin(ctx context.Context, root string, overlays map[string][]byte, previous *EditorSyntaxSnapshot, readPin func() (*sdkstdlib.Pin, error)) (Workspace, *EditorSyntaxSnapshot, error) {
	reuse := &editorSyntaxReuse{previous: previous, next: EditorSyntaxSnapshot{trees: make(map[editorSyntaxKey]editorSyntaxEntry)}}
	workspace, err := loadEditorOverlays(ctx, root, overlays, reuse, readPin)
	if err != nil {
		return Workspace{}, nil, err
	}
	return workspace, &reuse.next, nil
}

func loadEditorOverlays(ctx context.Context, root string, overlays map[string][]byte, reuse *editorSyntaxReuse, readPin func() (*sdkstdlib.Pin, error)) (Workspace, error) {
	if err := ctx.Err(); err != nil {
		return Workspace{}, err
	}
	canonical, err := resolveRoot(root)
	if err != nil {
		return Workspace{}, err
	}
	if len(overlays) > MaxSourceFiles {
		return Workspace{}, fmt.Errorf("too many editor overlays")
	}
	normalized := make(map[string][]byte, len(overlays))
	total := 0
	for filename, data := range overlays {
		absolute, err := filepath.Abs(filename)
		if err != nil {
			return Workspace{}, err
		}
		relative, err := filepath.Rel(canonical, absolute)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) || filepath.Ext(absolute) != ".fy" {
			return Workspace{}, fmt.Errorf("editor overlay escapes workspace or is not Fairy source")
		}
		if len(data) > source.DefaultLimits().MaxBytes || total > MaxSourceBytes-len(data) {
			return Workspace{}, fmt.Errorf("editor overlay byte limit")
		}
		total += len(data)
		// The loader copies source bytes when publishing a workspace, syntax,
		// or diagnostic. Keep the immutable input borrowed until then.
		normalized[absolute] = data
	}
	return loadWorkspaceInputs(ctx, canonical, false, normalized, reuse, readPin)
}
