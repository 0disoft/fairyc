package cli

import (
	"crypto/sha256"
	"fmt"
	"io"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type inputComparison struct {
	Status  string   `json:"status"`
	Changed []string `json:"changed"`
}

type buildSnapshot map[string][32]byte

func writePackageIdentity(out io.Writer, p workspaceloader.Package) {
	fmt.Fprintf(out, "%q %q %q %q %s %x\n", p.Path, p.SourceKind, p.SDKIdentity, p.RuntimeABI, p.Digest.String(), p.ManifestDigest)
}

func snapshotBuild(w workspaceloader.Workspace, opt workspaceTargetOptions, policy workspaceCompilePolicy, native workspaceNativeInputs, lock [32]byte) buildSnapshot {
	root, deps, sdk := sha256.New(), sha256.New(), sha256.New()
	for _, p := range w.Packages {
		h := deps
		if p.Path == "." {
			h = root
		} else if p.SourceKind == workspaceloader.SourceKindSDK {
			h = sdk
		}
		writePackageIdentity(h, p)
	}
	return buildSnapshot{
		"lock":          lock,
		"source":        [32]byte(root.Sum(nil)),
		"dependencies":  [32]byte(deps.Sum(nil)),
		"sdk":           [32]byte(sdk.Sum(nil)),
		"native_inputs": sha256.Sum256([]byte(fmt.Sprintf("%q", native))),
		"options":       sha256.Sum256([]byte(fmt.Sprintf("%s %t %t", nativeKey(opt, policy), opt.locked, policy.reuseCheckedMIR))),
	}
}

func (s buildSnapshot) compare(root string, cache *cdriver.FinalBuild, tc cdriver.Toolchain) *inputComparison {
	changed, known := cache.CompareBuildInputs(root, tc, s)
	if !known {
		return nil
	}
	result := &inputComparison{Status: "unchanged", Changed: changed}
	if len(changed) > 0 {
		result.Status = "changed"
	}
	return result
}
