package cli

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func candidateSDKVectorPath() string {
	return filepath.Join("..", "sdkstdlib", "retained", "stage0.90", "optional", "std", "vec.fy")
}

// Candidate probes embed stage0.90. Build their lock and Go oracle from the
// same retained SDK when the Go compiler's default version has advanced.
func writeCandidateSDKLock(root string) error {
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		return err
	}
	if sdk, ok := workspace.Package(sdkstdlib.PackagePath); ok {
		vector := slices.ContainsFunc(sdk.Sources, func(file workspaceloader.SourceFile) bool {
			return file.Path == "std/vec.fy"
		})
		const version = "0.0.0-stage0.90"
		definition, err := sdkstdlib.LoadVersion(version, vector)
		if err != nil {
			return err
		}
		workspace, err = workspaceloader.LoadWithSDKPin(root, func() (*sdkstdlib.Pin, error) {
			return &sdkstdlib.Pin{Version: version, Digest: definition.Digest}, nil
		})
		if err != nil {
			return err
		}
	}
	document, err := lockfile.FromWorkspace(workspace)
	if err != nil {
		return err
	}
	encoded, err := lockfile.Marshal(document)
	if err != nil {
		return err
	}
	return lockfile.WriteAtomic(filepath.Join(root, lockfile.FileName), encoded)
}

func prepareCandidateSDKAtlas(root string, stderr io.Writer, schema string) (preparedAtlasWorkspace, int) {
	if err := writeCandidateSDKLock(root); err != nil {
		return preparedAtlasWorkspace{}, packageFailure(stderr, err)
	}
	return prepareAtlasWorkspaceSchema(root, true, stderr, schema)
}

// The Go Atlas oracle checks language 21 workspaces with the current SDK.
// The retained stage0.90 SDK belongs to the language 20 native probe.
func prepareCurrentAtlasOracle(t *testing.T, root string, stderr io.Writer, schema string) (preparedAtlasWorkspace, int) {
	t.Helper()
	lockTestWorkspace(t, root)
	return prepareAtlasWorkspaceSchema(root, true, stderr, schema)
}

func writeAtlasProbeWorkspace(t *testing.T, source string, vector bool) string {
	t.Helper()
	root := t.TempDir()
	for path, manifest := range map[string]string{"fairy.toml": workspaceSessionRootManifest, "libs/answer/fairy.toml": workspaceSessionMemberManifest} {
		writeWorkspaceFile(t, root, path, strings.Replace(manifest, "fairyc-language/21", "fairyc-language/20", 1))
	}
	writeWorkspaceFile(t, root, "src/main.fy", source)
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", workspaceSessionMemberSource)
	const version = "0.0.0-stage0.90"
	definition, err := sdkstdlib.LoadVersion(version, vector)
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := workspaceloader.LoadArchivedReview(t.Context(), root, func() (*sdkstdlib.Pin, error) {
		return &sdkstdlib.Pin{Version: version, Digest: definition.Digest}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	document, err := lockfile.FromReviewWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := lockfile.MarshalReview(document)
	if err != nil {
		t.Fatal(err)
	}
	// WriteAtomic only accepts current locks. This is a historical fixture.
	writeWorkspaceFile(t, root, lockfile.FileName, string(encoded))
	if _, err := lockfile.ParseReview(readSourceFixture(t, root, lockfile.FileName)); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAtlasSDKProbeLocks(t *testing.T) {
	for _, tc := range []struct {
		name, source, digest string
		vector               bool
	}{
		{"core", atlasAllocationCollectorCases()[0].source, "fysrc1-sha256-c3bf55fdac1e9a0f6fee394d38fceb15e650b7ac207254ca07a361ac69a136c6", false},
		{"vector", candidateAtlasSDKVectorUsedSource, "fysrc1-sha256-4634d0f420a99071ad3e1655264061ac159f654090e02857341abfda278f5b6a", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeAtlasProbeWorkspace(t, tc.source, tc.vector)
			data := readSourceFixture(t, root, lockfile.FileName)
			doc, err := lockfile.ParseReview(data)
			if err != nil || doc.Language != "fairyc-language/20" {
				t.Fatalf("probe lock: %q %v", doc.Language, err)
			}
			if !slices.ContainsFunc(doc.Packages, func(p lockfile.PackageRecord) bool {
				return p.PackageUID == sdkstdlib.PackageUID && p.Version == "0.0.0-stage0.90" && p.SourceDigest == tc.digest
			}) {
				t.Fatal("missing pinned candidate SDK")
			}
			if _, err := lockfile.Parse(data); err == nil {
				t.Fatal("current build accepted a historical lock")
			}
		})
	}
}

// Only adapt temporary Go oracle inputs. Native candidate probes retain their historical manifests.
func useCurrentGoManifests(t *testing.T, root string, members ...string) {
	t.Helper()
	if len(members) == 0 {
		members = []string{"libs/answer/fairy.toml"}
	}
	for _, name := range append(members, "fairy.toml") {
		raw := string(readSourceFixture(t, root, name))
		writeTestSource(t, root, name, strings.Replace(raw, "fairyc-language/20", sdkstdlib.LanguageRevision, 1))
	}
}
