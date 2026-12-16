package sdkstdlib

import "testing"

func TestKernelSelection(t *testing.T) {
	d, e := LoadImports(NameFirstVersion, []string{"std::search", "std::text"})
	if e != nil {
		t.Fatal(e)
	}
	p := Pin{Version: NameFirstVersion, Digest: d.Digest, Files: map[string]string{}}
	for _, s := range d.Sources {
		p.Files[s.Path] = SourceHash(s.Bytes)
	}
	if len(p.Files) != 4 || p.Files["std/num.fy"] == "" || p.Files["std/bytes.fy"] == "" || !MatchesBundledDigest(p) {
		t.Fatal(p)
	}
	p.Files["std/search.fy"] = "changed"
	if MatchesBundledDigest(p) {
		t.Fatal("modified index accepted")
	}
}
