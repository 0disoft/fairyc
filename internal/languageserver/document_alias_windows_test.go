package languageserver

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsUnsavedSourceUnderCaseAlias(t *testing.T) {
	root, _ := editorFixture(t)
	var output bytes.Buffer
	s := server{out: &output, docs: map[string]*document{}}
	send(t, &s, 1, "initialize", map[string]any{"rootUri": fileURI(root)})

	filename := filepath.Join(root, "src", "new.fy")
	alias := filepath.Join(root, "SRC", "new.fy")
	const text = "module new; fn i32 local() { return 7; } fn i32 value() { return local(); }"
	uri := openEditRecheck(t, &s, alias, text)
	d := s.docs[uri]
	if d == nil || d.View == nil || !d.View.clean {
		t.Fatalf("new document did not receive clean analysis: %s", &output)
	}
	if definitions := s.definition(d, strings.LastIndex(text, "local")); len(definitions) != 1 || definitions[0].URI != fileURI(filename) {
		t.Fatalf("unsaved definition = %+v", definitions)
	}
	if _, err := os.Stat(filename); !os.IsNotExist(err) {
		t.Fatalf("unsaved source should not exist on disk: %v", err)
	}
}

func TestWindowsDocumentCaseAliasUnderShortWorkspacePath(t *testing.T) {
	root, filename := editorFixture(t)
	name, err := windows.UTF16PtrFromString(root)
	if err != nil {
		t.Fatal(err)
	}
	buffer := make([]uint16, len(root)+1)
	n, err := windows.GetShortPathName(name, &buffer[0], uint32(len(buffer)))
	if err != nil || n >= uint32(len(buffer)) {
		t.Fatalf("get short workspace path: length %d, error %v", n, err)
	}
	shortRoot := windows.UTF16ToString(buffer[:n])
	if strings.EqualFold(root, shortRoot) {
		t.Skip("temporary volume did not generate an 8.3 workspace ancestor")
	}
	relative, err := filepath.Rel(root, filename)
	if err != nil {
		t.Fatal(err)
	}
	checkDocumentCaseAliasOverlay(t, shortRoot, filepath.Join(shortRoot, relative))
}
