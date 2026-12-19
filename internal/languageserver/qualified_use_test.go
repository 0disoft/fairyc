package languageserver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func qualifiedEditor(t *testing.T) (*server, *document, string, *bytes.Buffer) {
	t.Helper()
	root, path := editorFixture(t)
	manifest := filepath.Join(root, "fairy.toml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeProjectRootFile(t, manifest, strings.Replace(string(data), "language/21", "language/22", 1))
	helper := filepath.Join(root, "src", "helper.fy")
	writeProjectRootFile(t, helper, "export value() -> i32 { return 42 }\n")
	const input = "use helper\nmain() -> i32 { /* 😀 */ return helper.value() + helper . /* call */ value() }\n"
	out := new(bytes.Buffer)
	s := &server{out: out, docs: map[string]*document{}}
	send(t, s, 1, "initialize", map[string]any{"rootUri": fileURI(root), "capabilities": map[string]any{"workspace": map[string]any{"workspaceEdit": map[string]bool{"documentChanges": true}}}})
	uri := fileURI(path)
	send(t, s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 4, "languageId": "fairyc", "text": input}})
	d := s.docs[uri]
	if d == nil || d.View == nil || !d.View.clean {
		t.Fatal(out.String())
	}
	out.Reset()
	return s, d, fileURI(helper), out
}

func TestRenameLanguage22QualifiedCall(t *testing.T) {
	s, d, helper, out := qualifiedEditor(t)
	start := bytes.Index(d.Text, []byte("value"))
	last := bytes.LastIndex(d.Text, []byte("value"))
	req := map[string]any{"textDocument": documentID{URI: d.URI}, "position": bytePosition(d.Text, start+1), "newName": "answer"}
	send(t, s, 2, "textDocument/prepareRename", req)
	var prep struct {
		Range       Range
		Placeholder string
	}
	if err := json.Unmarshal(editorResult(t, out), &prep); err != nil || prep.Placeholder != "value" || prep.Range != textRange(d.Text, start, start+5) {
		t.Fatalf("%v %+v %s", err, prep, out)
	}
	out.Reset()
	send(t, s, 3, "textDocument/rename", req)
	var result struct{ DocumentChanges []documentEdit }
	if err := json.Unmarshal(editorResult(t, out), &result); err != nil || len(result.DocumentChanges) != 2 {
		t.Fatal(err, out)
	}
	want := map[string][]Range{helper: {{Start: Position{0, 7}, End: Position{0, 12}}}, d.URI: {textRange(d.Text, start, start+5), textRange(d.Text, last, last+5)}}
	for _, doc := range result.DocumentChanges {
		ranges := want[doc.TextDocument.URI]
		if len(ranges) == 0 || len(doc.Edits) != len(ranges) {
			t.Fatal(doc)
		}
		for i, e := range doc.Edits {
			if e.NewText != "answer" || e.Range != ranges[i] {
				t.Fatal(e)
			}
		}
		delete(want, doc.TextDocument.URI)
	}
}

func TestSemanticTokensLanguage22QualifiedCall(t *testing.T) {
	s, d, _, out := qualifiedEditor(t)
	send(t, s, 2, "textDocument/semanticTokens/full", map[string]any{"textDocument": documentID{URI: d.URI}})
	var got semanticTokens
	if err := json.Unmarshal(editorResult(t, out), &got); err != nil || len(got.Data)%5 != 0 {
		t.Fatal(err, out)
	}
	first := bytePosition(d.Text, bytes.Index(d.Text, []byte("value")))
	last := bytePosition(d.Text, bytes.LastIndex(d.Text, []byte("value")))
	expected := map[Position]bool{first: true, last: true}
	var pos Position
	for i := 0; i < len(got.Data); i += 5 {
		row := got.Data[i : i+5]
		if row[0] != 0 {
			pos.Character = 0
		}
		pos.Line += row[0]
		pos.Character += row[1]
		if row[3] != int(tokenFunction) || row[4]&tokenDeclaration != 0 {
			continue
		}
		if !expected[pos] || row[2] != len("value") || row[4] != 0 {
			t.Fatalf("unexpected call token at %v: %v", pos, row)
		}
		delete(expected, pos)
	}
	if len(expected) != 0 {
		t.Fatalf("missing calls %v in %v", expected, got.Data)
	}
}

func TestCompletionLanguage22QualifiedCall(t *testing.T) {
	s, d, _, out := qualifiedEditor(t)
	for i, start := range []int{bytes.Index(d.Text, []byte("value")), bytes.LastIndex(d.Text, []byte("value"))} {
		out.Reset()
		send(t, s, i+2, "textDocument/completion", map[string]any{
			"textDocument": documentID{URI: d.URI},
			"position":     bytePosition(d.Text, start+1),
		})
		var items []Completion
		if err := json.Unmarshal(editorResult(t, out), &items); err != nil || len(items) != 1 || items[0].Label != "value" || items[0].Kind != 3 {
			t.Fatalf("completion at byte %d: %v, %+v", start+1, err, items)
		}
	}
}
