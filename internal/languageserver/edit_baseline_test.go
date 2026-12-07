package languageserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Measure a full didChange handler, including publication, using the existing
// message codec. The transport and editor process are outside the clock.
func TestLocalEditDiagnosticBaseline(t *testing.T) {
	if os.Getenv("FAIRYC_LOCAL_BASELINE") != "1" {
		t.Skip("set FAIRYC_LOCAL_BASELINE=1 to collect diagnostic timings")
	}
	for _, roots := range []int{1, 2} {
		t.Run(fmt.Sprintf("%d-root", roots), func(t *testing.T) {
			var output bytes.Buffer
			s := server{out: &output, docs: make(map[string]*document)}
			var folders []map[string]string
			var uris []string
			for index := range roots {
				root, filename := editorFixture(t)
				folders = append(folders, map[string]string{"uri": fileURI(root), "name": fmt.Sprintf("project-%d", index)})
				uris = append(uris, fileURI(filename))
				for n := range 16 {
					name := fmt.Sprintf("m%d", n)
					writeProjectRootFile(t, filepath.Join(root, "src", name+".fy"),
						fmt.Sprintf("module %s; pub fn i32 value() { return %d; }", name, n))
				}
			}
			send(t, &s, 1, "initialize", map[string]any{"workspaceFolders": folders})
			text := func(result int) string {
				return fmt.Sprintf("module main; import m0 as m0; fn i32 main() { return m0::value() + %d; }", result)
			}
			for _, uri := range uris {
				send(t, &s, 0, "textDocument/didOpen", map[string]any{
					"textDocument": map[string]any{"uri": uri, "version": 1, "languageId": "fairyc", "text": text(0)},
				})
			}
			const sampleCount = 40
			samples := make([]int64, 0, sampleCount)
			for version := 2; version <= sampleCount+1; version++ {
				output.Reset()
				params := map[string]any{
					"textDocument":   documentID{URI: uris[0], Version: version},
					"contentChanges": []map[string]string{{"text": text(version)}},
				}
				start := time.Now()
				send(t, &s, 0, "textDocument/didChange", params)
				samples = append(samples, time.Since(start).Nanoseconds())
				reader := bufio.NewReader(&output)
				matched := false
				for output.Len() > 0 || reader.Buffered() > 0 {
					message, err := readMessage(reader)
					if err != nil || message.Method != "textDocument/publishDiagnostics" {
						t.Fatalf("unexpected reply: %+v, %v", message, err)
					}
					var diagnostics struct {
						URI         string          `json:"uri"`
						Version     int             `json:"version"`
						Diagnostics []lspDiagnostic `json:"diagnostics"`
					}
					if err := json.Unmarshal(message.Params, &diagnostics); err != nil || len(diagnostics.Diagnostics) != 0 {
						t.Fatalf("unexpected diagnostic payload %s: %v", message.Params, err)
					}
					if diagnostics.URI == uris[0] {
						matched = diagnostics.Version == version
					}
				}
				if !matched {
					t.Fatalf("missing diagnostics for edit version %d", version)
				}
			}
			sorted := slices.Clone(samples)
			slices.Sort(sorted)
			report, err := json.Marshal(struct {
				Schema   string  `json:"schema"`
				Roots    int     `json:"roots"`
				P95NS    int64   `json:"p95_ns"`
				SampleNS []int64 `json:"samples_ns"`
			}{"fairyc.local-edit-diagnostic-baseline/v1", roots, sorted[(95*len(sorted)+99)/100-1], samples})
			if err != nil {
				t.Fatal(err)
			}
			t.Log(string(report))
		})
	}
}
