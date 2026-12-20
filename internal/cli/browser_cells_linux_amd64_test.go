package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestV311CellHeader(t *testing.T) {
	header, err := filepath.Abs("../cbackend/abi5_cells.h")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"ffi-check", "main", "--header", header, "--ownership-report", "--strict", "--json"}
	if code, out, msg := runForTest(args, cellFixture(t)); code != 0 || msg != "" || !strings.Contains(out, `"status":"verified"`) || strings.Count(out, `"ownership":"scalar"`) != 4 {
		t.Fatal(code, out, msg)
	}
}
