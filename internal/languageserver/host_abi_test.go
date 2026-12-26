//go:build amd64 && (linux || windows)

package languageserver

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cli"
	"github.com/0disoft/fairyc/internal/hostlibrary"
)

func TestHostABIReview(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) { t.Helper(); writeProjectRootFile(t, filepath.Join(root, path), text) }
	write("fairy.toml", "schema = \"fairyc.manifest/v1\"\n[package]\nuid = \"example.sample\"\nname = \"sample\"\nversion = \"0.1.0\"\nlanguage = \"fairyc-language/24\"\nsource = \"src\"\n")
	write("fairy.host.json", `{"schema":"fairyc.host-library/v1","profile":"cabi","sources":["host.c"],"headers":[],"imports":["offset"],"exports":["main::answer=fairy_answer"]}`)
	write("host/host.c", "int offset(int x){return x;}")
	input := "extern C offset(x: i32) -> i32\nhelper(x: i32) -> i32 { return unsafe { offset(x) } }\nexport answer(x: i32) -> i32 { return helper(x) }\n"
	write("src/main.fy", input)
	const cmd = "prepare --host-library --review-abi --json"
	run := func(extra string, ok bool) hostlibrary.Review {
		t.Helper()
		var out, diag bytes.Buffer
		code := cli.Run(strings.Fields(cmd+extra), root, &out, &diag)
		var r hostlibrary.Review
		if (code == 0) != ok || ok && json.Unmarshal(out.Bytes(), &r) != nil || !ok && out.Len() != 0 {
			t.Fatal(code, out.String(), diag.String())
		}
		return r
	}
	base := run("", true)
	var emptyOut, emptyErr bytes.Buffer
	if code := cli.Run(append(strings.Fields(cmd), "--plan-sha256", ""), root, &emptyOut, &emptyErr); code != cli.ExitBuildFailure || emptyOut.Len() != 0 || !strings.Contains(emptyErr.String(), "stale host ABI plan") {
		t.Fatal(code, emptyOut.String(), emptyErr.String())
	}
	if len(base.Functions) != 2 || base.Functions[0].Symbol != "fairy_answer" || len(base.Evidence) != 2 || base.Functions[0].Effects[0] != "host:offset" {
		t.Fatal(base)
	}
	b, _ := json.Marshal(base)
	write("build/base.json", string(b))
	const compare = " --compare-abi build/base.json"
	write("src/main.fy", "export answer(x: i32) -> i32 { return x }\n")
	if r := run(compare, true); len(r.ABI) != 1 || r.ABI[0].Symbol != "offset" || r.ABI[0].Kind != "removed" || len(r.Effects) != 2 || r.Effects[1].Effect != "unknown" || r.Effects[1].Kind != "removed" || r.Effects[0].Effect != "host:offset" || r.Effects[0].Kind != "removed" {
		t.Fatal(r)
	}
	write("src/main.fy", "export answer(x: bool) -> bool { return x }\n")
	run(compare, false)
	changed := "use std.bytes as bytes\n" + strings.Replace(strings.Replace(input, "export ", "@effects(alloc)\nexport ", 1), "return helper(x)", "b := bytes.empty()\n return helper(x)", 1)
	write("src/main.fy", changed)
	current := run(compare, true)
	if len(current.ABI) != 0 || len(current.Unverified) == 0 || len(current.Effects) < 2 || current.Effects[0].Effect != "alloc" || current.Effects[0].Kind != "added" {
		t.Fatal(current)
	}
	run(compare+" --plan-sha256 "+base.Plan, false)
	run(compare+" --plan-sha256 "+current.Plan, true)
	write("src/main.fy", strings.ReplaceAll(input, "i32", "i64"))
	if r := run(compare, true); len(r.ABI) != 2 || r.ABI[0].Kind != "changed" || len(r.Effects) != 0 {
		t.Fatal(r)
	}
	write("src/main.fy", input)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	uri := fileURI(filepath.Join(root, "src/main.fy"))
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "languageId": "fairyc", "text": input}})
	send(t, &s, 0, "textDocument/didChange", map[string]any{"textDocument": documentID{uri, 2}, "contentChanges": []any{map[string]any{"text": changed}}})
	query := func(version int, plan string, ok bool) {
		t.Helper()
		out.Reset()
		send(t, &s, 2, "fairyc/hostABI", map[string]any{"textDocument": documentID{uri, version}, "baseline": base, "planSha256": plan})
		if !ok {
			if !strings.Contains(out.String(), "-32801") {
				t.Fatal(out.String())
			}
			return
		}
		var got hostlibrary.Review
		if err := json.Unmarshal(editorResult(t, &out), &got); err != nil || !reflect.DeepEqual(current, got) {
			t.Fatal(err, got, current)
		}
	}
	out.Reset()
	send(t, &s, 2, "fairyc/hostABI", map[string]any{"textDocument": documentID{uri, 2}, "baseline": base})
	var unpinned hostlibrary.Review
	if err := json.Unmarshal(editorResult(t, &out), &unpinned); err != nil || !reflect.DeepEqual(current, unpinned) {
		t.Fatal(err, unpinned)
	}
	query(2, "", false)
	query(2, current.Plan, true)
	query(1, current.Plan, false)
	query(2, base.Plan, false)
	rejectEdit := func(path string) string {
		t.Helper()
		other := fileURI(filepath.Join(root, path))
		send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": other, "version": 1, "languageId": "fairyc", "text": "helper2() -> i32 { return 0 }\n"}})
		send(t, &s, 0, "textDocument/didChange", map[string]any{"textDocument": documentID{other, 2}, "contentChanges": []any{map[string]any{"range": Range{Position{10, 0}, Position{10, 0}}, "text": "x"}}})
		if doc := s.docs[other]; doc == nil || !doc.needsFullText {
			t.Fatal("expected rejected edit", other)
		}
		return other
	}
	rejectEdit("scratch.fy")
	out.Reset()
	send(t, &s, 2, "fairyc/hostABI", map[string]any{"textDocument": documentID{uri, 2}, "baseline": base, "planSha256": current.Plan})
	// Recovery publishes diagnostics before the request response.
	wire := out.Bytes()
	body := bytes.LastIndex(wire, []byte("\r\n\r\n"))
	var response struct {
		ID     int
		Result hostlibrary.Review
		Error  json.RawMessage
	}
	if body < 0 || json.Unmarshal(wire[body+4:], &response) != nil || response.ID != 2 || response.Error != nil || !reflect.DeepEqual(current, response.Result) {
		t.Fatalf("unrelated scratch edit changed ABI review: %s", wire)
	}
	other := rejectEdit("src/other.fy")
	out.Reset()
	send(t, &s, 2, "fairyc/hostABI", map[string]any{"textDocument": documentID{uri, 2}})
	if !strings.Contains(out.String(), "-32801") {
		t.Fatal(out.String())
	}
	send(t, &s, 0, "textDocument/didClose", map[string]any{"textDocument": documentID{other, 2}})
	query(2, current.Plan, true)
	write("host/host.c", "int offset(int x){return 0;}")
	query(2, current.Plan, false)
	write("build/base.json", strings.Replace(string(b), "fairy_answer", "fairy_other", 1))
	run(compare, false)
}
