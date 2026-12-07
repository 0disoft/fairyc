package languageserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
)

func TestEditRecheckDefersIndependentProject(t *testing.T) {
	left, first := editorFixture(t)
	right, second := editorFixture(t)
	helper := filepath.Join(right, "src", "helper.fy")
	const provider = "module helper; pub fn i32 value() { return 1; }"
	const secondSource = "module main; import helper as helper; fn i32 main() { return helper::value(); }"
	writeProjectRootFile(t, helper, provider)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	initializeEditRecheck(t, &s, left, right)
	firstURI := openEditRecheck(t, &s, first, "module main; fn i32 main() { return 1; }")
	secondURI := openEditRecheck(t, &s, second, secondSource)
	other := s.docs[secondURI]
	old := other.View
	if !old.clean || old.snapshot == nil {
		t.Fatal("independent project did not establish a clean snapshot")
	}

	writeProjectRootFile(t, helper, "module helper; pub fn i32 different() { return 1; }")
	out.Reset()
	send(t, &s, 0, "textDocument/didChange", editRecheckParams(firstURI, 2, "module main; fn i32 main() { return 2; }"))
	published := editRecheckDiagnostics(t, &out)
	if len(published) != 1 || published[firstURI].Version != 2 || other.View != old || !other.analysisRefresh {
		t.Fatalf("independent project was not deferred: %+v", published)
	}

	send(t, &s, 2, "textDocument/definition", documentParams{
		TextDocument: documentID{URI: secondURI}, Position: bytePosition([]byte(secondSource), bytes.Index([]byte(secondSource), []byte("value()"))),
	})
	published = editRecheckDiagnostics(t, &out)
	got := published[secondURI]
	if len(published) != 1 || got.Version != 1 || len(got.Diagnostics) == 0 ||
		other.View == old || other.View.clean || other.analysisRefresh {
		t.Fatalf("query used analysis from before the disk edit: %+v", published)
	}

	writeProjectRootFile(t, helper, provider)
	send(t, &s, 0, "workspace/didChangeWatchedFiles", map[string]any{"changes": []map[string]any{
		{"uri": fileURI(helper), "type": 2},
	}})
	published = editRecheckDiagnostics(t, &out)
	if len(published) != 2 || published[secondURI].Version != 1 || len(published[secondURI].Diagnostics) != 0 || !other.View.clean {
		t.Fatalf("watched file change did not refresh both projects: %+v", published)
	}
}

func TestEditRecheckRefreshesOverlappingProjects(t *testing.T) {
	root, first := editorFixture(t)
	inner := filepath.Join(root, "utility")
	writeProjectRootFile(t, filepath.Join(root, "fairy.toml"), projectRootManifest(
		"test.edit-recheck.outer", "outer", "src", `[workspace]
members = ["utility"]

[dependencies.utility]
path = "utility"
version = "1.0.0"
features = []
`,
	))
	writeProjectRootFile(t, filepath.Join(inner, "fairy.toml"), projectRootManifest(
		"test.edit-recheck.inner", "utility", "src", "",
	))
	shared := filepath.Join(inner, "src", "utility.fy")
	const initial = "module utility; pub fn i32 value() { return 1; }"
	const edited = "module utility; pub fn i32 value() { return 2; }"
	writeProjectRootFile(t, shared, initial)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	initializeEditRecheck(t, &s, root, inner)
	outerURI := openEditRecheck(t, &s, first, "module main; import utility as utility; fn i32 main() { return utility::value(); }")
	innerURI := openEditRecheck(t, &s, shared, initial)
	outer, nested := s.docs[outerURI], s.docs[innerURI]
	if outer.View.root != root || nested.View.root != inner || !outer.View.clean || !nested.View.clean {
		t.Fatalf("fixture needs two distinct clean projects: outer %q %+v; inner %q %+v",
			outer.View.root, outer.View.diagnostics, nested.View.root, nested.View.diagnostics)
	}

	out.Reset()
	send(t, &s, 0, "textDocument/didChange", editRecheckParams(innerURI, 2, edited))
	published := editRecheckDiagnostics(t, &out)
	if len(published) != 2 || published[innerURI].Version != 2 || published[outerURI].Version != 1 ||
		outer.analysisRefresh || nested.analysisRefresh {
		t.Fatalf("shared edit did not refresh both projects: %+v", published)
	}
	for _, file := range outer.View.files {
		if file.Path == shared && string(file.Text) == edited {
			return
		}
	}
	t.Fatal("outer project did not analyze the unsaved shared source")
}

func TestEditRecheckRecoversCanceledChangeInDifferentProject(t *testing.T) {
	left, first := editorFixture(t)
	right, second := editorFixture(t)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	initializeEditRecheck(t, &s, left, right)
	const initial = "module main; fn i32 main() { return 0; }"
	firstURI := openEditRecheck(t, &s, first, initial)
	secondURI := openEditRecheck(t, &s, second, initial)
	out.Reset()

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	s.ctx = cancelled
	params, err := json.Marshal(editRecheckParams(firstURI, 2, "module main; fn i32 main() { return 1; }"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.handle(message{Method: "textDocument/didChange", Params: params}); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("canceled edit published output %q, error %v", &out, err)
	}
	s.ctx = t.Context()
	send(t, &s, 0, "textDocument/didChange", editRecheckParams(secondURI, 2, "module main; fn i32 main() { return 2; }"))
	published := editRecheckDiagnostics(t, &out)
	if len(published) != 2 || published[firstURI].Version != 2 || published[secondURI].Version != 2 {
		t.Fatalf("later edit dropped the pending diagnostics: %+v", published)
	}
}

func initializeEditRecheck(t *testing.T, s *server, left, right string) {
	t.Helper()
	send(t, s, 1, "initialize", map[string]any{"workspaceFolders": []map[string]string{
		{"uri": fileURI(left), "name": "left"}, {"uri": fileURI(right), "name": "right"},
	}})
}

func openEditRecheck(t *testing.T, s *server, path, text string) string {
	t.Helper()
	uri := fileURI(path)
	send(t, s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "text": text, "version": 1, "languageId": "fairyc",
	}})
	return uri
}

func editRecheckParams(uri string, version int, text string) map[string]any {
	return map[string]any{
		"textDocument":   documentID{URI: uri, Version: version},
		"contentChanges": []map[string]string{{"text": text}},
	}
}

type editRecheckPublication struct {
	URI         string          `json:"uri"`
	Version     int             `json:"version"`
	Diagnostics []lspDiagnostic `json:"diagnostics"`
}

func editRecheckDiagnostics(t *testing.T, out *bytes.Buffer) map[string]editRecheckPublication {
	t.Helper()
	published := map[string]editRecheckPublication{}
	for out.Len() != 0 {
		header, remaining, ok := bytes.Cut(out.Bytes(), []byte("\r\n\r\n"))
		length, prefix := bytes.CutPrefix(header, []byte("Content-Length: "))
		size, err := strconv.Atoi(string(length))
		if !ok || !prefix || err != nil || size < 0 || size > len(remaining) {
			t.Fatalf("invalid response frame header %q", header)
		}
		var m message
		if err := json.Unmarshal(remaining[:size], &m); err != nil {
			t.Fatal(err)
		}
		out.Next(len(header) + 4 + size)
		if m.Method != "textDocument/publishDiagnostics" {
			continue
		}
		var p editRecheckPublication
		if err := json.Unmarshal(m.Params, &p); err != nil {
			t.Fatal(err)
		}
		if _, ok := published[p.URI]; ok {
			t.Fatalf("duplicate diagnostic publication for %s", p.URI)
		}
		published[p.URI] = p
	}
	return published
}
