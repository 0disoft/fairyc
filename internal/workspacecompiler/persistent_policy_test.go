package workspacecompiler

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

func TestReadPersistentLookupsKeepsOrderAndHonorsCancellation(t *testing.T) {
	owners := []hir.PackageID{9, 3, 2, 27, 12, 1, 6}
	got, err := readPersistentLookups(context.Background(), owners, func(id hir.PackageID) hir.PackageID { return id })
	if err != nil || !slices.Equal(got, owners) {
		t.Fatalf("lookups = %v, %v; want %v", got, err, owners)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got, err = readPersistentLookups(ctx, owners[:1], func(id hir.PackageID) hir.PackageID {
		cancel()
		return id
	})
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("canceled lookups = %v, %v", got, err)
	}
}

func TestPersistentDeferredIdentityReusesKeys(t *testing.T) {
	for _, kind := range []string{"ordinary", "generic"} {
		t.Run(kind, func(t *testing.T) {
			configuration := genericPersistentConfiguration(t, t.TempDir())
			identity, err := buildidentity.Parse(configuration.Persistent.CompilerBuild)
			if err != nil {
				t.Fatal(err)
			}
			answer, main := testAnswer42, testRootSource
			if kind == "generic" {
				answer, main = genericAnswer, genericMain
			}
			root := writeCacheWorkspace(t, answer)
			mainPath := filepath.Join(root, "src", "main.fy")
			writeFile(t, mainPath, main)
			static, err := NewSourceSession(configuration)
			if err != nil {
				t.Fatal(err)
			}
			if result, err := static.Check(loadCacheWorkspace(t, root)); err != nil || result.Cache.Stored != 2 {
				t.Fatalf("seed persistent cache: %+v, %v", result.Cache, err)
			}
			if err := static.Close(); err != nil {
				t.Fatal(err)
			}

			identityCalls := 0
			configuration.Persistent.CompilerBuild = ""
			configuration.Persistent.SkipIncompleteLookups = true
			configuration.Persistent.ResolveCompilerBuild = func() (buildidentity.Identity, error) {
				identityCalls++
				return identity, nil
			}
			reader, err := NewSourceSession(configuration)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			writeFile(t, mainPath, "module main; fn i32 main() { return unknown; }")
			if result, err := reader.Check(loadCacheWorkspace(t, root)); err != nil || result.Compiler.Verified || identityCalls != 0 {
				t.Fatalf("ineligible source resolved an executable identity: %+v, calls=%d, err=%v", result.Cache, identityCalls, err)
			}
			writeFile(t, mainPath, main)
			for range 2 {
				if result, err := reader.Check(loadCacheWorkspace(t, root)); err != nil || result.Cache.Hits != 2 || result.Cache.Lowered || identityCalls != 1 {
					t.Fatalf("deferred identity changed the cache key or repeated work: %+v, calls=%d, err=%v", result.Cache, identityCalls, err)
				}
			}
		})
	}
}

func TestPersistentIdentityFailureUsesCurrentAnalysis(t *testing.T) {
	root := writeCacheWorkspace(t, testAnswer42)
	configuration := genericPersistentConfiguration(t, t.TempDir())
	configuration.Persistent.CompilerBuild = ""
	configuration.Persistent.ResolveCompilerBuild = func() (buildidentity.Identity, error) {
		return buildidentity.Identity{}, errors.New("executable unavailable")
	}
	session, err := NewSession(configuration)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	analyze := session.analyze
	analyses := 0
	session.analyze = func(ctx context.Context, input semantic.PackageInput) (compiler.Analysis, error) {
		analyses++
		return analyze(ctx, input)
	}
	workspace := loadCacheWorkspace(t, root)
	result, err := session.Check(workspace)
	if err != nil || !result.Compiler.Verified || !result.Cache.Lowered || result.Cache.Stored != 0 || analyses != 1 {
		t.Fatalf("identity fallback: %+v, analyses=%d, err=%v", result.Cache, analyses, err)
	}
	assertWorkspaceResult(t, workspace, result.Compiler, 42)
}

func TestPersistentSelectivePublication(t *testing.T) {
	for _, fixture := range []struct{ name, answer, main string }{
		{"ordinary", testAnswer42, testRootSource}, {"generic", genericAnswer, genericMain},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			root := writeCacheWorkspace(t, fixture.answer)
			path := filepath.Join(root, "src", "main.fy")
			writeFile(t, path, fixture.main)
			configuration := genericPersistentConfiguration(t, t.TempDir())
			configuration.Persistent.SkipIncompleteLookups = true
			session, err := NewSourceSession(configuration)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			check := func() Report {
				t.Helper()
				result, err := session.Check(loadCacheWorkspace(t, root))
				if err != nil || !result.Compiler.Verified {
					t.Fatalf("%+v %v", result.Cache, err)
				}
				return result.Cache
			}
			if r := check(); r.Stored != 2 {
				t.Fatalf("cold: %+v", r)
			}
			writeFile(t, path, fixture.main+"\n")
			if r := check(); !r.Lowered || r.Misses != 1 || r.Stored != 1 || r.Uninspected != 1 {
				t.Fatalf("partial: %+v", r)
			}
			if r := check(); r.Hits != 2 || r.Lowered || r.Stored != 0 {
				t.Fatalf("warm: %+v", r)
			}
		})
	}
}
