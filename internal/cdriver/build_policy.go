package cdriver

import "github.com/0disoft/fairyc/internal/target"

// BuildPolicy describes stable workspace builds, independently of LLVM emission,
// object caches and whether a particular workspace has a matching lock.
type BuildPolicy struct {
	Target          target.ID `json:"target"`
	Compiler        string    `json:"compiler"`
	SourceLock      bool      `json:"sourceLock"`
	NativeLock      bool      `json:"nativeLock"`
	FinalImageCache bool      `json:"finalImageCache"`
	ReviewEvidence  bool      `json:"reviewEvidence"`
	Reason          string    `json:"reason,omitempty"`
	Suggestion      string    `json:"suggestion,omitempty"`
}

// StableBuildPolicy is side-effect free. An empty compiler selects the preferred
// driver for planning. The actual resolved driver must be checked again.
func StableBuildPolicy(id target.ID, compiler string) BuildPolicy {
	p := BuildPolicy{Target: id, Compiler: compiler, SourceLock: true}
	if compiler == "" {
		if native, ok := LookupNativeTarget(id); ok && len(native.Compilers) > 0 {
			p.Compiler = native.Compilers[0]
		}
	}
	switch id {
	case target.X8664LinuxGNU:
		if p.Compiler == "gcc" {
			p.NativeLock = true
			p.FinalImageCache = true
			p.ReviewEvidence = true
			return p
		}
	case target.X8664WindowsMSVC:
		if p.Compiler == "" {
			p.Compiler = "msvc"
		}
		if p.Compiler == "msvc" {
			p.FinalImageCache = true
			p.NativeLock = true
			p.ReviewEvidence = true
			return p
		}
	}
	p.Reason = "requires-linux-amd64-gcc-or-windows-amd64-msvc"
	p.Suggestion = "fairyc check --locked"
	return p
}

// NativeLockHint describes the alternative verification that remains available
// when native evidence is unsupported. Never recommend trusting a stale lock.
func (p BuildPolicy) NativeLockHint(sourceStatus string) string {
	if p.NativeLock {
		return ""
	}
	if sourceStatus == "missing" || sourceStatus == "stale" || sourceStatus == "invalid" {
		return "native lock requires Linux AMD64 GCC or Windows AMD64 MSVC; review sources and run fairyc lock before " + p.Suggestion
	}
	return "native lock requires Linux AMD64 GCC or Windows AMD64 MSVC; verify sources with " + p.Suggestion
}
