package main

import (
	"strings"
	"testing"
)

func TestTables(t *testing.T) {
	t.Chdir("../..")
	for path, b := range map[string][]byte{dir + "linux_runtime_contract.fy": contract(), dir + "project_path_unicode_data.fy": unicodeData(read(reference))} {
		if string(b) != strings.ReplaceAll(string(read(path)), "\r\n", "\n") {
			t.Fatal(path)
		}
	}
}
