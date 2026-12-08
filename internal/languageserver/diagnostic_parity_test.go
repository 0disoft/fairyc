package languageserver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/0disoft/fairyc/internal/cli"
)

func TestSavedSourceDiagnosticsMatchCLI(t *testing.T) {
	for _, test := range []struct {
		name, contents, code, message string
		atEnd                         bool
	}{
		{
			name:     "missing semicolon",
			contents: "module main;\r\nfn i32 main() { /* 한글🙂 */ return 42 }\r\n",
			code:     "E0007", message: `expected ";"`, atEnd: true,
		},
		{
			name:     "argument type",
			contents: "module main;\r\nfn i32 helper(bool value) { return 0; }\r\nfn i32 main() { /* 한글🙂 */ return helper(42); }\r\n",
			code:     "E1006", message: `incompatible expected and actual types: expected "bool", got "i32"`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, filename := editorFixture(t)
			if err := os.WriteFile(filename, []byte(test.contents), 0644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := cli.Run([]string{"check", "--json"}, root, &stdout, &stderr)
			if code != cli.ExitSourceDiagnostics || stderr.Len() != 0 {
				t.Fatalf("check --json = (%d, %q, %q)", code, stdout.String(), stderr.String())
			}
			var check struct {
				SchemaVersion string
				Diagnostics   []struct {
					Code     string
					Location struct {
						Path               string
						StartByte, EndByte int
					}
				}
			}
			if err := json.Unmarshal(stdout.Bytes(), &check); err != nil {
				t.Fatal(err)
			}
			start := strings.Index(test.contents, "42")
			end := start + len("42")
			if test.atEnd {
				start = end
			}
			if check.SchemaVersion != "fairyc.check-report/v1" || len(check.Diagnostics) != 1 {
				t.Fatalf("unexpected check report: %s", &stdout)
			}
			diagnostic := check.Diagnostics[0]
			if diagnostic.Code != test.code || diagnostic.Location.Path != "src/main.fy" ||
				diagnostic.Location.StartByte != start || diagnostic.Location.EndByte != end {
				t.Fatalf("unexpected byte range: %+v", diagnostic)
			}
			stdout.Reset()
			code = cli.Run([]string{"check"}, root, &stdout, &stderr)
			if code != cli.ExitSourceDiagnostics || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.code+": "+test.message+" [bytes ") {
				t.Fatalf("check = (%d, %q, %q)", code, stdout.String(), stderr.String())
			}

			var wire bytes.Buffer
			s := server{out: &wire, docs: map[string]*document{}}
			uri := fileURI(filename)
			send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
			wire.Reset()
			send(t, &s, 0, "textDocument/didOpen", map[string]any{
				"textDocument": map[string]any{"uri": uri, "languageId": "fairyc", "version": 7, "text": test.contents},
			})
			published, err := readMessage(bufio.NewReader(&wire))
			if err != nil || published.Method != "textDocument/publishDiagnostics" {
				t.Fatalf("diagnostic notification = %+v, %v", published, err)
			}
			var notification struct {
				URI         string
				Version     int
				Diagnostics []lspDiagnostic
			}
			if err := json.Unmarshal(published.Params, &notification); err != nil {
				t.Fatal(err)
			}
			if notification.URI != uri || notification.Version != 7 || len(notification.Diagnostics) != 1 {
				t.Fatalf("unexpected diagnostic notification: %s", published.Params)
			}
			position := func(offset int) Position {
				prefix := test.contents[:offset]
				lineText := prefix[strings.LastIndexByte(prefix, '\n')+1:]
				return Position{Line: strings.Count(prefix, "\n"), Character: len(utf16.Encode([]rune(lineText)))}
			}
			want := Range{Start: position(diagnostic.Location.StartByte), End: position(diagnostic.Location.EndByte)}
			if got := notification.Diagnostics[0]; got.Code != diagnostic.Code || got.Message != test.message || got.Range != want {
				t.Fatalf("editor diagnostic = %+v, want %s %q at %+v", got, diagnostic.Code, test.message, want)
			}
		})
	}
}
