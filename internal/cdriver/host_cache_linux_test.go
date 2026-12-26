package cdriver

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestHostLinkEvidence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	store, err := openNativeObjectStore("test-host", runtimeObjectLimits())
	if err != nil {
		t.Fatal(err)
	}
	c := HostCache{store: store, tools: []string{filepath.Join(dir, "driver")}}
	defer c.Close()
	write := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("driver", "gcc")
	c.stamp, _ = finalSignature(c.tools)
	lib := filepath.Join(dir, "link.so")
	shadow := filepath.Join(dir, "shadow.so")
	write("link.so", "one")
	write("link.d", "library.so: exports.map unit0.o "+lib+"\n")
	trace := []byte("GNU ld (GNU Binutils) 2.46\nattempt to open " + shadow + " failed\nattempt to open " + lib + " succeeded\n")
	obj := []string{"unit0.o"}
	for _, bad := range [][]byte{nil, trace[:bytes.LastIndex(trace, []byte("attempt to open"))], []byte("GNU ld (GNU Binutils)\n"), append(bytes.Clone(trace), []byte("attempt to open relative.so succeeded\n")...)} {
		if _, ok := hostLinkEvidence(dir, bad, obj); ok {
			t.Fatal("accepted incomplete search evidence")
		}
	}
	if _, ok := hostLinkEvidence(dir, trace, []string{"unit0.o", "unit1.o"}); ok {
		t.Fatal("missing object in link evidence")
	}
	key := [32]byte{1}
	image := []byte("test image")
	verify := func(data []byte) bool { return bytes.Equal(data, image) }
	put := func() {
		t.Helper()
		if !c.RememberImage(key, dir, trace, obj, image) || !verify(c.Image(key, verify)) {
			t.Fatal("missing valid image")
		}
	}
	put()
	if c.Image(key, func([]byte) bool { return false }) != nil {
		t.Fatal("ignored lock rejection")
	}
	put()
	write("link.so", "different contents")
	if c.Image(key, verify) != nil {
		t.Fatal("changed library accepted")
	}
	put()
	write("shadow.so", "new library")
	if c.Image(key, verify) != nil {
		t.Fatal("new search result ignored")
	}
	if err := os.Remove(shadow); err != nil {
		t.Fatal(err)
	}
	put()
	write("driver", "different driver")
	if c.Image(key, verify) != nil {
		t.Fatal("compiler replacement ignored")
	}
}
