package languageserver

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func BenchmarkMemberCompletionWorkspace(b *testing.B) {
	for _, count := range []int{1, 64} {
		b.Run(fmt.Sprintf("modules_%d", count), func(b *testing.B) {
			root := b.TempDir()
			path := filepath.Join(root, "src", "main.fy")
			const text = "module main; struct Point { i32 column; i32 row; } fn i32 read(ref Point point) { return point.column; }"
			writeProjectRootFile(b, filepath.Join(root, "fairy.toml"), projectRootManifest("test.editor.member-workspace", "member-workspace", "src", ""))
			writeProjectRootFile(b, path, text)
			for i := range count {
				module := fmt.Sprintf("support%03d", i)
				var source strings.Builder
				fmt.Fprintf(&source, "module %s;\n", module)
				for fn := range 32 {
					fmt.Fprintf(&source, "fn i32 work%d(i32 x) { let i32 y = (x + %d) * 3; return y - x; }\n", fn, fn)
				}
				writeProjectRootFile(b, filepath.Join(root, "src", module+".fy"), source.String())
			}
			doc := &document{URI: fileURI(path), Path: path, Text: []byte(text), Version: 1}
			s := &server{docs: map[string]*document{doc.URI: doc}}
			doc.View = s.analyze(doc, root)
			if !doc.View.clean {
				b.Fatalf("invalid workspace: %v", doc.View.diagnostics)
			}
			offset := strings.Index(text, "point.column") + len("point.")
			want := []Completion{{"column", 5, "field"}, {"row", 5, "field"}}
			b.ReportAllocs()
			for b.Loop() {
				if got := s.completion(doc, offset); !slices.Equal(got, want) {
					b.Fatalf("member completion = %v, want %v", got, want)
				}
			}
		})
	}
}
