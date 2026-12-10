package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func TestReleaseInstalledLockedWorkspace(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test an extracted release compiler")
	}
	if !filepath.IsAbs(compiler) {
		t.Fatal("FAIRYC_RELEASE_COMPILER must be an absolute executable path")
	}
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	artifact := "build/file-search" + native.ExecutableSuffix
	fixture := preview6FileSearch()
	for _, sdk := range []struct {
		name string
		lock []byte
	}{
		{"stage0.87", retainedFileSearchLock(t)},
		{"stage0.88", nil},
		{"stage0.89", fileSearchLock(t, "stage0.89")},
		{"stage0.90", fileSearchLock(t, "stage0.90")},
		{"sdk-0.1.0", fileSearchLock(t, "sdk-0.1.0")},
		{"sdk-0.2.0", fileSearchLock(t, "sdk-0.2.0")},
		{"sdk-0.3.0", fileSearchLock(t, "sdk-0.3.0")},
		{"sdk-0.4.0", fileSearchLock(t, "sdk-0.4.0")},
		{"sdk-0.5.0", fileSearchLock(t, "sdk-0.5.0")},
		{"sdk-0.6.0", fileSearchLock(t, "sdk-0.6.0")},
		{"sdk-0.7.0", fileSearchLock(t, "sdk-0.7.0")},
		{"sdk-0.8.0", fileSearchLock(t, "sdk-0.8.0")},
	} {
		t.Run(sdk.name, func(t *testing.T) {
			root := copyLockedFileSearch(t, fixture, sdk.lock)
			check := observePublicCLI(t, root, compiler, "check", "--locked")
			if check.status != 0 || check.stderr != "" || !strings.HasSuffix(check.stdout, "lock verified\n") {
				t.Fatalf("locked check: %+v", check)
			}
			semantic := observePublicCLI(t, root, compiler, "test", "--locked")
			if semantic.status != 0 || semantic.stderr != "" || !strings.HasSuffix(semantic.stdout, "test result: ok. 3 passed; 0 failed; lock verified\n") {
				t.Fatalf("locked test: %+v", semantic)
			}
			for _, profile := range []string{"development", "release"} {
				t.Run(profile, func(t *testing.T) {
					flags := []string{"--locked"}
					if profile == "release" {
						flags = append(flags, "--release")
					}
					build := publicCLIObservation{stdout: fmt.Sprintf("built: %s (%s, %s, lock verified)\n", artifact, host, profile)}
					requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, append([]string{"build"}, flags...)...), build)
					want := publicCLIObservation{stdout: "lines=4 matches=2\n"}
					product := filepath.Join(root, filepath.FromSlash(artifact))
					requirePublicCLIObservation(t, observePublicCLI(t, root, product, "sample.txt"), want)
					run := append([]string{"run"}, flags...)
					input := filepath.Join(root, "sample.txt")
					requirePublicCLIObservation(t, observePublicCLI(t, root, compiler, append(run, "--", input)...), want)
				})
			}
			requireFileSearchSourcesUnchanged(t, root, fixture)
		})
	}
}
