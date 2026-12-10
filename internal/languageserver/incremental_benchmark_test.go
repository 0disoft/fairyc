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
	benchmarkEditorBodyEdits(b, false, true)
}

func BenchmarkEditorMultiFileBodyEdit(b *testing.B) {
	b.Run("incremental", func(b *testing.B) { benchmarkEditorBodyEdits(b, true, true) })
	b.Run("full", func(b *testing.B) { benchmarkEditorBodyEdits(b, true, false) })
}

func benchmarkEditorBodyEdits(b *testing.B, multiFile, incremental bool) {
	root := b.TempDir()
	path := filepath.Join(root, "src", "main.fy")
	writeProjectRootFile(b, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.large", "large", "src", ""))
	for module := range 16 {
		name := fmt.Sprintf("m%02d", module)
		var source strings.Builder
		fmt.Fprintf(&source, "module %s;\n", name)
		for function := range 48 {
			fmt.Fprintf(&source, "fn i32 f%d(i32 x) { let i32 y = (x + %d) * 3; return y - x; }\n", function, function)
		}
		writeProjectRootFile(b, filepath.Join(root, "src", name+".fy"), source.String())
	}
	original := "module main; fn i32 main() { return 42; }"
	changed := "module main; fn i32 main() { let i32 v = 40 + 2; return v; }"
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
	}
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(95*len(samples)+99)/100-1].Microseconds())/1000, "p95-ms")
}
