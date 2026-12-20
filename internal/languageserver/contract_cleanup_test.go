//go:build amd64 && (linux || windows)

package languageserver

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cli"
)

func TestContractCleanupFromSavedReview(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"fairy.toml", "fairy.lock", "handles.json", "src/main.fy", "src/image.fy", "native/png_adapter.h"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", "libpng_resource", name))
		if err != nil {
			t.Fatal(err)
		}
		writeProjectRootFile(t, filepath.Join(root, name), string(data))
	}
	read := func(name string) string {
		b, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	header := read("native/png_adapter.h")
	next := filepath.Join(root, "next.h")
	candidate := strings.Replace(header, "image_close(void *handle)", "image_close(void *handle, int flags)", 1)
	writeProjectRootFile(t, next, candidate)
	var report, diag bytes.Buffer
	if code := cli.Run(strings.Fields("bind next.h --review --compare-header native/png_adapter.h --contracts handles.json --diff=v3 --module image --editor"), root, &report, &diag); code != 1 || diag.Len() != 0 {
		t.Fatal(code, diag.String())
	}
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	uri := fileURI(filepath.Join(root, "src/main.fy"))
	input := read("src/main.fy")
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "languageId": "fairyc", "text": input}})
	query := func(version int, stale bool) {
		t.Helper()
		out.Reset()
		send(t, &s, 2, "fairyc/contractCleanup", map[string]any{"textDocument": documentID{uri, version}, "position": bytePosition([]byte(input), strings.Index(input, "open(scenario)")), "report": json.RawMessage(report.Bytes())})
		if stale {
			if !strings.Contains(out.String(), "-32801") || strings.Contains(out.String(), "image.fy") {
				t.Fatal(out.String())
			}
			return
		}
		var locations []Location
		if err := json.Unmarshal(editorResult(t, &out), &locations); err != nil || len(locations) != 3 {
			t.Fatal(err, out.String())
		}
		if locations[0].URI != uri || locations[1].URI != uri || locations[2].URI != fileURI(filepath.Join(root, "src/image.fy")) {
			t.Fatal(locations)
		}
	}
	query(1, false)
	query(2, true)
	writeProjectRootFile(t, next, header)
	query(1, true)
	writeProjectRootFile(t, next, candidate)
	query(1, false)
	image := read("src/image.fy")
	writeProjectRootFile(t, filepath.Join(root, "src/image.fy"), "\n"+image)
	query(1, true)
	writeProjectRootFile(t, filepath.Join(root, "src/image.fy"), image)
	send(t, &s, 0, "textDocument/didChange", map[string]any{"textDocument": documentID{uri, 2}, "contentChanges": []any{map[string]any{"text": input + "\n"}}})
	query(2, true)
}
