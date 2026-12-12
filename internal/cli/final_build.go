package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type stableBuildState struct {
	phases buildPhases
	cache  *cdriver.FinalBuild
	hit    bool
}

// Resolve and validate the workspace and lock on every invocation. Only
// generated-only development builds may skip lowering and native publication.
func (s *stableBuildState) lookup(w workspaceloader.Workspace, lockState string, lock *[sha256.Size]byte, native cdriver.NativeTarget, opt workspaceTargetOptions, policy workspaceCompilePolicy) compiledNativeWorkspace {
	if opt.control.Lock != nil || opt.targetID != target.X8664LinuxGNU || opt.profile != cdriver.LowProfile || policy.debugSources != nil || opt.verifyNative || opt.control.CompileTimeout != 0 || opt.control.LinkTimeout != 0 {
		return compiledNativeWorkspace{}
	}
	if _, err := os.Lstat(filepath.Join(w.Root, linuxbuild.FileName)); !os.IsNotExist(err) {
		return compiledNativeWorkspace{}
	}
	root, ok := w.Package(".")
	if !ok {
		return compiledNativeWorkspace{}
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%q %x %t %t\n", w.Root, *lock, opt.locked, policy.reuseCheckedMIR)
	for _, p := range w.Packages {
		fmt.Fprintf(hash, "%q %q %q %q %s %x\n", p.Path, p.SourceKind, p.SDKIdentity, p.RuntimeABI, p.Digest.String(), p.ManifestDigest)
	}
	var image cdriver.NativeArtifact
	s.cache, image, s.phases.Artifact = cdriver.LookupFinalBuild(w.Root, root.Manifest.Package.Name, hash.Sum(nil), lockState == "updated")
	if image.Bytes == nil {
		return compiledNativeWorkspace{}
	}
	s.hit = true
	out := compiledNativeWorkspace{rootPackageName: root.Manifest.Package.Name, lockState: lockState, nativeCompilation: nativeCompilation{artifact: image, target: native}}
	if policy.captureBuildInputs {
		out.inputs = verifiedWorkspaceBuildInputs(w, *lock)
		out.inputs.NativeInputs = describeWorkspaceNativeInputs(opt)
	}
	return out
}
