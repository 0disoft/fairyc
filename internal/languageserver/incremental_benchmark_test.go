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
	const original = "module main; fn i32 main() { return 42; }"
	const changed = "module main; fn i32 main() { let i32 v = 40 + 2; return v; }"
	writeProjectRootFile(b, path, original)
	doc := &document{URI: fileURI(path), Path: path, Text: []byte(original), Version: 1}
	docs := map[string]*document{doc.URI: doc}
	options := analysisOptions{sourceLimit: 8 << 20}
	ctx := context.Background()
	view, err := analyzeDocument(ctx, doc, root, docs, options)
	if err != nil || !view.clean {
		b.Fatalf("initial analysis is not clean: %v", err)
	}
	doc.View = view
	b.ReportAllocs()
	var samples []time.Duration
	for b.Loop() {
		next := original
		if doc.Version%2 != 0 {
			next = changed
		}
		doc.Text = []byte(next)
		doc.Version++
		start := time.Now()
		view, err := analyzeDocument(ctx, doc, root, docs, options)
		samples = append(samples, time.Since(start))
		if err != nil || !view.clean {
			b.Fatalf("edited analysis is not clean: %v", err)
		}
		doc.View = view
	}
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(95*len(samples)+99)/100-1].Microseconds())/1000, "p95-ms")
}
