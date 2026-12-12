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

func TestPartialNominalAndModule(t *testing.T) {
	const provider = `module answer;
pub struct Value {i32 number;}
pub enum State { Ready; Done; }
pub resource Handle { i32 value; cleanup{} }
pub fn i32 value(){let Value v=Value{.number=41};let State s=.Ready;let Handle h=Handle{.value=v.number};return 41;}`
	root := writeCacheWorkspace(t, provider)
	cfg := genericPersistentConfiguration(t, t.TempDir())
	cfg.Persistent.ReusePartial = true
	cfg.Persistent.Limits.MaxEntries = 32
	main := filepath.Join(root, "src/main.fy")
	other := filepath.Join(root, "src/other.fy")
	writeFile(t, main, "module main; import answer as a; import other as o; fn i32 main(){return a::value()+o::delta();}")
	writeFile(t, other, "module other; pub fn i32 delta(){return 1;}")
	check := func(want int32) Report {
		t.Helper()
		s, err := NewSession(cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		w := loadCacheWorkspace(t, root)
		r, err := s.Check(w)
		if err != nil || !r.Compiler.Verified {
			t.Fatalf("%v %v %v", err, r.Compiler.Semantic.Diagnostics, r.Compiler.Semantic.Unsupported)
		}
		assertWorkspaceResult(t, w, r.Compiler, want)
		return r.Cache
	}
	check(42)
	writeFile(t, other, "module other; pub fn i32 delta(){return 2;}")
	if r := check(43); r.Outcome != OutcomePartialHit || r.ModulesReused != 1 || r.Hits != 1 {
		t.Fatal(r)
	}
	if r := check(43); r.Outcome != OutcomeAllHit {
		t.Fatal(r)
	}
	writeFile(t, filepath.Join(root, "libs/answer/src/answer.fy"), strings.NewReplacer("i32 number;", "i32 number; i32 extra;", ".number=41", ".number=41,.extra=0").Replace(provider))
	if r := check(43); r.Hits != 0 || r.ModulesReused != 0 {
		t.Fatalf("layout change reused old consumers: %+v", r)
	}
}

func TestPartialIndependentOfSpecialBodies(t *testing.T) {
	for name, source := range map[string]string{
		"closure": strings.Replace(closureDependency, "let add=", "let fn i32(i32) add=", 1),
		"inline":  "module answer; @inline pub fn i32 value(){return 40+2;}",
	} {
		t.Run(name, func(t *testing.T) {
			root := writeCacheWorkspace(t, testAnswer42)
			cfg := genericPersistentConfiguration(t, t.TempDir())
			cfg.Persistent.ReusePartial = true
			cfg.Persistent.Limits.MaxEntries = 32
			writeFile(t, filepath.Join(root, "src/main.fy"), "module main; import special as s; import other as o; fn i32 main(){return s::value()+o::delta();}")
			writeFile(t, filepath.Join(root, "src/other.fy"), "module other; pub fn i32 delta(){return 1;}")
			check := func(src string, want int32) Report {
				t.Helper()
				writeFile(t, filepath.Join(root, "src/special.fy"), strings.Replace(src, "module answer", "module special", 1))
				s, err := NewSession(cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				w := loadCacheWorkspace(t, root)
				r, err := s.Check(w)
				if err != nil || !r.Compiler.Verified {
					t.Fatalf("%v %v %v", err, r.Compiler.Semantic.Diagnostics, r.Compiler.Semantic.Unsupported)
				}
				assertWorkspaceResult(t, w, r.Compiler, want)
				return r.Cache
			}
			check(source, 43)
			if r := check(strings.Replace(source, "40", "41", 1), 44); r.Outcome != OutcomePartialHit || r.ModulesReused != 1 || r.ReassemblyFallback {
				t.Fatal(r)
			}
		})
	}
}
