package linuxbuild

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxBuildConfig(t *testing.T) {
	const valid = `{"schema":"fairyc.linux-build/v1","sources":["native/probe.c"],"privateFunctions":["main::answer"]}`
	for _, invalid := range []string{
		strings.Replace(valid, `"native/probe.c"`, `"../probe.c"`, 1),
		strings.Replace(valid, `"native/probe.c"`, `"native/probe.c","native/probe.c"`, 1),
		strings.Replace(valid, `"main::answer"`, `"answer"`, 1),
		strings.Replace(valid, `["main::answer"]`, `null`, 1),
		strings.Replace(valid, `"sources":`, `"sources":[],"sources":`, 1),
		strings.Replace(valid, `"privateFunctions":`, `"flags":`, 1),
		valid + `{}`,
	} {
		if _, err := Parse([]byte(invalid)); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	root := t.TempDir()
	if p, err := Load(root); p != nil || err != nil {
		t.Fatalf("absent config: %v %v", p, err)
	}
	if err := os.Mkdir(filepath.Join(root, "native"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	if p, err := Load(root); p != nil || err == nil {
		t.Fatalf("missing source: %v %v", p, err)
	}
	const source = "int probe(void){return 42;}\n"
	if err := os.WriteFile(filepath.Join(root, "native", "probe.c"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(root)
	if err != nil || len(p.CInputs) != 1 || string(p.CInputs[0].Data) != source || len(p.PrivateFunctions) != 1 {
		t.Fatalf("load: %v %v", p, err)
	}
}

func TestLinuxLibraryArguments(t *testing.T) {
	const prefix = `{"schema":"fairyc.linux-build/v1","sources":["native/db.c"],"libraries":`
	config, err := Parse([]byte(prefix + `["sqlite3","m","local_support_2"]}`))
	if err != nil {
		t.Fatal(err)
	}
	args, err := config.LibraryArguments()
	if err != nil || strings.Join(args, " ") != "-lsqlite3 -lm -llocal_support_2" {
		t.Fatalf("link order: %q %v", args, err)
	}
	for _, invalid := range []string{`null`, `[null]`, `["sqlite3","sqlite3"]`, `[""]`, `["-lsqlite3"]`, `["../../lib"]`, `["m -Wl,x"]`, `["m.so"]`, `["SQLITE3"]`, `["a"],"libraries":[]`, `["` + strings.Repeat("z", 65) + `"]`} {
		if _, err := Parse([]byte(prefix + invalid + "}")); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	if _, err := (Config{Libraries: make([]string, 17)}).LibraryArguments(); err == nil || !strings.Contains(err.Error(), "at most 16") {
		t.Fatal(err)
	}
}
