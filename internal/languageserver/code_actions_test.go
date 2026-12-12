package languageserver

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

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
	for _, tc := range []struct{ name, text, code, insert string }{
		{"borrow", "module main;resource R{cleanup{}} fn void look(ref R r){} fn i32 main(){let R r=R{};look(r);return 0;}", "E1006", "ref "},
		{"effect", "module main;@effects(console) fn void log(){} fn i32 main(){log();return 0;}", "E7102", "@effects(console) "},
		{"append", "module main;@effects(console) fn void log(){} @effects(filesystem) fn i32 main(){log();return 0;}", "E7102", ", console"},
		{"close", child, "E1110", "finish(c); "},
		{"unsafe-close", strings.Replace(child, "close(db);", "close(db);finish(c);", 1), "E1110", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := editorFixture(t)
			uri := fileURI(path)
			var out bytes.Buffer
			s := server{out: &out, docs: map[string]*document{}}
			send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
			s.versionedEdits = true
			send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 3, "languageId": "fairyc", "text": tc.text}})
			d := s.docs[uri]
			ds := d.View.diagnostics[path]
			if len(ds) != 1 || ds[0].Code != tc.code {
				t.Fatalf("%+v", ds)
			}
			actions, err := s.codeActions(d, 0, len(d.Text), codeActionContext{Diagnostics: ds})
			if err != nil || string(d.Text) != tc.text {
				t.Fatal(err)
			}
			if tc.insert == "" {
				if len(actions) != 0 {
					t.Fatal(actions)
				}
				return
			}
			if len(actions) != 1 {
				t.Fatalf("actions %v diagnostics %+v", actions, d.View.result.Diagnostics)
			}
			edit := actions[0].Edit.DocumentChanges[0]
			if *edit.TextDocument.Version != 3 || edit.Edits[0].NewText != tc.insert {
				t.Fatal(edit)
			}
		})
	}
}
