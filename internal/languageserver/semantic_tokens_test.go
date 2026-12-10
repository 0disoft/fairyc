package languageserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

func TestSemanticTokensUseCurrentUTF16Positions(t *testing.T) {
	root, filename := editorFixture(t)
	uri := fileURI(filename)
	var out bytes.Buffer
	s := server{out: &out, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})
	if !bytes.Contains(editorResult(t, &out), []byte(`"semanticTokensProvider":{"full":true`)) {
		t.Fatal("semantic token capability missing")
	}
	input := "module main;\r\nconst i32 ANSWER = 42;\r\nfn i32 read(i32 value) { /* 😀 */ return value + ANSWER; }\r\n"
	send(t, &s, 0, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "version": 1, "languageId": "fairyc", "text": input,
	}})
	query := func() []int {
		t.Helper()
		out.Reset()
		send(t, &s, 2, "textDocument/semanticTokens/full", map[string]any{"textDocument": documentID{URI: uri}})
		var tokens semanticTokens
		if err := json.Unmarshal(editorResult(t, &out), &tokens); err != nil || tokens.Data == nil || len(tokens.Data)%5 != 0 {
			t.Fatalf("invalid token response: %s (%v)", &out, err)
		}
		return tokens.Data
	}
	data := query()
	position := Position{}
	got := map[Position][3]int{}
	for i := 0; i < len(data); i += 5 {
		if data[i] != 0 {
			position.Character = 0
		}
		position.Line += data[i]
		position.Character += data[i+1]
		got[position] = [3]int{data[i+2], data[i+3], data[i+4]}
	}
	for _, want := range []struct {
		word string
		last bool
		kind tokenKind
		mods int
	}{
		{"ANSWER", false, tokenVariable, tokenDeclaration | tokenReadonly},
		{"read", false, tokenFunction, tokenDeclaration},
		{"value", false, tokenParameter, tokenDeclaration},
		{"value", true, tokenParameter, 0},
		{"ANSWER", true, tokenVariable, tokenReadonly},
	} {
		offset := strings.Index(input, want.word)
		if want.last {
			offset = strings.LastIndex(input, want.word)
		}
		pos := bytePosition([]byte(input), offset)
		if token := got[pos]; token != [3]int{len(want.word), int(want.kind), want.mods} {
			t.Fatalf("%q at %+v has token %+v", want.word, pos, token)
		}
	}
	if len(got) != 5 {
		t.Fatalf("unexpected tokens: %+v", got)
	}
	send(t, &s, 0, "textDocument/didChange", map[string]any{
		"textDocument":   documentID{URI: uri, Version: 2},
		"contentChanges": []map[string]string{{"text": strings.Replace(input, "return value", "return missing", 1)}},
	})
	if tokens := query(); len(tokens) != 0 {
		t.Fatalf("stale tokens after unsaved edit: %v", tokens)
	}
}

func TestFileResolutionRunsPreservePhysicalFileOrder(t *testing.T) {
	view := &analysis{files: map[sourceKey]sourceView{
		{1, "source.fy"}: {Path: "shared.fy"},
		{2, "source.fy"}: {Path: "other.fy"},
		{3, "source.fy"}: {Path: "shared.fy"},
	}}
	for _, pkg := range []hir.PackageID{1, 1, 2, 3, 1} {
		view.result.Resolutions = append(view.result.Resolutions, semantic.Resolution{
			Use: hir.Span{Package: pkg, Source: "source.fy", StartByte: len(view.result.Resolutions)},
		})
	}
	if _, err := view.fileResolutionRuns("shared.fy", func() error { return context.Canceled }); err != context.Canceled || view.resolutionRuns != nil {
		t.Fatalf("canceled indexing published a result: %v", err)
	}
	runs, err := view.fileResolutionRuns("shared.fy", func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	var offsets []int
	for _, run := range runs {
		for _, resolution := range run {
			offsets = append(offsets, resolution.Use.StartByte)
		}
	}
	if !slices.Equal(offsets, []int{0, 1, 3, 4}) {
		t.Fatalf("got offsets %v", offsets)
	}
}

func BenchmarkSemanticTokensWorkspace(b *testing.B) {
	const usesPerFile = 256
	for _, fileCount := range []int{1, 256} {
		b.Run(fmt.Sprintf("%d-files", fileCount), func(b *testing.B) {
			text := []byte(strings.Repeat("value\n", usesPerFile))
			view := &analysis{clean: true, files: make(map[sourceKey]sourceView, fileCount)}
			view.result.Resolutions = make([]semantic.Resolution, 0, fileCount*usesPerFile)
			for file := range fileCount {
				path := fmt.Sprintf("file-%03d.fy", file)
				view.files[sourceKey{1, path}] = sourceView{Path: path, Module: &ast.Module{}, Text: text}
				for i := range usesPerFile {
					start := i * len("value\n")
					view.result.Resolutions = append(view.result.Resolutions, semantic.Resolution{
						Use:    hir.Span{Package: 1, Source: path, StartByte: start, EndByte: start + len("value")},
						Target: semantic.SymbolCoordinate{Kind: "local", Name: "value"},
					})
				}
			}
			d := &document{Path: "file-000.fy", Text: text, View: view}
			s := &server{ctx: b.Context()}
			b.ReportAllocs()
			for b.Loop() {
				tokens, err := s.semanticTokens(d)
				if err != nil || len(tokens.Data) != usesPerFile*5 {
					b.Fatalf("got %d fields: %v", len(tokens.Data), err)
				}
			}
		})
	}
}
