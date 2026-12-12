package cbackend

import (
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/hir"
)

func TestSourceDebugDirectives(t *testing.T) {
	var d DebugSources
	data := []byte("한\r\nx")
	d.Add(PackageTrapSource(1, "a.fy"), "src/a.fy", data)
	d.Add(PackageTrapSource(2, "a.fy"), "lib/a\"?.fy", data)
	span := hir.Span{Package: 1, Source: "a.fy", StartByte: 5, EndByte: 6}
	var out strings.Builder
	d.write(&out, span, "a;\nb;\n")
	const line = "#line 2 \"src/a.fy\"\n"
	if out.String() != line+"a;\n"+line+"b;\n" {
		t.Fatal(out.String())
	}
	span.Package = 2
	if got := d.directive(span); got != "#line 2 \"lib/a\\042\\077.fy\"\n" {
		t.Fatal(got)
	}
	span.Package = 3
	for _, name := range []string{"../a.fy", "/a.fy", "src/a\n.fy", "src/a\\b.fy"} {
		d.Add(PackageTrapSource(3, "a.fy"), name, data)
		if got := d.directive(span); got != generatedLine {
			t.Fatal(got)
		}
	}
	span.Package = 1
	span.EndByte++
	if got := d.directive(span); got != generatedLine {
		t.Fatal(got)
	}
}
