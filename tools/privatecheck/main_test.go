package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func reject(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected rejection")
		}
	}()
	f()
}
func TestClosure(t *testing.T) {
	t.Chdir("../..")
	out, e := os.MkdirTemp(".cache", "privatecheck-")
	if os.IsNotExist(e) {
		check(os.MkdirAll(".cache", 0755))
		out, e = os.MkdirTemp(".cache", "privatecheck-")
	}
	check(e)
	defer os.RemoveAll(out)
	w := work{out: abs(out), result: obj{}, module: "native_runtime_assets", names: []string{"matches_complete_go_runtime_bytes_and_admission", "rejects_tampered_reordered_truncated_and_extended_assets"}}
	paths := w.wrapper()
	if !slices.Contains(paths, abs(project+"/src/native_runtime_assets.fy")) || !slices.Contains(paths, abs("internal/sdkstdlib/sources/std/fs.fy")) {
		t.Fatal(paths)
	}
	text := string(read(paths[0]))
	if !strings.HasPrefix(text, "module main;") || strings.Contains(text, "@test") || !strings.HasSuffix(text, "@effects(filesystem,console) fn i32 main(){"+strings.Join(w.names, "();")+"();return 0;}\n") {
		t.Fatal("entry")
	}
	w.names = w.names[:1]
	reject(t, func() { w.wrapper() })
	w.subset = true
	w.wrapper()
	w.names = []string{"missing"}
	reject(t, func() { w.wrapper() })
}
func TestKeyLedger(t *testing.T) {
	b := []byte("FYCKOUT1")
	number := func(n int) { b = binary.BigEndian.AppendUint64(b, uint64(n)) }
	field := func(s string) { number(len(s)); b = append(b, s...) }
	compiler := identityPrefix + strings.Repeat("a", 64)
	field(compiler)
	number(1)
	field("case")
	number(1)
	field("fypi1-sha256-" + strings.Repeat("1", 64))
	field("fypc1-sha256-" + strings.Repeat("2", 64))
	for _, s := range []string{"fycache5-sha256-", "fycacheg0-sha256-"} {
		field(compiler)
		field(s + digest([]byte(compiler)))
	}
	if keys(b, compiler)["packages"] != 1 {
		t.Fatal("ledger count")
	}
	reject(t, func() { keys(b, compiler+"wrong") })
	reject(t, func() { keys(append(bytes.Clone(b), 0), compiler) })
	b[len(b)-1] ^= 1
	reject(t, func() { keys(b, compiler) })
	reject(t, func() { lookup([]byte("FYLOOK00"), compiler) })
}
func TestInvocation(t *testing.T) {
	w := work{out: t.TempDir()}
	exe, e := os.Executable()
	check(e)
	t.Setenv("FAIRYC_PRIVATE_TEST_CHILD", "yes")
	for _, spoof := range []bool{false, true} {
		b := w.invoke(w.out, 5, []byte("fixture"), nil, spoof, exe, "-test.run=^TestChild$")
		if string(b) != "fixture" {
			t.Fatal(string(b))
		}
	}
	p := filepath.Join(w.out, "watched")
	w.snapshots = []obj{{"path": p, "snapshot": snapshot(p)}}
	write(p, nil)
	reject(t, func() { w.invoke(w.out, 5, nil, nil, false, exe, "-test.run=^TestChild$") })
}
func TestChild(t *testing.T) {
	if os.Getenv("FAIRYC_PRIVATE_TEST_CHILD") != "yes" {
		return
	}
	_, e := os.Stdout.ReadFrom(os.Stdin)
	if e != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
