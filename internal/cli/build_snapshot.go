package cli

import (
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type inputImpact struct {
	Kind            string   `json:"kind"`
	Files           []string `json:"files,omitempty"`
	FilesTotal      *int     `json:"files_total,omitempty"`
	FilesOmitted    *int     `json:"files_omitted,omitempty"`
	Stage           string   `json:"stage"`
	ReuseCandidates []string `json:"reuse_candidates"`
}

// Count observed file identities before compacting display labels.
func (impact *inputImpact) setFiles(names []string) {
	if len(names) == 0 {
		return
	}
	total := len(names)
	slices.Sort(names)
	names = slices.Compact(names)
	impact.Files = names[:min(len(names), 16)]
	omitted := total - len(impact.Files)
	impact.FilesTotal = &total
	impact.FilesOmitted = &omitted
}

type inputComparison struct {
	Impacts []inputImpact `json:"impacts,omitempty"`
	Status  string        `json:"status"`
	Changed []string      `json:"changed"`
}

type buildSnapshot map[string][32]byte

func writePackageIdentity(out io.Writer, p workspaceloader.Package) {
	fmt.Fprintf(out, "%q %q %q %q %s %x\n", p.Path, p.SourceKind, p.SDKIdentity, p.RuntimeABI, p.Digest.String(), p.ManifestDigest)
}

func snapshotBuild(w workspaceloader.Workspace, opt workspaceTargetOptions, policy workspaceCompilePolicy, native workspaceNativeInputs, lock [32]byte) buildSnapshot {
	root, deps, sdk := sha256.New(), sha256.New(), sha256.New()
	result := buildSnapshot{}
	for _, p := range w.Packages {
		kind := "dependencies"
		h := deps
		if p.Path == "." {
			kind = "source"
			h = root
		} else if p.SourceKind == workspaceloader.SourceKindSDK {
			kind = "sdk"
			h = sdk
		}
		writePackageIdentity(h, p)
		if kind != "sdk" {
			result[kind+"/"+p.Path+"/fairy.toml"] = p.ManifestDigest
			for _, src := range p.Sources {
				if len(result) >= 512 {
					break
				}
				if !src.Test {
					result[kind+"/"+p.Path+"/"+src.Path] = sha256.Sum256(src.Bytes)
				}
			}
		}
	}
	for _, file := range native.Files {
		result["native_inputs/"+file.Path] = sha256.Sum256([]byte(file.SHA256))
	}
	maps.Copy(result, buildSnapshot{
		"lock":          lock,
		"source":        [32]byte(root.Sum(nil)),
		"dependencies":  [32]byte(deps.Sum(nil)),
		"sdk":           [32]byte(sdk.Sum(nil)),
		"native_inputs": sha256.Sum256([]byte(fmt.Sprintf("%q", native))),
		"options":       sha256.Sum256([]byte(fmt.Sprintf("%s %t %t", nativeKey(opt, policy), opt.locked, policy.reuseCheckedMIR))),
	})
	return result
}

func (s buildSnapshot) compare(root string, cache *cdriver.FinalBuild, tc cdriver.Toolchain) *inputComparison {
	files := map[string][]string{}
	changed, known := cache.CompareBuildInputs(root, tc, s, files)
	if !known {
		return nil
	}
	result := &inputComparison{Status: "unchanged", Changed: changed}
	if len(changed) > 0 {
		result.Status = "changed"
		for _, kind := range changed {
			impact := inputImpact{Kind: kind, Stage: "frontend", ReuseCandidates: []string{}}
			impact.setFiles(files[kind])
			switch kind {
			case "headers", "native_inputs", "toolchain", "options":
				impact.Stage = "native"
				impact.ReuseCandidates = []string{"checked_mir"}
			case "source", "dependencies":
				impact.ReuseCandidates = []string{"unaffected_packages", "unchanged_objects"}
			case "lock":
				impact.Stage = "prepare"
			}
			result.Impacts = append(result.Impacts, impact)
		}
	}
	return result
}
