package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/candidatesdk"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
)

// Exercise the Windows partial import path on every Go host. The checked-in
// language 20 modules must remain available for historical wire probes.
func TestCandidateCurrentContractSelection(t *testing.T) {
	root := t.TempDir()
	modules := copyCandidateParityModules(t, root, "project_atlas_cli")
	marker := func(module, value string) {
		t.Helper()
		if !modules[module] || !bytes.Contains(readSourceFixture(t, root, "src/"+module+".fy"), []byte(value)) {
			t.Fatalf("%s missing %q", module, value)
		}
	}
	marker("project_workspace_catalog", "fairyc-language/20")
	marker("project_lock_document", "fairyc.lock/v1")
	selectCurrentContracts(t, root, modules)
	selectCurrentProbeSDK(t, root, modules)
	marker("project_workspace_catalog", sdkstdlib.LanguageRevision)
	marker("project_sdk_bundle", sdkstdlib.Version)
	marker("project_lock_document", lockfile.SchemaVersion)
	marker("project_lock_validate", lockfile.SchemaVersion)
	marker("module_public_interface", moduleinterface.HashPrefix)
	marker("module_generic_interface", moduleinterface.GenericHashPrefix)
}

// Independent pins for the language 21 comparison lane, in SDK module ID
// order. Never derive the accepted pins from the bytes under test.
var currentProbeSDKPins = [...]string{
	"6e207765a882902b5704ed0e538182afb7695440c30eb2ebc4f9d43763fef114",
	"8fda7ea53ff12341eed28d9f5efc79a1d2e00db305e6c0b9f15cf3d58d6904cd",
	"52a93598a750ac999d803f8f2df30a2e72d6f37a7b707d45616f226835365416",
	"deb272260672f1c285a08cc20c8cc23b54695d339e3dca178631fa55220308d4",
	"05786e604c9d2c3147b9aa88b4af35d5000ff174db6aada0e857871110cf505f",
	"f1251533db98939133f41a4789deabc8ef58c38bdabfc629ca6fb191e1caa101",
	"64fa8ab4c226d3a3a96d1443b7b3cf55415579282f85c41b7c65f42d692da063",
	"91810ff99deb2ce3576e0a6ee9434819d2d85ef0b488c769c372e69516bb7898"}

func selectCurrentProbeSDK(t *testing.T, root string, modules map[string]bool) {
	t.Helper()
	if !modules["project_sdk_embedded"] {
		return
	}
	old, err := sdkstdlib.LoadVersion("0.0.0-stage0.90", true)
	if err != nil {
		t.Fatal(err)
	}
	current, err := sdkstdlib.LoadVersion(sdkstdlib.Version, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(old.Sources) != len(currentProbeSDKPins) || len(current.Sources) != len(currentProbeSDKPins) {
		t.Fatal("SDK source inventory changed")
	}
	authority := string(readSourceFixture(t, root, "src/sdk_authority.fy"))
	for i, pin := range currentProbeSDKPins {
		before := fmt.Sprintf("%x", sha256.Sum256(old.Sources[i].Bytes))
		if old.Sources[i].Path != current.Sources[i].Path || fmt.Sprintf("%x", sha256.Sum256(current.Sources[i].Bytes)) != pin || strings.Count(authority, before) != 1 {
			t.Fatalf("review changed SDK pin for %s", current.Sources[i].Path)
		}
		authority = strings.Replace(authority, before, pin, 1)
	}
	files, err := candidatesdk.Generate(sdkstdlib.Version)
	if err != nil {
		t.Fatal(err)
	}
	for file, data := range files {
		if !modules[strings.TrimSuffix(file, ".fy")] {
			t.Fatal("missing SDK literal module", file)
		}
		writeTestSource(t, root, "src/"+file, string(data))
	}
	writeTestSource(t, root, "src/sdk_authority.fy", authority)
	const bundle = "src/project_sdk_bundle.fy"
	raw := string(readSourceFixture(t, root, bundle))
	if strings.Count(raw, "0.0.0-stage0.90") != 1 {
		t.Fatal("unexpected SDK version marker")
	}
	writeTestSource(t, root, bundle, strings.Replace(raw, "0.0.0-stage0.90", sdkstdlib.Version, 1))
}
