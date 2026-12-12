package languageserver

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

func editorResult(t *testing.T, out *bytes.Buffer) json.RawMessage {
	t.Helper()
	_, body, ok := bytes.Cut(out.Bytes(), []byte("\r\n\r\n"))
	var response struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if !ok || json.Unmarshal(body, &response) != nil || response.Result == nil || response.Error != nil {
		t.Fatalf("unexpected LSP response: %s", out.Bytes())
	}
	return response.Result
}

func TestHoverUsesCurrentResolvedSnapshot(t *testing.T) {
	root, filename := editorFixture(t)
	uri := fileURI(filename)
	providerURI := fileURI(filepath.Join(root, "src", "answer.fy"))
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
	var init struct {
		Capabilities struct {
			HoverProvider bool `json:"hoverProvider"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(editorResult(t, &out), &init); err != nil || !init.Capabilities.HoverProvider {
		t.Fatal("hover capability missing", err)
	}
	open := func(uri, text string) {
		send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
			"uri": uri, "version": 1, "languageId": "fairyc", "text": text,
		}})
	}
	query := func(uri, text string, offset int) *hoverResult {
		t.Helper()
		out.Reset()
		send(t, &s, 2, "textDocument/hover", documentParams{documentID{URI: uri}, bytePosition([]byte(text), offset)})
		var got *hoverResult
		if err := json.Unmarshal(editorResult(t, &out), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	provider := "module answer;\npub fn i32 value(i32 input) { return input; }\nfn i32 unused() { return 0; }\n"
	open(providerURI, provider)
	text := "module main; import answer as answer; fn i32 main() { let i32 selected = 42; /* 😀 */ return answer::value(selected); }"
	open(uri, text)
	start := strings.Index(text, "answer::value")
	wantRange := textRange([]byte(text), start, start+len("answer::value"))
	got := query(uri, text, start+len("answer::"))
	if got == nil || got.Contents != (hoverContents{"plaintext", "pub fn i32 value(i32 input)"}) || got.Range != wantRange {
		t.Fatalf("call hover = %+v, want range %+v", got, wantRange)
	}
	if got := query(uri, text, strings.LastIndex(text, "selected")); got == nil || !strings.HasSuffix(got.Contents.Value, " selected: i32") {
		t.Fatalf("local hover = %+v", got)
	}
	if got := query(providerURI, provider, strings.Index(provider, "unused")); got == nil || got.Contents.Value != "fn i32 unused()" {
		t.Fatalf("unused declaration hover = %+v", got)
	}
	if got := query(uri, text, strings.Index(text, "/*")); got != nil {
		t.Fatalf("comment hover = %+v", got)
	}

	broken := strings.Replace(provider, "return input;", "return }", 1)
	send(t, &s, 0, "textDocument/didChange", map[string]any{
		"textDocument":   documentID{URI: providerURI, Version: 2},
		"contentChanges": []map[string]string{{"text": broken}},
	})
	if got := query(uri, text, start); got != nil {
		t.Fatalf("stale hover = %+v", got)
	}
}

func TestOwnershipHover(t *testing.T) {
	const source = `module main;
 resource DB {cleanup{}}
 resource Child {cleanup{}}
 @depends_on(db) fn Child make_child(ref DB db){return Child{};}
 @closes(c) fn void finish(Child c){}
 fn void close(DB db){}
 @ffi_borrow(handle) unsafe extern C fn i32 inspect(ptr mut void handle);
 fn i32 main(){
 let DB db=DB{};
 let c=make_child(ref db);
 var ptr mut void raw=null;
 let i32 _=unsafe {inspect(raw)};
 finish(c);
 close(db);
 return 0;}`
	for _, invalid := range []bool{false, true} {
		root, filename := editorFixture(t)
		uri := fileURI(filename)
		text := source
		if invalid {
			text = strings.Replace(text, "finish(c);", "", 1)
		}
		var out bytes.Buffer
		s := server{out: &out, docs: map[string]*document{}}
		send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root), "capabilities": map[string]any{"textDocument": map[string]any{"publishDiagnostics": map[string]bool{"relatedInformation": true}}}})
		out.Reset()
		send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "languageId": "fairyc", "text": text}})
		if invalid && (!strings.Contains(out.String(), "Dependent resource acquired here") || !strings.Contains(out.String(), "Owner declared here")) {
			t.Fatal(out.String())
		}
		d := s.docs[uri]
		if d.View == nil || d.View.clean == invalid {
			t.Fatal(out.String())
		}
		check := func(token, want string) {
			t.Helper()
			got := s.hover(d, strings.LastIndex(text, token))
			if got == nil || !strings.Contains(got.Contents.Value, want) {
				t.Fatalf("%s: %+v %s", token, got, out.String())
			}
		}
		check("c=make", "c Live | depends on db")
		check("inspect(raw)", "FFI ownership: handle=borrow")
		if !invalid {
			check("c);", "depends on db | close")
			check("c);", "acquire main.fy:10")
			check("c=make", "close main.fy:13")
		} else {
			check("db);", "blocked by c")
		}
	}
}

func TestOwnershipHoverAfterReassignment(t *testing.T) {
	const text = `module main;
resource R {cleanup{}}
fn void take(R r){}
fn i32 main(){
 var R x=R{};
 take(x);
 x=R{};
 x=R{};
 return 0;
}`
	root, path := editorFixture(t)
	uri := fileURI(path)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 1, "languageId": "fairyc", "text": text}})
	got := s.hover(s.docs[uri], strings.LastIndex(text, "x=R"))
	if got == nil || !strings.Contains(got.Contents.Value, "x Live | cleanup and acquire") || !strings.Contains(got.Contents.Value, "reacquire main.fy:7\ncleanup and acquire main.fy:8\ncleanup edge main.fy:9") {
		t.Fatalf("reassignment hover: %+v", got)
	}
}

func TestHoverTypeExactSpanRange(t *testing.T) {
	use := hir.Span{Package: 2, Source: "main.fy", StartByte: 10, EndByte: 15}
	other, short, long := use, use, use
	other.Package = 1
	short.EndByte--
	long.EndByte++
	var view analysis
	view.result.Types = []semantic.TypeFact{
		{Expression: other, CanonicalType: hir.TypeBool},
		{Expression: short, CanonicalType: hir.TypeBool},
		{Expression: use, CanonicalType: hir.TypeInvalid},
		{Expression: use, CanonicalType: hir.TypeI32},
		{Expression: long, CanonicalType: hir.TypeBool},
	}
	if got := view.hoverType(use); got != "i32" {
		t.Fatal(got)
	}
	view.result.Types[2].CanonicalType = hir.TypeBool
	if got := view.hoverType(use); got != "" {
		t.Fatalf("ambiguous type: %s", got)
	}
	use.Package++
	if got := view.hoverType(use); got != "" {
		t.Fatalf("missing package: %s", got)
	}
}

func TestOwnershipHoverIncludesBothEndsOfFileRange(t *testing.T) {
	key := sourceKey{Package: 2, Path: "main.fy"}
	a := analysis{clean: true, files: map[sourceKey]sourceView{key: {Path: "main.fy", Text: []byte("a\nb\nc\n")}}}
	for pkg := range 4 {
		decl := hir.Span{Package: hir.PackageID(pkg), Source: key.Path, EndByte: 1}
		for i, action := range []string{"acquire", "borrow", "move"} {
			at := decl
			at.StartByte = 2 * i
			at.EndByte = at.StartByte + 1
			a.result.ownership = append(a.result.ownership, semantic.OwnershipUse{Declaration: decl, At: at, State: semantic.ResourceLive, Name: "x", Action: action})
		}
	}
	for index, action := range []string{"acquire", "borrow", "move"} {
		offset := index * 2
		at, detail := a.ownershipAt("main.fy", offset)
		if at.Package != key.Package || at.StartByte != offset || detail != "Ownership: x Live | "+action+"\nacquire main.fy:1\nborrow main.fy:2\nmove main.fy:3" {
			t.Fatal(at, detail)
		}
	}
}
