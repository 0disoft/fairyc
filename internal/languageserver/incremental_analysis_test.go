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
		{"private-function", "return support::value(); } fn i32 extra() { return 1;", "import main as app; fn i32 call() { return app::work(); }", "", true},
		{"private-type", "return support::value(); } struct Internal { i32 member;", "import main as app; fn i32 call() { return app::work(); }", "", true},
		{"storage", "return support::value() + 1;", "", "", true},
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
			if tc.name == "storage" {
				source = "module main; import support as support; import std::vec as vec; pub fn i32 work() { var vec::Vec<i64> values = vec::empty<i64>(); return support::value(); }"
			}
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
			if _, reused := full.checkEditedModules(ctx, prepared, full.snapshot, previous); reused != tc.reuse {
				t.Fatalf("module reuse = %t, want %t; old/new diagnostics = %v, %v", reused, tc.reuse, previous.diagnostics, full.diagnostics)
			}
			doc.View = previous
			got, err := analyzeDocument(ctx, doc, root, docs, options)
			if err != nil {
				t.Fatal(err)
			}
			if (got.moduleGraph != nil) != tc.reuse || (tc.name == "signature" && got.moduleFallback != "declaration_changed") {
				t.Fatalf("unexpected editor fallback %q", got.moduleFallback)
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

func TestWorkspaceMultipleBodyEditsMatchFullEditorCheck(t *testing.T) {
	const base = "module b; import support as support; fn i32 local() { return 1; } pub fn i32 value() { return support::value() + local(); }"
	const helper = "module helper; fn i32 local() { return 2; }"
	const generic = "module helper; pub fn T identity<T>(T value) { return value; }"
	for _, tc := range []struct {
		name, initialHelper, nextBase, nextHelper, diagnostic string
		reuse, unsynchronized                                 bool
	}{
		{
			name: "both bodies and two packages", initialHelper: helper,
			nextBase:   strings.NewReplacer("return 1;", "let i32 x = 10; return x;", " + local()", " + local() + 42").Replace(base),
			nextHelper: strings.Replace(helper, "return 2;", "return 507;", 1), reuse: true,
		},
		{
			name: "public type changed", initialHelper: helper,
			nextBase:   strings.Replace(base, "pub fn i32 value() { return support::value() + local(); }", "pub fn bool value() { return true; }", 1),
			nextHelper: strings.Replace(helper, "return 2;", "return 3;", 1), diagnostic: "E1009",
		},
		{
			name: "public effect changed", initialHelper: helper,
			nextBase:   strings.Replace(base, "pub fn", "@effects(console) pub fn", 1),
			nextHelper: strings.Replace(helper, "return 2;", "return 3;", 1), diagnostic: "E7102",
		},
		{
			name: "generic body changed", initialHelper: generic,
			nextBase:   strings.Replace(base, "return 1;", "return 4;", 1),
			nextHelper: strings.Replace(generic, "return value;", "let T copy = value; return copy;", 1), reuse: true,
		},
		{
			name: "semantic errors in both files", initialHelper: helper,
			nextBase:   strings.Replace(base, "return 1;", "let i32 x = missing; return absent;", 1),
			nextHelper: strings.Replace(helper, "return 2;", "return unknown;", 1), diagnostic: "E0101",
		},
		{
			name: "one overlay needs resynchronization", initialHelper: helper, unsynchronized: true,
			nextBase:   strings.Replace(base, "return 1;", "return 4;", 1),
			nextHelper: strings.Replace(helper, "return 2;", "return 3;", 1), diagnostic: "editor-document-unsynchronized",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, app, library := siblingWorkspaceFixture(t)
			main := &document{Path: filepath.Join(root, "src", "main.fy"), Version: 1, Text: []byte("module main; import a as a; fn i32 main() { return a::value(); }")}
			provider := &document{Path: filepath.Join(library, "src", "b.fy"), Version: 1, Text: []byte(base)}
			helper := &document{Path: filepath.Join(app, "src", "helper.fy"), Version: 1, Text: []byte(tc.initialHelper)}
			support := filepath.Join(library, "src", "support.fy")
			peer := filepath.Join(library, "src", "peer.fy")
			writeProjectRootFile(t, provider.Path, base)
			writeProjectRootFile(t, helper.Path, tc.initialHelper)
			writeProjectRootFile(t, support, "module support; pub fn i32 value() { return 41; }")
			writeProjectRootFile(t, peer, "module peer; import support as support; fn i32 local() { return support::value(); }")
			docs := make(map[string]*document)
			for _, doc := range []*document{main, provider, helper} {
				doc.URI = fileURI(doc.Path)
				docs[doc.URI] = doc
			}
			ctx := context.Background()
			options := analysisOptions{sourceLimit: 8 << 20, diagnosticRelatedInfo: true}
			check := func() *analysis {
				t.Helper()
				view, err := analyzeDocument(ctx, main, root, docs, options)
				if err != nil {
					t.Fatal(err)
				}
				return view
			}
			previous := check()
			if !previous.clean {
				t.Fatalf("initial diagnostics = %v", previous.diagnostics)
			}
			provider.Text, helper.Text = []byte(tc.nextBase), []byte(tc.nextHelper)
			provider.Version++
			helper.Version++
			helper.needsFullText = tc.unsynchronized
			main.LastClean = previous // Preserve the same syntax cache for the full check.
			full := check()
			main.View = previous
			got := check()
			if got.clean != full.clean || got.unsynchronized != full.unsynchronized ||
				!reflect.DeepEqual(got.result, full.result) || !reflect.DeepEqual(got.files, full.files) ||
				!reflect.DeepEqual(got.diagnostics, full.diagnostics) {
				t.Fatalf("incremental and full checks differ (clean %t/%t, facts equal %t, diagnostics %v/%v)",
					got.clean, full.clean, reflect.DeepEqual(got.result, full.result), got.diagnostics, full.diagnostics)
			}
			if got.clean != (tc.diagnostic == "") || got.unsynchronized != tc.unsynchronized {
				t.Fatalf("clean = %t, unsynchronized = %t, diagnostics = %v", got.clean, got.unsynchronized, got.diagnostics)
			}
			if tc.diagnostic != "" {
				matching := 0
				for _, diagnostics := range got.diagnostics {
					for _, diagnostic := range diagnostics {
						if diagnostic.Code == tc.diagnostic {
							matching++
						}
					}
				}
				if matching == 0 || (tc.diagnostic == "E0101" && matching < 3) {
					t.Fatalf("diagnostics = %v, want %s", got.diagnostics, tc.diagnostic)
				}
			}
			for key, file := range got.files {
				// The app and root importer need fresh facts. The support module
				// and its unrelated importer can both retain their checked ASTs.
				wantReused := tc.reuse && (file.Path == support || file.Path == peer)
				if reused := file.Module == previous.files[key].Module; reused != wantReused {
					t.Errorf("reused AST for %s = %t, want %t", file.Path, reused, wantReused)
				}
			}
			if tc.reuse {
				appText := []byte("module a; import b as b; pub fn i32 value() { return b::value(); }")
				consumer := &document{Path: filepath.Join(app, "src", "a.fy"), Text: appText, View: got}
				server := &server{}
				definitions := server.definition(consumer, strings.Index(string(appText), "b::value()")+3)
				declarationName := strings.Index(tc.nextBase, "pub fn i32 value()") + len("pub fn i32 ")
				declarationStart := bytePosition(provider.Text, declarationName)
				if len(definitions) != 1 || definitions[0].URI != provider.URI || definitions[0].Range.Start != declarationStart {
					t.Fatalf("imported definition = %v, want %s at %v", definitions, provider.URI, declarationStart)
				}
			}
		})
	}
}

func TestWorkspaceGenericEditGraphReuse(t *testing.T) {
	root := t.TempDir()
	writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.generic", "generic", "src", ""))
	docs := map[string]*document{}
	open := func(name, text string) *document {
		path := filepath.Join(root, "src", name+".fy")
		writeProjectRootFile(t, path, text)
		d := &document{URI: fileURI(path), Path: path, Text: []byte(text), Version: 1}
		docs[d.URI] = d
		return d
	}
	const template = "module helper; pub fn T identity<T>(T value) { return value; }"
	const caller = "module main; import helper as h; fn i32 main() { return h::identity<i32>(42); }"
	helper := open("helper", template)
	main := open("main", caller)
	open("peer", "module peer; import helper as h; fn bool other() { return h::identity<bool>(true); }")
	other := open("other", "module other; fn i32 other() { return 0; }")
	check := func(previous *analysis) *analysis {
		t.Helper()
		main.View = previous
		view, err := analyzeDocument(context.Background(), main, root, docs, analysisOptions{sourceLimit: 8 << 20})
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	previous := check(nil)
	if !previous.clean || !previous.result.RequiresGenericProvenance {
		t.Fatalf("initial generic analysis: %v", previous.diagnostics)
	}
	for i, edit := range []struct {
		doc          *document
		text         string
		reuse, clean bool
	}{
		{helper, strings.Replace(template, "return value;", "let T x = value; return x;", 1), true, true},
		{main, strings.Replace(caller, "h::identity<i32>(42)", "42", 1), true, true},
		{main, caller, true, true},
		{helper, strings.ReplaceAll(template, "T", "U"), false, true},
		{helper, template, false, true},
		{main, strings.NewReplacer("as h;", "as lib;", "h::", "lib::").Replace(caller), false, true},
		{helper, strings.Replace(template, "return value;", "return absent;", 1), false, false},
	} {
		edit.doc.Text = []byte(edit.text)
		edit.doc.Version++
		full, got := check(nil), check(previous)
		if got.clean != edit.clean || got.clean != full.clean || !reflect.DeepEqual(got.result, full.result) ||
			!reflect.DeepEqual(got.files, full.files) || !reflect.DeepEqual(got.diagnostics, full.diagnostics) {
			t.Fatalf("edit %d differs from expected full check: %v / %v, facts equal %t", i, got.diagnostics, full.diagnostics, reflect.DeepEqual(got.result, full.result))
		}
		if (got.moduleGraph != nil) != edit.reuse || (edit.reuse && previous.moduleGraph != nil && previous.moduleGraph != got.moduleGraph) {
			t.Fatalf("edit %d: unexpected graph reuse", i)
		}
		for key, file := range got.files {
			if (file.Module == previous.files[key].Module) != (edit.reuse && file.Path == other.Path) {
				t.Fatalf("edit %d: unexpected tree reuse for %s", i, file.Path)
			}
		}
		previous = got
	}
}

func TestWorkspaceBodyEditKeepsDisconnectedGenericFacts(t *testing.T) {
	root := t.TempDir()
	writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.detached", "detached", "src", ""))
	path := filepath.Join(root, "src", "main.fy")
	const original = "module main; fn i32 main(){return 41;}"
	writeProjectRootFile(t, path, original)
	writeProjectRootFile(t, filepath.Join(root, "src", "helper.fy"), "module helper; pub fn T identity<T>(T x){return x;}")
	writeProjectRootFile(t, filepath.Join(root, "src", "peer.fy"), "module peer; import helper as h; fn i32 local(){return h::identity<i32>(3);}")
	doc := &document{URI: fileURI(path), Path: path, Text: []byte(original), Version: 1}
	check := func(previous *analysis) *analysis {
		t.Helper()
		doc.View = previous
		got, err := analyzeDocument(t.Context(), doc, root, map[string]*document{doc.URI: doc}, analysisOptions{sourceLimit: 8 << 20})
		if err != nil || !got.clean || !got.result.RequiresGenericProvenance {
			t.Fatalf("generic editor check: %v %+v", err, got.diagnostics)
		}
		return got
	}
	previous := check(nil)
	for _, text := range []string{"module main; fn i32 main(){let i32 x=42;return x;}", original} {
		doc.Text = []byte(text)
		doc.Version++
		full, got := check(nil), check(previous)
		if got.moduleGraph == nil || !reflect.DeepEqual(got.result, full.result) || !reflect.DeepEqual(got.files, full.files) || !reflect.DeepEqual(got.diagnostics, full.diagnostics) {
			t.Fatalf("incremental analysis differs, fallback %q", got.moduleFallback)
		}
		for key, file := range got.files {
			if (file.Module == previous.files[key].Module) != (file.Path != path) {
				t.Fatalf("unexpected reuse for %s", file.Path)
			}
		}
		previous = got
	}
}

func TestV27LeafRecheck(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "src", "main.fy")
	source := "module main; struct S { i32 x; } fn i32 value() { return 12 + 13; } fn i32 main() { let S s = S{.x = value()}; return s.x; }"
	writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.leaf", "leaf", "src", ""))
	writeProjectRootFile(t, path, source)
	doc := &document{URI: fileURI(path), Path: path, Text: []byte(source), Version: 1}
	check := func() *analysis {
		a, err := analyzeDocument(context.Background(), doc, root, map[string]*document{doc.URI: doc}, analysisOptions{sourceLimit: 8 << 20})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	old := check()
	if !old.clean {
		t.Fatal(old.diagnostics)
	}
	for _, tc := range []struct {
		body  string
		count int
	}{{"14 + 13", 1}, {"unknown", 0}, {"123 + 13", 0}} {
		doc.Text = []byte(strings.Replace(source, "12 + 13", tc.body, 1))
		doc.Version++
		doc.View = old
		got := check()
		doc.View = nil
		full := check()
		if got.leavesChecked != tc.count || !reflect.DeepEqual(got.result, full.result) || !reflect.DeepEqual(got.files, full.files) || !reflect.DeepEqual(got.diagnostics, full.diagnostics) {
			t.Fatalf("%s: rechecked %d, full agreement %v", tc.body, got.leavesChecked, reflect.DeepEqual(got.result, full.result))
		}
	}
}

func TestEditorDeclarationImpact(t *testing.T) {
	const base = "module api; pub fn i32 value(){return 1;} struct Private { i32 field; }"
	for _, tc := range []struct {
		name, from, to string
		reuseCaller    bool
	}{
		{"private-struct", "i32 field", "u32 field", true},
		{"public-result", "i32 value", "u32 value", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "src", "api.fy")
			caller := filepath.Join(root, "src", "consumer.fy")
			writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.surface", "surface", "src", ""))
			writeProjectRootFile(t, path, base)
			writeProjectRootFile(t, caller, "module consumer; import api as api; fn void run(){discard api::value();}")
			writeProjectRootFile(t, filepath.Join(root, "src", "peer.fy"), "module peer; fn i32 id(){return 0;}")
			doc := &document{URI: fileURI(path), Path: path, Text: []byte(base), Version: 1}
			check := func(previous *analysis) *analysis {
				doc.View = previous
				view, err := analyzeDocument(context.Background(), doc, root, map[string]*document{doc.URI: doc}, analysisOptions{sourceLimit: 8 << 20})
				if err != nil {
					t.Fatal(err)
				}
				if !view.clean {
					t.Fatal(view.diagnostics)
				}
				return view
			}
			old := check(nil)
			doc.Text = []byte(strings.Replace(base, tc.from, tc.to, 1))
			doc.Version++
			full, got := check(nil), check(old)
			if got.moduleGraph == nil || !reflect.DeepEqual(got.result, full.result) || !reflect.DeepEqual(got.files, full.files) {
				t.Fatalf("edited facts differ or fallback: %s", got.moduleFallback)
			}
			for key, f := range got.files {
				if f.Path == caller {
					if (old.files[key].Module == f.Module) != tc.reuseCaller {
						t.Fatal("incorrect caller invalidation")
					}
					return
				}
			}
			t.Fatal("missing caller")
		})
	}
}

func TestSequentialSelectorNavigationMatchesFreshAnalysis(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "src", "main.fy")
	writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.sequence", "sequence", "src", ""))
	const original = "module main; struct Data { i32 value; } pub fn i32 work() { let Data x = Data{.value = 1}; return x.value; }"
	writeProjectRootFile(t, path, original)
	d := &document{URI: fileURI(path), Path: path}
	s := server{ctx: context.Background(), docs: map[string]*document{d.URI: d}, workspaceRoots: []string{root}, renameSupported: true}
	body := strings.Replace(original, "= 1", "= 22", 1)
	private := body + " fn i32 helper() { return 0; }"
	signature := strings.Replace(private, "work()", "work(i32 unused)", 1)
	for i, source := range []string{original, body, private, signature, original} {
		d.Text = []byte(source)
		d.Version++
		d.positionIndex = nil
		opts := analysisOptions{sourceLimit: 8 << 20}
		live, err := analyzeDocument(s.ctx, d, root, s.docs, opts)
		if err != nil || !live.clean || len(live.result.SelectorResolutions) == 0 {
			t.Fatalf("step %d: %v %+v", i, err, live.diagnostics)
		}
		d.View = nil
		d.LastClean = nil
		fresh, err := analyzeDocument(s.ctx, d, root, s.docs, opts)
		if err != nil {
			t.Fatal(err)
		}
		offset := strings.LastIndex(source, "value")
		inspect := func(a *analysis) []any {
			d.View = a
			refs, e := s.references(d, offset, true)
			if e != nil || len(refs) < 2 {
				t.Fatalf("references %v %v", refs, e)
			}
			plan, e := s.planRename(d, offset)
			if e != nil || len(plan.files) != 1 {
				t.Fatalf("rename %v", e)
			}
			tokens, e := s.semanticTokens(d)
			if e != nil || len(tokens.Data) == 0 {
				t.Fatalf("tokens %v", e)
			}
			return []any{refs, plan.files[0].spans, tokens, s.definition(d, offset)}
		}
		if !reflect.DeepEqual(inspect(fresh), inspect(live)) {
			t.Fatalf("navigation differs at edit %d", i)
		}
	}
}
