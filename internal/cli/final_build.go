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
	toolchainIssue *cdriver.FinalCacheIssue
	detailed       bool
	snapshot       buildSnapshot
	comparison     *inputComparison
	phases         buildPhases
	cache          *cdriver.FinalBuild
	hit            bool
	bypass         string
	packages       *workspacecompiler.Report
}

func imageBypass(root string, opt workspaceTargetOptions, policy workspaceCompilePolicy) string {
	switch {
	case !cdriver.StableBuildPolicy(opt.targetID, opt.compilerName).FinalImageCache:
		return "unsupported_target"
	case opt.targetID == target.X8664WindowsMSVC && opt.control.Lock == nil:
		return "msvc_requires_native_lock"
	case opt.windows != nil && len(opt.windows.RCInputs) != 0:
		return "resource_inputs"
	case opt.profile != cdriver.LowProfile && !(opt.profile == cdriver.OptimizedProfile && opt.locked && opt.control.Lock != nil):
		return "release_profile"
	case policy.debugSources != nil:
		return "debug"
	case opt.verifyNative:
		return "verify_native"
	case opt.control.CompileTimeout != 0 || opt.control.LinkTimeout != 0:
		return "explicit_deadline"
	}
	if opt.control.Lock == nil {
		if _, err := os.Lstat(filepath.Join(root, linuxbuild.FileName)); !os.IsNotExist(err) {
			return "unlocked_native_project"
		}
	}
	return ""
}

// Partition eligibility is known only after emission. Never attach a
// recorder when the earlier workspace policy bypassed image lookup.
func (s *stableBuildState) attachRecorder(plan *nativeBuildPlan, options workspaceTargetOptions) {
	if options.control.Lock != nil && s.cache != nil || options.linux == nil && (plan.options.Partitions == nil || plan.options.Partitions.Incremental) {
		plan.options.Control.Final = s.cache
		return
	}
	if s.bypass == "" {
		s.bypass = "partition_policy"
	}
	s.phases.Artifact = "ineligible"
}

// Resolve and validate the workspace and lock on every invocation. C applications require a native lock.
func (s *stableBuildState) lookup(w workspaceloader.Workspace, lockState string, lock *[sha256.Size]byte, native cdriver.NativeTarget, opt workspaceTargetOptions, policy workspaceCompilePolicy) compiledNativeWorkspace {
	s.bypass = imageBypass(w.Root, opt, policy)
	if s.bypass != "" {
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
	inputs := describeWorkspaceNativeInputs(opt)
	fmt.Fprintf(hash, "%q", inputs)
	if s.detailed {
		s.snapshot = snapshotBuild(w, opt, policy, inputs, *lock)
	}
	for _, p := range w.Packages {
		writePackageIdentity(hash, p)
	}
	var image cdriver.NativeArtifact
	s.cache, image, s.phases.Artifact, s.toolchainIssue = cdriver.LookupFinalBuild(w.Root, root.Manifest.Package.Name+native.ExecutableSuffix, hash.Sum(nil), opt.profile, lockState == "updated", opt.windows)
	if image.Bytes == nil {
		s.bypass = s.phases.Artifact
		return compiledNativeWorkspace{}
	}
	s.hit = true
	out := compiledNativeWorkspace{rootPackageName: root.Manifest.Package.Name, lockState: lockState, nativeCompilation: nativeCompilation{artifact: image, target: native}}
	if policy.captureBuildInputs {
		out.inputs = verifiedWorkspaceBuildInputs(w, *lock)
		out.inputs.NativeInputs = inputs
		if opt.control.Lock != nil {
			out.inputs.NativeSHA256 = opt.control.Lock.Expected
		}
	}
	return out
}
