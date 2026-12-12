package cbackend

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

// DebugSources indexes local workspace bytes once. The table is private to
// emission and contains neither the original buffers nor host paths.
type DebugSources struct{ files map[string]debugSource }
type debugSource struct {
	filename string
	size     int
	starts   []int
}

func (d *DebugSources) Add(key, path string, text []byte) {
	if key == "" || !fs.ValidPath(path) || !strings.HasSuffix(path, ".fy") || strings.ContainsAny(path, "\\\x00\r\n") {
		return
	}
	// Keep directives safe even for quotes, trigraphs and non-ASCII paths.
	var name strings.Builder
	for _, b := range []byte(path) {
		if b < ' ' || b > 126 || b == '"' || b == '?' {
			fmt.Fprintf(&name, "\\%03o", b)
		} else {
			name.WriteByte(b)
		}
	}
	starts := []int{0}
	for i, b := range text {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	if d.files == nil {
		d.files = make(map[string]debugSource)
	}
	d.files[key] = debugSource{name.String(), len(text), starts}
}

const generatedLine = "#line 1 \"fairyc-generated.c\"\n"

func (d *DebugSources) directive(span hir.Span) string {
	pkg, path := span.SourceFile()
	file, ok := d.files[PackageTrapSource(pkg, path)]
	if !ok || span.StartByte < 0 || span.StartByte >= span.EndByte || span.EndByte > file.size {
		return generatedLine
	}
	line := sort.SearchInts(file.starts, span.StartByte+1)
	return fmt.Sprintf("#line %d \"%s\"\n", line, file.filename)
}

// One MIR operation can lower to several C statements. Keep each statement
// on the same source line rather than advancing into unrelated Fairy code.
func (d *DebugSources) write(output *strings.Builder, span hir.Span, code string) {
	directive := d.directive(span)
	for line := range strings.SplitAfterSeq(code, "\n") {
		if line != "" {
			output.WriteString(directive)
			output.WriteString(line)
		}
	}
}
