package cli

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type stableBuildState struct {
	phases   buildPhases
	cache    *cdriver.FinalBuild
	hit      bool
	bypass   string
	packages *workspacecompiler.Report
}

// Resolve and validate the workspace and lock on every invocation. C applications require a native lock.
func (s *stableBuildState) lookup(w workspaceloader.Workspace, lockState string, lock *[sha256.Size]byte, native cdriver.NativeTarget, opt workspaceTargetOptions, policy workspaceCompilePolicy) compiledNativeWorkspace {
	switch {
	case opt.targetID != target.X8664LinuxGNU:
		s.bypass = "unsupported_target"
	case opt.profile != cdriver.LowProfile && !(opt.profile == cdriver.OptimizedProfile && opt.locked && opt.control.Lock != nil):
		s.bypass = "release_profile"
	case policy.debugSources != nil:
		s.bypass = "debug"
	case opt.verifyNative:
		s.bypass = "verify_native"
	case opt.control.CompileTimeout != 0 || opt.control.LinkTimeout != 0:
		s.bypass = "explicit_deadline"
	default:
		s.bypass = ""
	}
	if s.bypass != "" {
		return compiledNativeWorkspace{}
	}
	if _, err := os.Lstat(filepath.Join(w.Root, linuxbuild.FileName)); opt.control.Lock == nil && !os.IsNotExist(err) {
		s.bypass = "unlocked_native_project"
		return compiledNativeWorkspace{}
	}
	root, ok := w.Package(".")
	if !ok {
		s.bypass = "missing_root"
		return compiledNativeWorkspace{}
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%q %x %t %t\n", w.Root, *lock, opt.locked, policy.reuseCheckedMIR)
	if opt.control.Lock != nil {
		fmt.Fprintf(hash, "%x\n", opt.control.Lock.Expected)
	}
	fmt.Fprintf(hash, "%q", describeWorkspaceNativeInputs(opt))
	for _, p := range w.Packages {
		fmt.Fprintf(hash, "%q %q %q %q %s %x\n", p.Path, p.SourceKind, p.SDKIdentity, p.RuntimeABI, p.Digest.String(), p.ManifestDigest)
	}
	var image cdriver.NativeArtifact
	s.cache, image, s.phases.Artifact = cdriver.LookupFinalBuild(w.Root, root.Manifest.Package.Name, hash.Sum(nil), opt.profile, lockState == "updated")
	if image.Bytes == nil {
		s.bypass = s.phases.Artifact
		return compiledNativeWorkspace{}
	}
	s.hit = true
	out := compiledNativeWorkspace{rootPackageName: root.Manifest.Package.Name, lockState: lockState, nativeCompilation: nativeCompilation{artifact: image, target: native}}
	if policy.captureBuildInputs {
		out.inputs = verifiedWorkspaceBuildInputs(w, *lock)
		out.inputs.NativeInputs = describeWorkspaceNativeInputs(opt)
		if opt.control.Lock != nil {
			out.inputs.NativeSHA256 = opt.control.Lock.Expected
		}
	}
	return out
}
