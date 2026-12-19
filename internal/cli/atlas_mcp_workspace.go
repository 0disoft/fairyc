package cli

import (
	"context"
	"io"

	"github.com/0disoft/fairyc/internal/atlasmap"
	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

// atlasImpactSession belongs to one sequential MCP session, with a fixed root
// and running compiler image. It retains no process-global or persisted cache.
type atlasImpactSession struct {
	root     string
	prepared *preparedAtlasImpact
	files    *workspaceloader.FileSnapshot
}

func (session *atlasImpactSession) document(o impactOptions, stderr io.Writer) ([]byte, int) {
	current := false
	if session.prepared != nil && session.files != nil {
		matches, err := session.files.Matches(context.Background(), nil)
		current = err == nil && matches
	}
	if !current {
		// Retain one generation for comparison only after a fresh locked load.
		var image buildidentity.Identity
		reuse := &atlasmap.CallReuse{}
		if session.prepared != nil && session.prepared.reuse != nil {
			reuse = session.prepared.reuse
			image = session.prepared.workspace.compilerBuild
		}
		session.prepared, session.files = nil, nil
		workspace, code := prepareAtlasWithImage(session.root, true, stderr, atlasmap.LogicalSchemaV3, nil, image)
		if code != ExitSuccess {
			return nil, code
		}
		session.prepared = &preparedAtlasImpact{workspace: workspace, reuse: reuse}
		session.files = workspaceloader.NewLockedFileSnapshot(workspace.workspace, workspace.verifiedLock)
	}
	return session.prepared.document(o, stderr)
}
