package languageserver

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/lexer"
	"github.com/0disoft/fairyc/internal/source"
)

func TestCodeActionInsertsVerifiedTokenWithDocumentVersion(t *testing.T) {
	root, _ := editorFixture(t)
	path := filepath.Join(root, "src", "nested", "repair.fy")
	uri := fileURI(path)
	writeProjectRootFile(t, path, "module nested::repair; fn i32 value() { return 0; }")
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{
		"rootUri": fileURI(root),
		"capabilities": map[string]any{
			"workspace":    map[string]any{"workspaceEdit": map[string]bool{"documentChanges": true}},
			"textDocument": map[string]any{"codeAction": map[string]any{"codeActionLiteralSupport": map[string]any{}}},
		},
	})
	if !bytes.Contains(editorResult(t, &out), []byte(`"codeActionProvider":{"codeActionKinds":["quickfix"]}`)) {
		t.Fatal("quick fix capability missing")
	}
	const text = "module nested::repair; fn i32 value() { /* 😀 */ return 42 }"
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "version": 3, "languageId": "fairyc", "text": text,
	}})
	d := s.docs[uri]
	if d == nil || d.View == nil || len(d.View.diagnostics[path]) != 1 {
		t.Fatalf("expected a single missing-token diagnostic: %s", &out)
	}
	diagnostics := d.View.diagnostics[path]
	query := func(only []string, requestRange Range, clientDiagnostics []lspDiagnostic) []codeAction {
		t.Helper()
		out.Reset()
		send(t, &s, 2, "textDocument/codeAction", map[string]any{
			"textDocument": documentID{URI: uri},
			"range":        requestRange,
			"context":      codeActionContext{Diagnostics: clientDiagnostics, Only: only},
		})
		var actions []codeAction
		if err := json.Unmarshal(editorResult(t, &out), &actions); err != nil || actions == nil {
			t.Fatalf("code actions: %s (%v)", &out, err)
		}
		return actions
	}
	at := diagnostics[0].Range
	if actions := query([]string{"refactor"}, at, diagnostics); len(actions) != 0 {
		t.Fatalf("quick fix returned for refactor filter: %+v", actions)
	}
	mismatch := diagnostics[0]
	mismatch.Range = textRange(d.Text, 0, 0)
	if actions := query(nil, at, []lspDiagnostic{mismatch}); len(actions) != 0 {
		t.Fatalf("mismatched client diagnostic returned a fix: %+v", actions)
	}
	if actions := query(nil, mismatch.Range, []lspDiagnostic{}); len(actions) != 0 {
		t.Fatalf("empty diagnostics returned an out-of-range fix: %+v", actions)
	}
	if actions := query(nil, at, diagnostics); len(actions) != 1 {
		t.Fatalf("matching diagnostics did not return a fix: %+v", actions)
	}
	actions := query([]string{"quickfix"}, at, []lspDiagnostic{})
	if len(actions) != 1 || actions[0].Kind != "quickfix" || len(actions[0].Edit.DocumentChanges) != 1 {
		t.Fatalf("quick fix missing: %+v", actions)
	}
	edit := actions[0].Edit.DocumentChanges[0]
	offset := strings.Index(text, "42") + 2
	wantRange := textRange(d.Text, offset, offset)
	if edit.TextDocument.URI != uri || edit.TextDocument.Version == nil || *edit.TextDocument.Version != 3 || len(edit.Edits) != 1 || edit.Edits[0] != (textEdit{Range: wantRange, NewText: ";"}) {
		t.Fatalf("unexpected version or edit: %+v", edit)
	}
	if string(d.Text) != text || d.Version != 3 {
		t.Fatal("query applied the edit to the live document")
	}
	send(t, &s, 0, "textDocument/didChange", map[string]any{
		"textDocument":   documentID{URI: uri, Version: 4},
		"contentChanges": []map[string]string{{"text": text[:offset] + ";" + text[offset:]}},
	})
	if actions := query(nil, at, diagnostics); len(actions) != 0 || !d.View.clean {
		t.Fatalf("stale diagnostic returned actions after correction: %+v", actions)
	}
	if actions := query(nil, at, []lspDiagnostic{}); len(actions) != 0 {
		t.Fatalf("empty diagnostics returned a fix after correction: %+v", actions)
	}

	const extra = "module nested::repair; fn i32 value() { /* 😀 */ return 42; };"
	send(t, &s, 0, "textDocument/didChange", map[string]any{
		"textDocument":   documentID{URI: uri, Version: 5},
		"contentChanges": []map[string]string{{"text": extra}},
	})
	diagnostics = d.View.diagnostics[path]
	if len(diagnostics) != 1 || diagnostics[0].Code != "E0008" {
		t.Fatalf("expected one skipped punctuation diagnostic: %+v", diagnostics)
	}
	if actions := query(nil, diagnostics[0].Range, []lspDiagnostic{}); len(actions) != 0 {
		t.Fatalf("empty diagnostics returned a removal fix: %+v", actions)
	}
	actions = query([]string{"quickfix"}, diagnostics[0].Range, diagnostics)
	if len(actions) != 1 || actions[0].Title != "Remove unexpected ;" || len(actions[0].Edit.DocumentChanges) != 1 {
		t.Fatalf("unexpected removal fixes: %+v", actions)
	}
	edit = actions[0].Edit.DocumentChanges[0]
	wantRange = textRange(d.Text, len(extra)-1, len(extra))
	if edit.TextDocument.URI != uri || edit.TextDocument.Version == nil || *edit.TextDocument.Version != 5 ||
		len(edit.Edits) != 1 || edit.Edits[0] != (textEdit{Range: wantRange}) {
		t.Fatalf("unexpected removal edit: %+v", edit)
	}
	if string(d.Text) != extra || d.Version != 5 {
		t.Fatal("query applied the removal to the live document")
	}
}

func TestCodeActionRemovalRejectsMergedTokens(t *testing.T) {
	lex := func(text string) lexer.Result {
		return lexer.Lex(source.NewFile("main.fy", []byte(text)), source.NewBudget(source.DefaultLimits(), len(text)))
	}
	if removalPreservesTokens(lex("value,name"), lex("valuename"), diagnostic.Span{StartByte: 5, EndByte: 6}) {
		t.Fatal("removing punctuation conflated two identifiers")
	}
}

func TestRecheckedSemanticActions(t *testing.T) {
	const child = "module main; resource DB {cleanup{}} resource Child {cleanup{}} @depends_on(db) fn Child make_child(ref DB db){return Child{};} @closes(c) fn void finish(Child c){} fn void close(DB db){} fn i32 main(){let DB db=DB{};let c=make_child(ref db);close(db);return 0;}"
	for _, tc := range []struct{ name, text, code, insert, anchor string }{
		{"borrow", "module main;resource R{cleanup{}} fn void look(ref R r){} fn i32 main(){let R r=R{};look(r);return 0;}", "E1006", "ref ", "r);return"},
		{"effect", "module main;@effects(console) fn void log(){} fn i32 main(){log();return 0;}", "E7102", "@effects(console) ", "fn i32 main"},
		{"append", "module main;@effects(console) fn void log(){} @effects(filesystem) fn i32 main(){log();return 0;}", "E7102", ", console", ") fn i32 main"},
		{"close", child, "E1110", "finish(c); ", "close(db);"},
		{"unsafe-close", strings.Replace(child, "close(db);", "close(db);finish(c);", 1), "E1110", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := editorFixture(t)
			uri := fileURI(path)
			var out bytes.Buffer
			s := server{out: &out, docs: map[string]*document{}}
			send(t, &s, 1, "initialize", map[string]any{
				"rootUri": fileURI(root),
				"capabilities": map[string]any{
					"workspace":    map[string]any{"workspaceEdit": map[string]bool{"documentChanges": true}},
					"textDocument": map[string]any{"codeAction": map[string]any{"codeActionLiteralSupport": map[string]any{}}},
				},
			})
			// A supplementary character separates byte, rune and UTF-16 offsets.
			tc.text = strings.Replace(tc.text, "module main;", "module main;\n/*😀*/ ", 1)
			send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 3, "languageId": "fairyc", "text": tc.text}})
			d := s.docs[uri]
			ds := d.View.diagnostics[path]
			if len(ds) != 1 || ds[0].Code != tc.code {
				t.Fatalf("%+v", ds)
			}
			query := func() []codeAction {
				t.Helper()
				out.Reset()
				send(t, &s, 2, "textDocument/codeAction", map[string]any{
					"textDocument": documentID{URI: uri}, "range": ds[0].Range,
					"context": codeActionContext{Diagnostics: ds, Only: []string{"quickfix"}},
				})
				var actions []codeAction
				if err := json.Unmarshal(editorResult(t, &out), &actions); err != nil || actions == nil {
					t.Fatalf("invalid actions: %v", err)
				}
				return actions
			}
			actions := query()
			if string(d.Text) != tc.text || d.Version != 3 {
				t.Fatal("query changed live document")
			}
			if tc.insert == "" {
				if len(actions) != 0 {
					t.Fatal(actions)
				}
				return
			}
			if len(actions) != 1 || actions[0].Kind != "quickfix" || len(actions[0].Edit.DocumentChanges) != 1 {
				t.Fatalf("actions %v diagnostics %+v", actions, d.View.result.Diagnostics)
			}
			edit := actions[0].Edit.DocumentChanges[0]
			if edit.TextDocument.URI != uri || edit.TextDocument.Version == nil || *edit.TextDocument.Version != 3 || len(edit.Edits) != 1 || edit.Edits[0].NewText != tc.insert {
				t.Fatal(edit)
			}
			offset := strings.LastIndex(tc.text, tc.anchor)
			if offset < 0 {
				t.Fatalf("missing insertion anchor %q", tc.anchor)
			}
			lineStart := strings.IndexByte(tc.text, '\n') + 1
			want := Position{Line: 1, Character: len(utf16.Encode([]rune(tc.text[lineStart:offset])))}
			change := edit.Edits[0]
			if change.Range != (Range{Start: want, End: want}) {
				t.Fatalf("got %+v, want insertion at %+v", change.Range, want)
			}
			send(t, &s, 0, "textDocument/didChange", map[string]any{
				"textDocument":   documentID{URI: uri, Version: 4},
				"contentChanges": []map[string]any{{"range": change.Range, "text": change.NewText}},
			})
			if string(d.Text) != tc.text[:offset]+tc.insert+tc.text[offset:] || d.Version != 4 || d.View == nil || !d.View.clean || !d.View.result.verified || len(d.View.diagnostics[path]) != 0 {
				t.Fatalf("edit failed to resolve %s: %s", tc.code, out.String())
			}
			if stale := query(); len(stale) != 0 {
				t.Fatalf("stale diagnostic offered another edit: %+v", stale)
			}
		})
	}
}

func TestMultiDiagnosticSemanticActions(t *testing.T) {
	const prefix = "module main; resource R{cleanup{}} fn void look(ref R r){} fn void take(R r){} fn i32 main(){let R r=R{};"
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"independent", "look(r);look(r);", 1},
		{"hidden-flow-error", "take(r);look(r);look(r);", 0},
		{"unrelated-no-proof", "look(r);let i32 bad=true;", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := editorFixture(t)
			uri := fileURI(path)
			text := prefix + tc.body + "return 0;}"
			var out bytes.Buffer
			s := server{out: &out, docs: map[string]*document{}}
			send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root), "capabilities": map[string]any{"workspace": map[string]any{"workspaceEdit": map[string]bool{"documentChanges": true}}, "textDocument": map[string]any{"codeAction": map[string]any{"codeActionLiteralSupport": map[string]any{}}}}})
			send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 5, "languageId": "fairyc", "text": text}})
			d := s.docs[uri]
			ds := d.View.diagnostics[path]
			if len(ds) != 2 {
				t.Fatal(ds)
			}
			for _, target := range ds {
				out.Reset()
				send(t, &s, 2, "textDocument/codeAction", map[string]any{"textDocument": map[string]any{"uri": uri}, "range": target.Range, "context": codeActionContext{Diagnostics: []lspDiagnostic{target}, Only: []string{"quickfix"}}})
				var actions []codeAction
				if err := json.Unmarshal(editorResult(t, &out), &actions); err != nil || len(actions) != tc.want {
					t.Fatalf("%v %+v", err, actions)
				}
				if len(actions) > 0 {
					a := actions[0]
					edit := a.Edit.DocumentChanges[0]
					if len(a.Diagnostics) != 1 || a.Diagnostics[0].Range != target.Range || *edit.TextDocument.Version != 5 || len(edit.Edits) != 1 || edit.Edits[0].NewText != "ref " || edit.Edits[0].Range.Start != target.Range.Start {
						t.Fatal(a)
					}
				}
				if string(d.Text) != text || d.Version != 5 {
					t.Fatal("probe mutated document")
				}
			}
		})
	}
}
