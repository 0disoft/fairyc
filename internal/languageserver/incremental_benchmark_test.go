package languageserver

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func BenchmarkEditorLargeBodyEdit(b *testing.B) {
	benchmarkEditorBodyEdits(b, false, true, false)
}

func BenchmarkEditorMultiFileBodyEdit(b *testing.B) {
	b.Run("incremental", func(b *testing.B) { benchmarkEditorBodyEdits(b, true, true, false) })
	b.Run("full", func(b *testing.B) { benchmarkEditorBodyEdits(b, true, false, false) })
}

func BenchmarkEditorGenericBodyEdit(b *testing.B) {
	b.Run("incremental", func(b *testing.B) { benchmarkEditorBodyEdits(b, false, true, true) })
	b.Run("full", func(b *testing.B) { benchmarkEditorBodyEdits(b, false, false, true) })
}

func benchmarkEditorBodyEdits(b *testing.B, multiFile, incremental, generic bool) {
	benchmarkModuleEdits(b, multiFile, incremental, generic, 0)
}

func BenchmarkEditorDisconnectedGenerics(b *testing.B) {
	benchmarkModuleEdits(b, false, true, false, 15)
}

func benchmarkModuleEdits(b *testing.B, multiFile, incremental, generic bool, genericPeers int) {
	benchmarkProjectEdit(b, multiFile, incremental, generic, genericPeers, 16, 48, false)
}
func BenchmarkEditorThousandFiles(b *testing.B) {
	for _, kind := range []string{"body", "private"} {
		b.Run(kind, func(b *testing.B) { benchmarkProjectEdit(b, false, true, false, 0, 999, 1, kind == "private") })
	}
}
func benchmarkProjectEdit(b *testing.B, multiFile, incremental, generic bool, genericPeers, peers, functions int, private bool) {
	root := b.TempDir()
	path := filepath.Join(root, "src", "main.fy")
	writeProjectRootFile(b, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.large", "large", "src", ""))
	for module := range peers {
		name := fmt.Sprintf("m%02d", module)
		var source strings.Builder
		fmt.Fprintf(&source, "module %s;\n", name)
		if module < genericPeers {
			source.WriteString("fn T identity<T>(T x){return x;} fn i32 apply(){return identity<i32>(42); }\n")
		}
		for function := range functions {
			fmt.Fprintf(&source, "fn i32 f%d(i32 x) { let i32 y = (x + %d) * 3; return y - x; }\n", function, function)
		}
		writeProjectRootFile(b, filepath.Join(root, "src", name+".fy"), source.String())
	}
	original := "module main; fn i32 main() { return 42; }"
	changed := "module main; fn i32 main() { let i32 v = 40 + 2; return v; }"
	if private {
		changed = original + " fn i32 extra(){ return 7; }"
	}
	if generic {
		original = "module main; fn T identity<T>(T value) { return value; } fn i32 main() { return identity<i32>(42); }"
		changed = strings.Replace(original, "return value;", "let T x = value; return x;", 1)
	}
	var helper *document
	const helperOriginal = "module helper; pub fn i32 value() { return 40; }"
	const helperChanged = "module helper; pub fn i32 value() { return 41; }"
	if multiFile {
		helperPath := filepath.Join(root, "src", "helper.fy")
		writeProjectRootFile(b, helperPath, helperOriginal)
		helper = &document{URI: fileURI(helperPath), Path: helperPath, Text: []byte(helperOriginal), Version: 1}
		original = "module main; import helper as helper; fn i32 main() { return helper::value() + 2; }"
		changed = strings.Replace(original, " + 2", " + 3", 1)
	}
	writeProjectRootFile(b, path, original)
	doc := &document{URI: fileURI(path), Path: path, Text: []byte(original), Version: 1}
	docs := map[string]*document{doc.URI: doc}
	if helper != nil {
		docs[helper.URI] = helper
	}
	options := analysisOptions{sourceLimit: 8 << 20}
	ctx := context.Background()
	view, err := analyzeDocument(ctx, doc, root, docs, options)
	if err != nil || !view.clean {
		b.Fatalf("initial analysis is not clean: %v", err)
	}
	b.ReportAllocs()
	var samples []time.Duration
	for b.Loop() {
		// Both modes retain the same syntax state. Only the incremental mode
		// uses the previous view's semantic facts.
		doc.LastClean = view
		if incremental {
			doc.View = view
		}
		next, helperNext := original, helperOriginal
		if doc.Version%2 != 0 {
			next, helperNext = changed, helperChanged
		}
		doc.Text = []byte(next)
		doc.Version++
		if helper != nil {
			helper.Text = []byte(helperNext)
			helper.Version++
		}
		start := time.Now()
		view, err = analyzeDocument(ctx, doc, root, docs, options)
		samples = append(samples, time.Since(start))
		if err != nil || !view.clean {
			b.Fatalf("edited analysis is not clean: %v", err)
		}
		if incremental && view.moduleGraph == nil {
			b.Fatal("unexpected full check")
		}
	}
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(95*len(samples)+99)/100-1].Microseconds())/1000, "p95-ms")
}
