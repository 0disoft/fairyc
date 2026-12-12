package workspacecompiler

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRebindPartial(t *testing.T) {
	root := writeCacheWorkspace(t, testAnswer42)
	cfg := genericPersistentConfiguration(t, t.TempDir())
	cfg.Persistent.ReusePartial = true
	check := func(want int32) Report {
		s, err := NewSession(cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		w := loadCacheWorkspace(t, root)
		r, err := s.Check(w)
		if err != nil || !r.Compiler.Verified {
			t.Fatal(err)
		}
		assertWorkspaceResult(t, w, r.Compiler, want)
		return r.Cache
	}
	check(42)
	writeFile(t, filepath.Join(root, "libs/answer/src/answer.fy"), strings.Replace(testAnswer42, "42", "43", 1))
	if r := check(43); r.Outcome != OutcomePartialHit || r.Stored != 1 {
		t.Fatalf("consumer reuse: %+v", r)
	}
	writeFile(t, filepath.Join(root, "src/main.fy"), strings.Replace(testRootSource, "value();", "value()+1;", 1))
	if r := check(44); r.Outcome != OutcomePartialHit || r.Stored != 1 {
		t.Fatalf("provider reuse: %+v", r)
	}
	if r := check(44); r.Outcome != OutcomeAllHit {
		t.Fatal(r)
	}
}
