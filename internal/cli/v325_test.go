package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/interfacereview"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/semantic"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestV325EditorCallerParity(t *testing.T) {
	compare := func(root, old, next, needle, path string) {
		t.Helper()
		cli := callerDiff(t, old, next, "incompatible")
		baseline, err := interfacereview.DecodeCallerEvidence([]byte(old))
		if err != nil {
			t.Fatal(err)
		}
		w, err := workspaceloader.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		ctx := semantic.WithOwnershipUses(context.Background())
		checked, err := workspacecompiler.CheckContext(ctx, w)
		if err != nil {
			t.Fatal(err)
		}
		reviews := interfacereview.ReviewCurrent(ctx, baseline, w, checked)
		for _, decision := range cli.Decisions {
			if decision.Path != path {
				continue
			}
			for span, v := range reviews {
				file, _ := w.DiagnosticLocalSource(span)
				if file == filepath.Join(root, "src", "main.fy") && span.StartByte == strings.Index(needle, "@@") && v == decision.Verdict {
					return
				}
			}
			t.Fatalf("missing current call %s for %+v in %v", path, decision, reviews)
		}
		t.Fatalf("missing CLI path %s in %+v", path, cli)
	}
	t.Run("result parent", func(t *testing.T) {
		root, dep := pathWorkspace(t)
		text := strings.NewReplacer("close(move a)", "", "close(move b)", "").Replace(pathClient)
		putBoundary(t, root, text)
		old := callerSnapshot(t, root)
		text = "\n\n" + text
		putBoundary(t, root, text)
		writeWorkspaceFile(t, dep, "src/api.fy", strings.Replace(pathFactory, "path(ok, a)", "path(ok, b)", 1))
		compare(root, old, callerSnapshot(t, dep), strings.Replace(text, "api.choose", "@@api.choose", 1), "result.ok")
	})
	t.Run("release", func(t *testing.T) {
		root := boundaryProject(t, "v3")
		putBoundary(t, root, handlePair)
		old := callerSnapshot(t, root)
		text := strings.NewReplacer("release(dispose)", "release(other)", "unsafe { dispose", "unsafe { other").Replace(handlePair)
		putBoundary(t, root, text)
		compare(root, old, callerSnapshot(t, root), strings.Replace(text, "unsafe { acquire", "unsafe { @@acquire", 1), "acquire.result.always")
	})
}

// Model an indirect MIR call at a previously verified direct call site.
func TestV325IndirectReview(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, handlePair)
	ctx := semantic.WithOwnershipUses(context.Background())
	baseline, err := interfacereview.CaptureCallers(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := workspacecompiler.CheckContext(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range checked.MIR.Functions {
		for i := range f.Blocks {
			term := &f.Blocks[i].Terminator
			if term.Kind != mir.TerminatorCall {
				continue
			}
			term.Kind = mir.TerminatorClosureCall
			if v := interfacereview.ReviewCurrent(ctx, baseline, w, checked)[term.Span]; v.Status != interfacereview.Manual {
				t.Fatal(v)
			}
			return
		}
	}
	t.Fatal("missing call")
}
