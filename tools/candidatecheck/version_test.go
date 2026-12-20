package main

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func rejects(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("invalid input accepted")
		}
	}()
	f()
}
func TestStamp(t *testing.T) {
	src := "module public_cli_data;\npub fn ref str help(){return \"help\";}\npub fn ref str version(){return \"old\\n\";}\n"
	valid := "Fairy C Stage 0\ncompiler: development\nsdk: sdk 1\nlanguage: lang/1\nruntime: abi/1\nrevision: unknown\nmodified: unknown\n"
	for _, s := range []string{valid, strings.Replace(valid, "development", "a\"b", 1), strings.NewReplacer("development", "v0.0.0-20261016000000-0123456789ab+dirty", "revision: unknown", "revision: 0123456789abcdef", "modified: unknown", "modified: true").Replace(valid), strings.NewReplacer("development", "v1.2.3", "revision: unknown", "revision: 0123456789abcdef", "modified: unknown", "modified: false").Replace(valid), strings.NewReplacer("compiler:", "product: 2.101.0-dev\ncompiler:", "runtime:", "default console: fairyc-language/22\nruntime:").Replace(valid)} {
		if stamp(src, s) != strings.Replace(src, "\"old\\n\"", strconv.Quote(s), 1) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"", src + src} {
		rejects(t, func() { stamp(s, valid) })
	}
	for _, s := range []string{valid + "extra\n", strings.TrimSpace(valid), strings.Replace(valid, "development", "", 1), strings.ReplaceAll(valid, "unknown", "maybe")} {
		rejects(t, func() { stamp(src, s) })
	}
}
func TestVersionState(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) { execute(dir, 30, nil, append([]string{"git"}, args...)...).want(0) }
	git("init")
	put(join(dir, "tracked"), "source")
	git("add", "tracked")
	git("-c", "user.name=Version Test", "-c", "user.email=version@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "source")
	clean := state(dir)
	if clean[1] != "" || clean[2] != "" {
		t.Fatal(clean)
	}
	p := join(dir, "untracked")
	put(p, "dirty")
	if state(dir) == clean {
		t.Fatal("dirty state")
	}
	check(os.Remove(p))
	git("tag", "v1.2.3")
	if state(dir) == clean {
		t.Fatal("tag drift")
	}
}
