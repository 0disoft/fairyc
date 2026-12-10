//go:build windows && amd64

package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestCandidateCheckJSONParityWindows(t *testing.T) {
	if os.Getenv("FAIRYC_RUN_PARITY_INTEGRATION") != "1" {
		t.Skip("set FAIRYC_RUN_PARITY_INTEGRATION=1 to build and test the authored Windows dispatcher")
	}
	root := t.TempDir()
	copyLexerFileCLIExample(t, root)
	imports := map[string]bool{
		"CloseHandle": true, "CreateFileW": true, "GetFileInformationByHandleEx": true,
		"GetFinalPathNameByHandleW": true, "GetLastError": true,
	}
	build, support := candidateParityBuildPartsWithLimit(t, root, imports, 2<<20)
	tc, err := cdriver.ResolveWindowsHostMSVC()
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := cdriver.BuildWindowsMSVCCompilerHostPartsWithStackReserve(tc, cdriver.LowProfile, build.Header,
		"#include \"fy_project.h\"\n", build.Sources, support, 3*time.Minute, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, "check-json-candidate.exe")
	if err := os.WriteFile(image, artifact.Bytes, 0700); err != nil {
		t.Fatal(err)
	}
	proveCandidateCheckJSONParity(t, image)
}
