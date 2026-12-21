package languageserver

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/interfacereview"
)

func TestCallerReviewOverlay(t *testing.T) {
	root, file := editorFixture(t)
	manifest := filepath.Join(root, "fairy.toml")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, bytes.Replace(data, []byte("/21"), []byte("/23"), 1), 0644); err != nil {
		t.Fatal(err)
	}
	original := `@ffi_consume_success(p)
extern C dispose(p: *void) -> i32
main() -> i32 {
    p: *void = null
    return unsafe { dispose(p) }
}
`
	capture := func(text string) interfacereview.CallerEvidence {
		if err := os.WriteFile(file, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
		e, err := interfacereview.CaptureCallers(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	next := "\n\n" + strings.Replace(original, "consume_success", "consume", 1)
	current := capture(next)
	baseline := capture(original)
	cli := interfacereview.CompareCallers(baseline, current)
	if cli.Status != "incompatible" || len(cli.Decisions) != 1 {
		t.Fatal(cli)
	}
	snapshot, err := json.Marshal(baseline)
	if err != nil {
		t.Fatal(err)
	}
	uri := fileURI(file)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root), "initializationOptions": map[string]string{"fairycCallerBaseline": string(snapshot)}})
	editorResult(t, &out)
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "languageId": "fairyc", "text": original}})
	query := func(text string, version int) {
		out.Reset()
		send(t, &s, 2, "textDocument/hover", documentParams{documentID{URI: uri, Version: version}, bytePosition([]byte(text), strings.LastIndex(text, "dispose"))})
	}
	check := func(text string, version int, expected ...string) {
		t.Helper()
		query(text, version)
		var got hoverResult
		if err := json.Unmarshal(editorResult(t, &out), &got); err != nil {
			t.Fatal(err)
		}
		for _, want := range expected {
			if !strings.Contains(got.Contents.Value, want) {
				t.Fatalf("missing %s in %+v, reviews=%v diagnostics=%v", want, got, s.docs[uri].View.callerReviews, s.docs[uri].View.diagnostics)
			}
		}
	}
	change := func(text string, version int) {
		send(t, &s, 0, "textDocument/didChange", map[string]any{"textDocument": documentID{URI: uri, Version: version}, "contentChanges": []map[string]string{{"text": text}}})
	}
	check(original, 1, "[compatible]")
	change(next, 2)
	v := cli.Decisions[0]
	check(next, 2, "["+v.Status+"]", v.Path, "Before: "+v.Before, "After: "+v.After)
	query(original, 1)
	if !strings.Contains(out.String(), "-32801") {
		t.Fatal(out.String())
	}
	moved := "\n\n\n\n" + next
	change(moved, 3)
	check(moved, 3, "[incompatible]", v.Path)
	unchecked := strings.Replace(moved, "@ffi_consume(p)", "@ffi_unchecked", 1)
	change(unchecked, 4)
	check(unchecked, 4, "[manual]")
	change(original, 5)
	check(original, 5, "[compatible]")
	if now, err := os.ReadFile(file); err != nil || string(now) != original {
		t.Fatal("review modified source", err)
	}
}
