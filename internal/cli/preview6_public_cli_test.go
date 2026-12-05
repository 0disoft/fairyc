package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
)

const preview6ReleaseRevision = "740fa587075c1714bee5744090096bf511bb49c5"

type publicCLIObservation struct {
	status         int
	stdout, stderr string
}

func TestPreview6PublicCLIParity(t *testing.T) {
	baseline, candidate := os.Getenv("FAIRYC_PREVIEW6_BASELINE"), os.Getenv("FAIRYC_COMPAT_CANDIDATE")
	if baseline == "" && candidate == "" {
		t.Skip("release comparison requires FAIRYC_PREVIEW6_BASELINE and FAIRYC_COMPAT_CANDIDATE")
	}
	if !filepath.IsAbs(baseline) || !filepath.IsAbs(candidate) {
		t.Fatal("both compiler executable paths must be absolute")
	}
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	artifact := "build/file-search" + native.ExecutableSuffix

	fixture := preview6FileSearch()
	referenceDir := copyLockedFileSearch(t, fixture, nil)
	candidateDir := copyLockedFileSearch(t, fixture, nil)
	referenceVersion := observePublicCLI(t, referenceDir, baseline, "--version")
	candidateVersion := observePublicCLI(t, candidateDir, candidate, "--version")
	if referenceVersion.status != 0 || referenceVersion.stderr != "" ||
		!strings.HasSuffix(referenceVersion.stdout, "revision: "+preview6ReleaseRevision+"\nmodified: false\n") {
		t.Fatalf("expected the clean preview.6 source revision: %+v", referenceVersion)
	}
	if candidateVersion.status != 0 || candidateVersion.stderr != "" ||
		!strings.HasPrefix(candidateVersion.stdout, "Fairy C Stage 0\n") ||
		strings.Contains(candidateVersion.stdout, "revision: "+preview6ReleaseRevision+"\n") {
		t.Fatalf("expected a separate Fairy C candidate: %+v", candidateVersion)
	}

	for _, tc := range []struct {
		name, schema string
		args         []string
	}{
		{name: "check", args: []string{"check", "--locked"}},
		{name: "test-list-json", schema: "fairyc.test-list/v1", args: []string{"test", "--list", "--json", "--locked"}},
		{name: "test-report-json", schema: "fairyc.test-report/v1", args: []string{"test", "--json", "--locked"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reference := observePublicCLI(t, referenceDir, baseline, tc.args...)
			if reference.status != 0 || reference.stderr != "" || reference.stdout == "" {
				t.Fatalf("preview.6 failed: %+v", reference)
			}
			if tc.schema != "" {
				var report struct {
					Schema string `json:"schemaVersion"`
				}
				if err := json.Unmarshal([]byte(reference.stdout), &report); err != nil || report.Schema != tc.schema {
					t.Fatalf("preview.6 did not report schema %s: %q (%v)", tc.schema, reference.stdout, err)
				}
			}
			requirePublicCLIObservation(t, observePublicCLI(t, candidateDir, candidate, tc.args...), reference)
		})
	}

	// Run each build and execution before the next profile can replace its product.
	for _, profile := range []string{"development", "release"} {
		t.Run(profile, func(t *testing.T) {
			buildArgs := []string{"build", "--locked"}
			runArgs := []string{"run", "--locked"}
			if profile == "release" {
				buildArgs = append(buildArgs, "--release")
				runArgs = append(runArgs, "--release")
			}
			for _, installation := range []struct{ name, exe, root string }{
				{"preview.6", baseline, referenceDir}, {"candidate", candidate, candidateDir},
			} {
				t.Run(installation.name, func(t *testing.T) {
					root, exe := installation.root, installation.exe
					build := publicCLIObservation{stdout: fmt.Sprintf("built: %s (%s, %s, lock verified)\n", artifact, host, profile)}
					requirePublicCLIObservation(t, observePublicCLI(t, root, exe, buildArgs...), build)
					success := publicCLIObservation{stdout: "lines=4 matches=2\n"}
					product := filepath.Join(root, filepath.FromSlash(artifact))
					requirePublicCLIObservation(t, observePublicCLI(t, root, product, "sample.txt"), success)
					programArgs := append(runArgs, "--", filepath.Join(root, "sample.txt"))
					requirePublicCLIObservation(t, observePublicCLI(t, root, exe, programArgs...), success)
				})
			}
		})
	}

	t.Run("program-exit", func(t *testing.T) {
		want := publicCLIObservation{status: 2, stderr: "usage: file-search FILE | file-search --dir DIR\n"}
		requirePublicCLIObservation(t, observePublicCLI(t, referenceDir, baseline, "run", "--locked"), want)
		requirePublicCLIObservation(t, observePublicCLI(t, candidateDir, candidate, "run", "--locked"), want)
	})
	requireFileSearchSourcesUnchanged(t, referenceDir, fixture)
	requireFileSearchSourcesUnchanged(t, candidateDir, fixture)
}

func observePublicCLI(t *testing.T, root, exe string, args ...string) publicCLIObservation {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, exe, args...)
	command.Dir = root
	command.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	if ctx.Err() != nil {
		t.Fatalf("%s %q timed out: %v", exe, args, ctx.Err())
	}
	observation := publicCLIObservation{stdout: stdout.String(), stderr: stderr.String()}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() < 0 {
			t.Fatalf("%s %q failed to execute: %v", exe, args, err)
		}
		observation.status = exit.ExitCode()
	}
	return observation
}

func requirePublicCLIObservation(t *testing.T, got, want publicCLIObservation) {
	t.Helper()
	if got != want {
		t.Fatalf("exit=%d stdout=%q stderr=%q; want exit=%d stdout=%q stderr=%q",
			got.status, got.stdout, got.stderr, want.status, want.stdout, want.stderr)
	}
}
