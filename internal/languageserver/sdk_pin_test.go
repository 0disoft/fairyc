package languageserver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestEditorUsesLockedSDKAcrossUnsavedEdits(t *testing.T) {
	const oldVersion = "0.0.0-stage0.87"
	const source = `module main; import std::bytes as bytes;
fn bool same() { return bytes::equal(b"x", b"x"); }`
	const edited = source + `
fn i32 decode() { var u8[1] out = [0]; discard bytes::decode_lower_hex(b"00", ref mut out); return 0; }`

	root, filename := editorFixture(t)
	write := func(path string, contents []byte) {
		t.Helper()
		if err := os.WriteFile(path, contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filename, []byte(source))
	// A historical lock must never select an old SDK in a language 21 workspace.
	oldLock, err := os.ReadFile(filepath.Join("..", "cli", "testdata", "compatibility", "stage0.87-file-search.lock"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := lockfile.FromWorkspace(w)
	if err != nil {
		t.Fatal(err)
	}
	newLock, err := lockfile.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	oldSource, err := sdkstdlib.ReadSource(oldVersion, "std/bytes.fy")
	if err != nil {
		t.Fatal(err)
	}
	newSource, err := sdkstdlib.ReadSource(sdkstdlib.Version, "std/bytes.fy")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(oldSource, newSource) {
		t.Fatal("fixture must distinguish the two SDK revisions")
	}

	lockPath := filepath.Join(root, lockfile.FileName)
	write(lockPath, oldLock)
	uri := fileURI(filename)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{
		"rootUri":               fileURI(root),
		"initializationOptions": map[string]bool{"fairycSdkSourceNavigation": true},
	})
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "version": 1, "languageId": "fairyc", "text": source,
	}})
	d := s.docs[uri]
	requireDefinition := func(text []byte) {
		t.Helper()
		out.Reset()
		send(t, &s, 2, "textDocument/definition", map[string]any{
			"textDocument": documentID{URI: uri},
			"position":     bytePosition(d.Text, bytes.Index(d.Text, []byte("bytes::equal"))+len("bytes::")),
		})
		var locations []Location
		if err := json.Unmarshal(editorResult(t, &out), &locations); err != nil || len(locations) != 1 ||
			locations[0].URI != sdkSourceURI("std/bytes.fy", text) {
			t.Fatalf("wrong SDK definition: %+v (%v)", locations, err)
		}
		out.Reset()
		send(t, &s, 3, "fairyc/sdkSource", map[string]string{"uri": locations[0].URI})
		var got string
		if err := json.Unmarshal(editorResult(t, &out), &got); err != nil || got != string(text) {
			t.Fatalf("wrong SDK source bytes: %v", err)
		}
	}
	requireFile := func(path string, expected []byte) {
		t.Helper()
		actual, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(actual, expected) {
			t.Fatalf("editor changed %s: %v", path, err)
		}
	}
	requireMigration := func() {
		t.Helper()
		if d.View.clean || !strings.Contains(out.String(), "workspace-analysis-unavailable") || !strings.Contains(out.String(), "fairyc migrate --plan") {
			t.Fatalf("historical lock did not block editor analysis: %s", &out)
		}
		requireFile(lockPath, oldLock)
	}
	requireMigration()

	// A syntax-valid edit to the SDK import closure uses the same authenticated
	// revision, even when std::vec was absent when the lock was made.
	vector := "module main; import std::vec as vec; import std::bytes as bytes;" + strings.SplitN(source, ";", 3)[2]
	change := func(version int, text string) {
		t.Helper()
		out.Reset()
		send(t, &s, 0, "textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": uri, "version": version},
			"contentChanges": []map[string]string{{"text": text}},
		})
	}
	change(2, edited)
	requireMigration()
	write(lockPath, newLock)
	out.Reset()
	send(t, &s, 0, "workspace/didChangeWatchedFiles", map[string]any{"changes": []map[string]any{
		{"uri": fileURI(lockPath), "type": 2},
	}})
	if !d.View.clean || !strings.Contains(out.String(), `"diagnostics":[]`) {
		t.Fatalf("lock replacement did not refresh SDK diagnostics: %s", &out)
	}
	requireDefinition(newSource)
	requireFile(lockPath, newLock)
	change(3, vector)
	if !d.View.clean {
		t.Fatalf("optional import edit rejected the locked SDK: %s", &out)
	}
	requireDefinition(newSource)
	change(4, strings.Replace(edited, "decode_lower_hex", "unknown_decode", 1))
	diagnostics := d.View.diagnostics[d.Path]
	at := bytes.Index(d.Text, []byte("bytes::unknown_decode"))
	if d.View.clean || len(diagnostics) != 1 || diagnostics[0].Code != "E0101" || diagnostics[0].Range.Start != bytePosition(d.Text, at) {
		t.Fatalf("incorrect unsaved SDK diagnostic: %s", &out)
	}
	change(5, edited)
	if !d.View.clean {
		t.Fatalf("current SDK API not restored: %s", &out)
	}
	requireDefinition(newSource)
	requireFile(lockPath, newLock)

	badLock := []byte("{}")
	write(lockPath, badLock)
	out.Reset()
	send(t, &s, 0, "textDocument/didSave", map[string]any{"textDocument": documentID{URI: uri}})
	if d.View.clean || !strings.Contains(out.String(), "workspace-analysis-unavailable") || !strings.Contains(out.String(), "fairy.lock") {
		t.Fatalf("invalid lock did not block analysis: %s", &out)
	}
	requireFile(lockPath, badLock)
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	send(t, &s, 0, "textDocument/didSave", map[string]any{"textDocument": documentID{URI: uri}})
	if !d.View.clean {
		t.Fatal("missing lock did not select the default SDK")
	}
	requireDefinition(newSource)
	requireFile(filename, []byte(source))
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("editor recreated the missing lock: %v", err)
	}
}
