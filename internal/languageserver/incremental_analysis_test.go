package languageserver

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestWorkspaceBodyEditReusesIndependentEditorFacts(t *testing.T) {
	for _, tc := range []struct {
		name, replacement, extra, diagnostic string
		reuse                                bool
	}{
		{"body", "return support::value() + 1;", "", "", true},
		{"consumer", "return support::value() + 1;", "import main as app; fn i32 call() { return app::work(); }", "", false},
		{"bad-body", "return missing;", "", "E0101", false},
		{"signature", "return support::value(); } pub fn i32 extra() { return 1;", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			path := filepath.Join(root, "src", "main.fy")
			source := "module main; import support as support; pub fn i32 work() { return support::value(); }"
			writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.incremental", "incremental", "src", ""))
			writeProjectRootFile(t, path, source)
			writeProjectRootFile(t, filepath.Join(root, "src", "support.fy"), "module support; pub fn i32 value() { return 42; }")
			writeProjectRootFile(t, filepath.Join(root, "src", "other.fy"),
				"module other; "+tc.extra+" struct Data { i32 value; } fn i32 local() { let Data x = Data{.value = 1}; return x.value; }")
			doc := &document{URI: fileURI(path), Path: path, Text: []byte(source), Version: 1}
			docs := map[string]*document{doc.URI: doc}
			options := analysisOptions{sourceLimit: 8 << 20}
			previous, err := analyzeDocument(ctx, doc, root, docs, options)
			if err != nil {
				t.Fatal(err)
			}
			if !previous.clean {
				t.Fatalf("initial analysis = %+v, %v", previous.diagnostics, err)
			}
			doc.Text = []byte(strings.Replace(source, "return support::value();", tc.replacement, 1))
			doc.Version++
			full, err := analyzeDocument(ctx, doc, root, docs, options)
			if err != nil {
				t.Fatal(err)
			}
			overlays := map[string][]byte{path: doc.Text}
			workspace, _, err := workspaceloader.LoadEditorSyntaxContext(ctx, root, overlays, nil)
			if err != nil {
				t.Fatal(err)
			}
			prepared, _, err := workspacecompiler.PrepareForEditor(workspace)
			if err != nil {
				t.Fatal(err)
			}
			if _, reused := full.checkEditedModule(ctx, prepared, full.snapshot, previous); reused != tc.reuse {
				t.Fatalf("module reuse = %t, want %t; old/new diagnostics = %v, %v", reused, tc.reuse, previous.diagnostics, full.diagnostics)
			}
			doc.View = previous
			got, err := analyzeDocument(ctx, doc, root, docs, options)
			if err != nil {
				t.Fatal(err)
			}
			if got.clean != full.clean || !reflect.DeepEqual(got.result, full.result) || !reflect.DeepEqual(got.files, full.files) ||
				!reflect.DeepEqual(got.diagnostics, full.diagnostics) {
				t.Fatalf("edited analysis differs from whole-workspace analysis (clean %t/%t, facts equal %t, diagnostics %v/%v)",
					got.clean, full.clean, reflect.DeepEqual(got.result, full.result), got.diagnostics, full.diagnostics)
			}
			if tc.diagnostic != "" && (len(got.diagnostics[path]) == 0 || got.diagnostics[path][0].Code != tc.diagnostic) {
				t.Fatalf("edit diagnostics = %v, want %s", got.diagnostics[path], tc.diagnostic)
			}
		})
	}
}
