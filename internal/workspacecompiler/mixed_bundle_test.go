package workspacecompiler

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mircodec"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/target"
)

func TestMixedInlineBundle(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "fairy.toml"), testAnswerManifest)
	cfg := genericPersistentConfiguration(t, t.TempDir())
	cfg.Target = target.X8664LinuxGNU
	cfg.MaxArtifactBytes = 2 << 20
	cfg.Persistent.Limits.MaxEntries = 256
	cfg.Persistent.ReusePartial = true
	var imports, calls []string
	write := func(i, n int) {
		marker := ""
		if i%4 == 0 {
			marker = "@inline "
		}
		writeFile(t, filepath.Join(root, "src", fmt.Sprintf("m%d.fy", i)), fmt.Sprintf("module m%d; %spub fn i32 value(){return %d;}", i, marker, n))
	}
	for i := 0; i < 99; i++ {
		write(i, 1)
		imports = append(imports, fmt.Sprintf("import m%d as m%d;", i, i))
		calls = append(calls, fmt.Sprintf("m%d::value()", i))
	}
	writeFile(t, filepath.Join(root, "src/main.fy"), "module main; "+strings.Join(imports, " ")+" fn i32 main(){return "+strings.Join(calls, "+")+";}")
	w := loadCacheWorkspace(t, root)
	var plan BundlePlan
	capture := func(p BundlePlan) error { plan = p; return nil }
	if _, err := CheckBundleV2(ctx, w, cfg, capture); err == nil {
		t.Fatal("implicit mixed transfer")
	}
	if _, err := CheckMixedBundleV2(ctx, w, cfg, capture); err != nil {
		t.Fatal(err)
	}
	store, err := packagecache.NewNamespacedDiskStore(cfg.Persistent.Root, plan.Namespace, cfg.Persistent.Limits)
	if err != nil {
		t.Fatal(err)
	}
	records := map[BundleModule]packagecache.Record{}
	for _, m := range plan.Packages[0].Modules {
		r, ok := store.Get(m.Key)
		if !ok || m.Path == "main.fy" {
			t.Fatal(m.Path, ok)
		}
		records[m] = r
	}
	store.Close()
	if len(records) != 74 {
		t.Fatal(len(records))
	}
	seed := func(p BundlePlan) error {
		s, err := packagecache.NewNamespacedDiskStore(cfg.Persistent.Root, p.Namespace, cfg.Persistent.Limits)
		if err != nil {
			return err
		}
		defer s.Close()
		batch := s.BeginBatch()
		defer batch.Close()
		for _, m := range p.Packages[0].Modules {
			if r, ok := records[m]; ok {
				if err := batch.Put(r); err != nil {
					return err
				}
			}
		}
		return batch.Close()
	}
	check := func(want int32, hits int, measure bool) {
		t.Helper()
		w := loadCacheWorkspace(t, root)
		fresh, err := Check(w)
		if err != nil || !fresh.Verified {
			t.Fatal(err)
		}
		cfg.Persistent.Root = t.TempDir()
		result, err := CheckMixedBundleV2(ctx, w, cfg, seed)
		if err != nil || !result.Compiler.Verified || result.Cache.ModulesReused != hits || result.Cache.Hits != 0 || result.Cache.ReassemblyFallback || !reflect.DeepEqual(fresh.Semantic.Diagnostics, result.Compiler.Semantic.Diagnostics) {
			t.Fatal(err, result.Cache)
		}
		a, err := mircodec.Encode(fresh.MIR, 8<<20)
		if err != nil {
			t.Fatal(err)
		}
		b, err := mircodec.Encode(result.Compiler.MIR, 8<<20)
		if err != nil || !bytes.Equal(a, b) {
			t.Fatal("verified MIR differs", err)
		}
		assertWorkspaceResult(t, w, fresh, want)
		assertWorkspaceResult(t, w, result.Compiler, want)
		if !measure || os.Getenv("FAIRYC_MEASURE_MIXED_BUNDLE") != "1" {
			return
		}
		// Prime both stores once. Change only m1 on each subsequent request.
		roots := [2]string{t.TempDir(), t.TempDir()}
		cfg.Persistent.Root = roots[1]
		if err := seed(plan); err != nil {
			t.Fatal(err)
		}
		var times [2][]time.Duration
		for i := -1; i < 30; i++ {
			write(1, 10+i)
			edited := loadCacheWorkspace(t, root)
			for j := 0; j < 2; j++ {
				k := (i + j + 2) % 2
				cfg.Persistent.Root = roots[k]
				start := time.Now()
				session, e := NewSession(cfg)
				if e != nil {
					t.Fatal(e)
				}
				r, e := session.Check(edited)
				session.Close()
				elapsed := time.Since(start)
				if e != nil || !r.Compiler.Verified || r.Cache.ReassemblyFallback {
					t.Fatal(e, r.Cache)
				}
				if i >= 0 {
					// The ordinary local cache also retains main after warm-up.
					if r.Cache.ModulesReused != hits+1 {
						t.Fatal(r.Cache)
					}
					times[k] = append(times[k], elapsed)
				}
			}
		}
		write(1, 2)
		for k, values := range times {
			slices.Sort(values)
			t.Logf("%s n=30 median=%v p95=%v", []string{"local", "seeded"}[k], values[14], values[28])
		}
	}
	write(1, 2)
	check(100, 73, true)
	write(0, 3)
	check(102, 73, false)
	cfg.Target = target.X8664WindowsMSVC
	check(102, 0, false)
	cfg.Target = target.X8664LinuxGNU
	writeFile(t, filepath.Join(root, "fairy.toml"), strings.Replace(testAnswerManifest, "test.workspace-cache.answer", "test.workspace-cache.other", 1))
	check(102, 0, false)
}

func TestMixedInlineExclusions(t *testing.T) {
	for name, edit := range map[string]func(*hir.Package){
		"state layout": func(p *hir.Package) { p.StateLayouts = []hir.StateLayout{{}} },
		"transaction":  func(p *hir.Package) { p.StateTransactions = []hir.StateTransaction{{}} },
		"closure":      func(p *hir.Package) { p.Modules[0].Functions[1].ClosureTarget = &hir.ClosureTarget{} },
		"indirect": func(p *hir.Package) {
			p.Modules[0].Functions[1].Body.Tail = &hir.Expression{Kind: hir.ExpressionClosureCall}
		},
	} {
		p := hir.Package{Modules: []hir.Module{{Functions: []hir.Function{{InlineBody: "provider"}, {}}}}}
		if !mixedInlineWorkspace(p) {
			t.Fatal("ordinary inline workspace rejected")
		}
		edit(&p)
		if mixedInlineWorkspace(p) {
			t.Fatal("accepted", name)
		}
	}
}
