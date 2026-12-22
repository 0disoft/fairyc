package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestV433MigrationReview(t *testing.T) {
	root := boundaryProject(t, "v3")
	const src = "use std.bytes as bytes\nexport answer() -> i32 { b := bytes.empty()\n return 77 }\nexport other() -> i32 { return answer() }\n"
	putBoundary(t, root, src)
	run := func(tail ...string) (int, string, string) {
		return runForTest(append(strings.Fields("migrate --from 3 --to 4"), tail...), root)
	}
	original := remoteTree(t, root)
	if code, _, msg := run("--write"); code != ExitSourceDiagnostics || !strings.Contains(msg, "E7103") {
		t.Fatal(code, msg)
	}
	var plan effectMigration
	for range 2 {
		code, out, msg := run("--plan-effects", "--json")
		var next effectMigration
		if code != 0 || msg != "" || json.Unmarshal([]byte(out), &next) != nil || next.Schema != "fairyc.migration-effects/v1" || len(next.Changes) != 2 || len(next.Digest) != 64 || plan.Digest != "" && !reflect.DeepEqual(next, plan) {
			t.Fatal(code, out, msg)
		}
		plan = next
	}
	for i, name := range []string{"answer", "other"} {
		c := plan.Changes[i]
		if c.File != "src/main.fy" || c.Offset != strings.Index(src, "export "+name) || c.Function != "$p1::main::"+name || c.Insert != "@effects(alloc)\n" || len(c.Effects) != 1 || c.Effects[0] != "alloc" {
			t.Fatal(c)
		}
	}
	if !reflect.DeepEqual(original, remoteTree(t, root)) {
		t.Fatal("preview modified workspace")
	}
	putBoundary(t, root, src+"// changed after review\n")
	changed := remoteTree(t, root)
	if code, _, msg := run("--write", "--accept-effects", plan.Digest); code == 0 || !strings.Contains(msg, "plan mismatch") || !reflect.DeepEqual(changed, remoteTree(t, root)) {
		t.Fatal(code, msg)
	}
	putBoundary(t, root, src)
	if code, _, msg := run("--write", "--accept-effects", plan.Digest); code != 0 {
		t.Fatal(code, msg)
	}
	for path, want := range map[string]string{"src/main.fy": strings.ReplaceAll(src, "export ", "@effects(alloc)\nexport "), ".fairyc-v3-backup/src/main.fy": src} {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(data) != want {
			t.Fatal(path, err, string(data))
		}
	}
	if code, _, msg := runForTest([]string{"check", "--locked"}, root); code != 0 {
		t.Fatal(code, msg)
	}
}

func TestV433MigrationDoesNotGrantUnneededEffects(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, "export answer() -> i32 { return 42 }\n")
	before := remoteTree(t, root)
	code, out, msg := runForTest(strings.Fields("migrate --from 3 --to 4 --plan-effects --json"), root)
	if code == 0 || out != "" || !strings.Contains(msg, "no automatic effect additions") || !reflect.DeepEqual(before, remoteTree(t, root)) {
		t.Fatal(code, out, msg)
	}
}
