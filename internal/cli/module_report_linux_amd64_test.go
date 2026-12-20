package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestExplainModuleEvidence(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "test.module-evidence"
name = "module-evidence"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	writeWorkspaceFile(t, root, "src/leaf.fy", "module leaf; @inline pub fn i32 read(){return 1;}")
	writeWorkspaceFile(t, root, "src/main.fy", "module main; import leaf as leaf; fn i32 main(){return leaf::read();}")
	edit := func(n int) {
		for i := 0; i < 20; i++ {
			writeWorkspaceFile(t, root, fmt.Sprintf("src/m%d.fy", i), fmt.Sprintf("module m%d; pub fn i32 value(){return %d;}", i, n))
		}
		prepareNativeProfile(t, root)
	}
	build := func() cacheExplanation {
		t.Helper()
		code, _, diag := runForTest(strings.Fields("build --locked --cache --explain-cache=v2"), root)
		var r cacheExplanation
		if code != 0 || json.Unmarshal([]byte(diag), &r) != nil || r.Comparison == nil {
			t.Fatal(code, diag)
		}
		return r
	}
	edit(1)
	if code, _, diag := runForTest(strings.Fields("check --locked --cache"), root); code != 0 {
		t.Fatal(diag)
	}
	hit := build()
	if hit.Packages == nil || hit.Packages.ModuleReuse == nil || hit.Packages.ModuleReuse.FromPackages != 22 || hit.Packages.ModuleReuse.Lowered != 0 {
		t.Fatal(hit.Packages)
	}
	if warm := build(); warm.Image == "hit" && warm.Packages != nil {
		t.Fatal(warm)
	}
	edit(2)
	next := build()
	if next.Packages == nil || next.Packages.ModuleReuse == nil {
		t.Fatal(next)
	}
	m := next.Packages.ModuleReuse
	if m.Total != 22 || m.Candidates != 21 || m.Reused != 1 || m.Lowered != 21 || m.Reasons["fresh_body"] != 1 || m.Reasons["no_usable_record"] != 20 {
		t.Fatal(m)
	}
	if next.Image == "toolchain_bypass" {
		if next.Comparison.Status != "unknown" {
			t.Fatal(next.Comparison)
		}
		return
	}
	for _, impact := range next.Comparison.Impacts {
		if impact.Kind == "source" {
			if len(impact.Files) != 16 || impact.FilesTotal == nil || *impact.FilesTotal != 20 || impact.FilesOmitted == nil || *impact.FilesOmitted != 4 {
				t.Fatal(impact)
			}
			return
		}
	}
	t.Fatal(next.Comparison)
}
