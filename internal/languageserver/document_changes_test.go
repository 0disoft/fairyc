package languageserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/source"
)

func TestOversizedDocumentChangeBlocksDefinitionsAndReferencesUntilNewFullText(t *testing.T) {
	for _, limit := range []string{"document", "session"} {
		t.Run(limit, func(t *testing.T) {
			root, filename := editorFixture(t)
			other := fileURI(filepath.Join(root, "src", "answer.fy"))
			uri := fileURI(filename)
			var out bytes.Buffer
			s := server{out: &out, workspaceRoots: []string{root}, initialized: true, docs: map[string]*document{}}
			const answer = "module answer;\npub fn i32 value() { return 42; }"
			const main = "module main; import answer as answer; fn i32 main() { return answer::value(); }"
			open := func(uri, text string) {
				send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
					"uri": uri, "languageId": "fairyc", "version": 1, "text": text,
				}})
			}
			open(other, answer)
			open(uri, main)
			change := func(version int, text string) {
				t.Helper()
				send(t, &s, 0, "textDocument/didChange", map[string]any{
					"textDocument": documentID{URI: other, Version: version}, "contentChanges": []any{map[string]string{"text": text}},
				})
			}
			definition := func(uri, text string) string {
				t.Helper()
				out.Reset()
				send(t, &s, 1, "textDocument/definition", map[string]any{
					"textDocument": documentID{URI: uri}, "position": bytePosition([]byte(text), strings.Index(text, "value")+1),
				})
				return out.String()
			}
			references := func() []Location {
				t.Helper()
				out.Reset()
				send(t, &s, 2, "textDocument/references", map[string]any{
					"textDocument": documentID{URI: uri},
					"position":     bytePosition([]byte(main), strings.Index(main, "value")+1),
					"context":      map[string]bool{"includeDeclaration": true},
				})
				// Refreshing analysis can publish diagnostics before the response.
				wire := out.Bytes()
				body := bytes.LastIndex(wire, []byte("\r\n\r\n"))
				var response struct {
					ID     int             `json:"id"`
					Result []Location      `json:"result"`
					Error  json.RawMessage `json:"error"`
				}
				if body < 0 || json.Unmarshal(wire[body+4:], &response) != nil ||
					response.ID != 2 || response.Result == nil || response.Error != nil {
					t.Fatalf("expected references response with a location array: %s", wire)
				}
				return response.Result
			}
			callStart := strings.Index(main, "answer::value")
			call := Location{URI: uri, Range: textRange([]byte(main), callStart, callStart+len("answer::value"))}
			wantReferences := func(dependency string) []Location {
				start := strings.Index(dependency, "value")
				declaration := Location{URI: other, Range: textRange([]byte(dependency), start, start+len("value"))}
				return []Location{declaration, call}
			}
			if wire := definition(uri, main); !strings.Contains(wire, other) || !strings.Contains(wire, `"result":[{`) {
				t.Fatalf("version 1 definition: %s", wire)
			}
			if got, want := references(), wantReferences(answer); !slices.Equal(got, want) {
				t.Fatalf("version 1 references = %+v, want %+v", got, want)
			}
			size := source.DefaultLimits().MaxBytes + 1
			if limit == "session" {
				// Model retained buffers without parsing unrelated large documents.
				filler := make([]byte, source.DefaultLimits().MaxBytes)
				for _, name := range []string{"a", "b", "c"} {
					s.docs[name] = &document{Text: filler}
				}
				size = s.documentByteLimit(other) + 1
			}
			d := s.docs[other]
			out.Reset()
			change(2, strings.Repeat(" ", size))
			if d.Version != 1 || d.rejectedVersion != 2 || string(d.Text) != answer || !strings.Contains(out.String(), "editor document limit exceeded") {
				t.Fatal("oversized version was not rejected while preserving the accepted buffer")
			}
			delete(s.docs, "a")
			delete(s.docs, "b")
			delete(s.docs, "c")
			out.Reset()
			change(1, answer)
			change(2, answer)
			if out.Len() != 0 || !d.needsFullText {
				t.Fatal("delayed or repeated version cleared the synchronization failure")
			}
			if got := references(); len(got) != 0 {
				t.Fatalf("references after rejected change used stale facts: %+v", got)
			}
			if wire := definition(other, answer); !strings.Contains(wire, `"code":-32801`) {
				t.Fatalf("definition in unsynchronized document: %s", wire)
			}
			if wire := definition(uri, main); strings.Contains(wire, `"result":[{`) {
				t.Fatalf("definition in dependent document used stale facts: %s", wire)
			}
			recovered := "\n" + answer
			change(3, recovered)
			if got, want := references(), wantReferences(recovered); !slices.Equal(got, want) {
				t.Fatalf("version 3 references = %+v, want %+v", got, want)
			}
			if wire := definition(uri, main); d.Version != 3 || d.needsFullText || !strings.Contains(wire, other) ||
				!strings.Contains(wire, `"start":{"line":2,`) {
				t.Fatalf("version 3 definition: %s", wire)
			}
		})
	}
}

func TestIncrementalDocumentChangesUseUpdatedUTF16Coordinates(t *testing.T) {
	original := []byte("한😀x\r\nold\rnext\n")
	changes := json.RawMessage(`[
		{"range":{"start":{"line":0,"character":1},"end":{"line":0,"character":3}},"text":"a\nnew"},
		{"range":{"start":{"line":1,"character":3},"end":{"line":2,"character":3}},"text":"!"},
		{"range":{"start":{"line":2,"character":0},"end":{"line":2,"character":4}},"text":"끝"}
	]`)
	got, err := applyDocumentChanges(original, changes, 100, false)
	if err != nil || string(got) != "한a\nnew!\r끝\n" {
		t.Fatalf("changed text: %q (%v)", got, err)
	}
	if string(original) != "한😀x\r\nold\rnext\n" {
		t.Fatal("changed the input snapshot")
	}
}

func BenchmarkApplyDocumentChangesLargeFile(b *testing.B) {
	const line = "// 한😀 value\r\n"
	const lines = 1 << 16
	original := []byte(strings.Repeat(line, lines))
	for _, edits := range []int{1, 8} {
		b.Run(fmt.Sprintf("%d-edits", edits), func(b *testing.B) {
			changes := make([]map[string]any, 0, edits)
			for row := lines - edits; row < lines; row++ {
				changes = append(changes, map[string]any{
					"range": Range{Start: Position{row, 7}, End: Position{row, 8}},
					"text":  "V",
				})
			}
			raw, err := json.Marshal(changes)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				got, err := applyDocumentChanges(original, raw, len(original), false)
				if err != nil || len(got) != len(original) || !bytes.HasSuffix(got, []byte("// 한😀 Value\r\n")) {
					b.Fatalf("unexpected edited text size %d: %v", len(got), err)
				}
			}
		})
	}
}

func TestIncrementalDocumentChangesRejectInvalidBatch(t *testing.T) {
	for _, tc := range []struct {
		name, rejected, problem string
	}{
		{"surrogate", `{"start":{"line":0,"character":1},"end":{"line":0,"character":2}}`, "invalid UTF-16 change range"},
		{"outside", `{"start":{"line":0,"character":0},"end":{"line":1,"character":0}}`, "invalid UTF-16 change range"},
		{"inverted", `{"start":{"line":0,"character":2},"end":{"line":0,"character":0}}`, "invalid UTF-16 change range"},
		{"missing", `{"start":{"line":0},"end":{"line":0,"character":0}}`, "invalid UTF-16 change range"},
		{"null", `null`, "invalid UTF-16 change range"},
		{"size", `{"start":{"line":0,"character":0},"end":{"line":0,"character":0}}`, "editor document limit exceeded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := []byte("😀x")
			changes := json.RawMessage(`[
				{"range":{"start":{"line":0,"character":2},"end":{"line":0,"character":3}},"text":"y"},
				{"range":` + tc.rejected + `,"text":"z"}
			]`)
			got, err := applyDocumentChanges(original, changes, len(original), false)
			if err == nil || err.Error() != tc.problem || got != nil || string(original) != "😀x" {
				t.Fatalf("got text %q, original %q, err %v", got, original, err)
			}
		})
	}
}

func TestIncrementalDocumentChangeOverlayAndRecovery(t *testing.T) {
	root, filename := editorFixture(t)
	uri := fileURI(filename)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
	if !strings.Contains(out.String(), `"textDocumentSync":{"change":2,`) {
		t.Fatal("incremental synchronization was not advertised")
	}
	initial := "module main;\nfn i32 main() { /*한😀*/ return 7; }\n"
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "version": 1, "languageId": "fairyc", "text": initial,
	}})
	d := s.docs[uri]
	value := bytePosition(d.Text, strings.Index(initial, "7"))
	change := func(version int, changes ...any) {
		t.Helper()
		send(t, &s, 0, "textDocument/didChange", map[string]any{
			"textDocument": documentID{URI: uri, Version: version}, "contentChanges": changes,
		})
	}
	edit := func(width int, text string) any {
		return map[string]any{
			"range": Range{Start: value, End: Position{Line: value.Line, Character: value.Character + width}},
			"text":  text,
		}
	}
	// A superseding notification may cancel analysis, but never the accepted text delta.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.ctx = ctx
	raw, err := json.Marshal(map[string]any{
		"textDocument": documentID{URI: uri, Version: 2}, "contentChanges": []any{edit(1, "false")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.handle(message{Method: "textDocument/didChange", Params: raw}); !errors.Is(err, context.Canceled) || d.Version != 2 {
		t.Fatalf("canceled recheck did not retain accepted delta: version %d, %v", d.Version, err)
	}
	s.ctx = context.Background()
	change(3, edit(5, "false"))
	if d.Version != 3 || d.View.clean || len(d.View.diagnostics[filename]) == 0 {
		t.Fatal("second delta did not use the accepted unsaved text for diagnostics")
	}
	change(3, edit(5, "7"))
	if d.Version != 3 || !bytes.Contains(d.Text, []byte("return false")) {
		t.Fatal("stale version changed the overlay")
	}
	change(4, edit(5, "7"), edit(200, "broken"))
	change(5, edit(5, "7"))
	if d.Version != 3 || !d.needsFullText || !bytes.Contains(d.Text, []byte("return false")) {
		t.Fatal("rejected batch committed text or allowed an update on an unknown base")
	}
	out.Reset()
	send(t, &s, 2, "textDocument/formatting", map[string]any{"textDocument": documentID{URI: uri}})
	if !strings.Contains(out.String(), `"code":-32801`) {
		t.Fatal("returned formatting for an unsynchronized document")
	}
	change(6, map[string]string{"text": initial}, edit(1, "9"))
	if d.Version != 6 || d.needsFullText || !d.View.clean || !bytes.Contains(d.Text, []byte("return 9")) {
		t.Fatal("full update did not restore incremental synchronization")
	}
	disk, err := os.ReadFile(filename)
	if err != nil || string(disk) != "module main; fn i32 main() { return 0; }" {
		t.Fatalf("unexpected on-disk source: %q (%v)", disk, err)
	}
}

func TestDocumentChangeCursorBoundaries(t *testing.T) {
	for _, tc := range []struct{ original, changes, want string }{
		{"a\rb", `[
			{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":0}},"text":"\n"},
			{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":1}},"text":"c"}
		]`, "a\r\nc"},
		{"abc", `[
			{"range":{"start":{"line":0,"character":2},"end":{"line":0,"character":3}},"text":"😀"},
			{"range":{"start":{"line":0,"character":4},"end":{"line":0,"character":4}},"text":"!"},
			{"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"text":"X"}
		]`, "Xb😀!"},
		{"abcdefgh", `[
			{"range":{"start":{"line":0,"character":7},"end":{"line":0,"character":8}},"text":"i"},
			{"text":"x\ny"},
			{"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":1}},"text":"z"}
		]`, "x\nz"},
	} {
		got, err := applyDocumentChanges([]byte(tc.original), json.RawMessage(tc.changes), 100, false)
		if err != nil || string(got) != tc.want {
			t.Fatalf("editing %q: got %q, want %q (%v)", tc.original, got, tc.want, err)
		}
	}
}

func BenchmarkDocumentInsertion1MiB(b *testing.B) {
	const line = "let a = 0; // x\n"
	original := bytes.Repeat([]byte(line), 1<<16)
	for _, row := range []int{3, 65535} {
		b.Run(fmt.Sprintf("row=%d", row), func(b *testing.B) {
			pos := Position{row, 8}
			raw, err := json.Marshal([]map[string]any{{"range": Range{Start: pos, End: pos}, "text": "1"}})
			if err != nil {
				b.Fatal(err)
			}
			start := row*len(line) + 8
			b.ReportAllocs()
			for b.Loop() {
				got, err := applyDocumentChanges(original, raw, len(original)+1, false)
				if err != nil || len(got) != len(original)+1 || got[start] != '1' || got[start+1] != '0' || original[start] != '0' {
					b.Fatalf("insertion at row %d: length %d, error %v", row, len(got), err)
				}
			}
		})
	}
}
