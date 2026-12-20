package cdriver

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
)

// FinalCacheIssue contains only fixed labels, never paths or environment values.
type FinalCacheIssue struct {
	Code       string `json:"code"`
	Suggestion string `json:"suggestion"`
}

func finalGCC() (string, *FinalCacheIssue) {
	path, err := exec.LookPath("gcc")
	if errors.Is(err, exec.ErrDot) || err == nil && !filepath.IsAbs(path) {
		return "", &FinalCacheIssue{"gcc_relative_path", "Use an absolute GCC directory in PATH."}
	}
	if err != nil {
		return "", &FinalCacheIssue{"gcc_unavailable", "Check that GCC is installed and available in PATH."}
	}
	return path, gccCacheIssue(path)
}

func finalMSVC() (WindowsHostToolchain, *FinalCacheIssue) {
	tc, err := ResolveWindowsHostMSVC()
	if err != nil {
		return tc, &FinalCacheIssue{"msvc_unavailable", "Check Visual Studio C++ Build Tools and the Windows SDK."}
	}
	if !filepath.IsAbs(tc.Path) {
		return tc, &FinalCacheIssue{"msvc_relative_path", "Check that MSVC resolves to an absolute path."}
	}
	return tc, nil
}

// InspectFinalCacheToolchain checks only the host toolchain prerequisite.
func InspectFinalCacheToolchain() *FinalCacheIssue {
	if runtime.GOOS == "windows" {
		_, issue := finalMSVC()
		return issue
	}
	_, issue := finalGCC()
	return issue
}
