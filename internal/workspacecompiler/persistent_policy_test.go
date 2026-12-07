package workspacecompiler

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/semantic"
)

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
