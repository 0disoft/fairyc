package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

const nativeReviewInputPath = "incoming/review.zip"

func TestRegistryReviewUsesNativeBuildSnapshot(t *testing.T) {
	directory := t.TempDir()
	sources := map[string]string{
		linuxbuild.FileName:   "{\"schema\":\"fairyc.linux-build/v1\",\"sources\":[\"native/z.c\",\"native/a.c\"]}\n",
		windowsbuild.FileName: "{\"schema\":\"fairyc.windows-build/v1\",\"subsystem\":\"console\",\"sources\":[\"native/z.c\",\"native/a.c\"],\"resources\":[\"native/z.rc\",\"native/a.rc\"]}\n",
		"native/z.c":          "int z(void) { return 7; }\n",
		"native/a.c":          "int a(void) { return 5; }\n",
		"native/z.rc":         "2 RCDATA {7}\n",
		"native/a.rc":         "1 RCDATA {5}\n",
	}
	for name, data := range sources {
		writeWorkspaceFile(t, directory, name, data)
	}
	linux, err := linuxbuild.Load(directory)
	if err != nil || linux == nil {
		t.Fatalf("load Linux build: %v", err)
	}
	windows, err := windowsbuild.Load(directory)
	if err != nil || windows == nil {
		t.Fatalf("load Windows build: %v", err)
	}
	buildFiles := make(map[string]nativeinput.File)
	for _, test := range []struct {
		snapshot nativeinput.Snapshot
		paths    []string
	}{
		{linux.Snapshot, []string{linuxbuild.FileName, "native/z.c", "native/a.c"}},
		{windows.Snapshot, []string{windowsbuild.FileName, "native/z.c", "native/a.c", "native/z.rc", "native/a.rc"}},
	} {
		files := test.snapshot.Files()
		if len(files) != len(test.paths) {
			t.Fatalf("got %d build inputs, want %v", len(files), test.paths)
		}
		for i, file := range files {
			path := test.paths[i]
			if file.Name != path || string(file.Data) != sources[path] ||
				file.SHA256() != fmt.Sprintf("%x", sha256.Sum256([]byte(sources[path]))) {
				t.Fatalf("build input %d did not retain %s and its identity: %+v", i, path, file)
			}
			buildFiles[path] = file
		}
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	review, err := loadRegistryReviewNativeInputs(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{linuxbuild.FileName, windowsbuild.FileName, "native/a.c", "native/a.rc", "native/z.c", "native/z.rc"}
	if len(review) != len(want) {
		t.Fatalf("got %d review inputs, want %v", len(review), want)
	}
	for i, file := range review {
		expected := buildFiles[want[i]]
		if file.evidence != (registryReviewNativeInput{Path: expected.Name, SHA256: expected.SHA256()}) ||
			!bytes.Equal(file.data, expected.Data) {
			t.Fatalf("review input %d did not match build input %s: %+v", i, expected.Name, file)
		}
	}
}

func proveNativeRegistryReviewTransfer(t *testing.T, runAt func(string, ...string) publicCLIObservation, original string, before map[string][]byte, compiler string) {
	t.Helper()
	if runtime.GOARCH != "amd64" || runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("native review workspace publication requires Windows or Linux AMD64")
	}
	sender, recipient := t.TempDir(), t.TempDir()
	for name, data := range before {
		writeWorkspaceFile(t, sender, name, string(data))
		if !strings.HasPrefix(name, packagesource.CachePath+"/") {
			writeWorkspaceFile(t, recipient, name, string(data))
		}
	}
	for _, name := range []string{"trust.json", "catalog.json", "signature.json", "requests.json"} {
		writeWorkspaceFile(t, sender, name, string(readSourceFixture(t, original, name)))
	}
	writeWorkspaceFile(t, recipient, "trust.json", string(readSourceFixture(t, original, "trust.json")))
	main := `module main;
import math as m;
import local as local;
import offset as offset;
unsafe extern C fn i32 bridge();
fn i32 native_value() { return 5; }
fn i32 main() { return m::value() + local::value() + offset::value() + unsafe { bridge() }; }
`
	native := map[string]string{
		"fairy.linux.json":   `{"schema":"fairyc.linux-build/v1","sources":["native/bridge.c"],"privateFunctions":["main::native_value"]}`,
		"fairy.windows.json": `{"schema":"fairyc.windows-build/v1","subsystem":"console","sources":["native/bridge.c"],"resources":["native/version.rc"],"privateFunctions":["main::native_value"]}`,
		"native/bridge.c": fmt.Sprintf(`#define FY_PROJECT_PRIVATE_BINDINGS
#ifdef _WIN32
#include "fy_project.h"
#else
#include "fy_bootstrap.h"
#endif
int32_t bridge(void) { return fy_private_fn_%x(); }
`, "main::native_value"),
		"native/version.rc": "1 RCDATA {42}\n",
	}
	for _, root := range []string{sender, recipient} {
		writeWorkspaceFile(t, root, "src/main.fy", main)
		for name, data := range native {
			writeWorkspaceFile(t, root, name, data)
		}
		if got := runAt(root, "check"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("lock native baseline: %+v", got)
		}
	}
	const output = "build/native-review.zip"
	export := runAt(sender, "experimental", "registry-update-review-export", "trust.json", "catalog.json", "signature.json", "requests.json", output)
	var receipt registryReviewExportReceipt
	if export.status != ExitSuccess || export.stderr != "" || json.Unmarshal([]byte(export.stdout), &receipt) != nil {
		t.Fatalf("export native review: %+v", export)
	}
	archive := readSourceFixture(t, sender, output)
	bundle, err := packagesource.ParseReviewBundle(archive)
	if err != nil {
		t.Fatal(err)
	}
	var evidence registryReviewEvidence
	if err := json.Unmarshal(bundle.Report, &evidence); err != nil {
		t.Fatal(err)
	}
	var expected []registryReviewNativeInput
	for name, text := range native {
		expected = append(expected, registryReviewNativeInput{Path: name, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(text)))})
	}
	slices.SortFunc(expected, func(a, b registryReviewNativeInput) int { return strings.Compare(a.Path, b.Path) })
	if evidence.Schema != registryNativeReviewBundleSchema || !slices.Equal(evidence.NativeInputs, expected) {
		t.Fatalf("wrong native evidence: %q %+v", evidence.Schema, evidence.NativeInputs)
	}
	writeWorkspaceFile(t, recipient, nativeReviewInputPath, string(archive))
	proveStableNativeReviewTransfer(t, runAt, sender, recipient, archive, receipt, evidence, compiler)
	replay := []string{"experimental", "registry-update-review-replay", "trust.json", nativeReviewInputPath, receipt.SHA256, "--workspace", "build/reviewed"}
	for _, name := range []string{"native/bridge.c", "native/version.rc", "fairy.linux.json"} {
		writeWorkspaceFile(t, recipient, name, native[name]+" ")
		got := runAt(recipient, replay...)
		if got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "native inputs differ") {
			t.Fatalf("changed native input %s: %+v", name, got)
		}
		entries, err := os.ReadDir(filepath.Join(recipient, "build"))
		if !os.IsNotExist(err) && (err != nil || len(entries) != 0) {
			t.Fatalf("rejected native input left output: %v, %v", entries, err)
		}
		writeWorkspaceFile(t, recipient, name, native[name])
	}
	baselineLock := readSourceFixture(t, recipient, lockfile.FileName)
	if got := runAt(recipient, replay...); got.status != ExitSuccess || got.stderr != "" ||
		got.stdout != string(preparationJSON(t, evidence.Review))+"\n" {
		t.Fatalf("replay native review: %+v", got)
	}
	candidate := filepath.Join(recipient, "build", "reviewed")
	for name, data := range native {
		if string(readSourceFixture(t, candidate, name)) != data || string(readSourceFixture(t, recipient, name)) != data {
			t.Fatalf("replay changed native file %s", name)
		}
	}
	if !bytes.Equal(readSourceFixture(t, recipient, lockfile.FileName), baselineLock) {
		t.Fatal("replay changed the baseline lock")
	}
	if _, err := os.Stat(filepath.Join(recipient, filepath.FromSlash(packagesource.CachePath))); !os.IsNotExist(err) {
		t.Fatalf("replay populated the recipient cache: %v", err)
	}
	proveReviewedNativeBuild(t, runAt, candidate, evidence.Review.Lock.AfterSHA256, compiler)
}

func proveReviewedNativeBuild(t *testing.T, runAt func(string, ...string) publicCLIObservation, candidate, lockSHA, compiler string) {
	t.Helper()
	if err := os.Rename(filepath.Join(candidate, "vendor"), filepath.Join(candidate, "saved-vendor")); err != nil {
		t.Fatal(err)
	}
	requirePublicCLIObservation(t, runAt(candidate, "fetch", "--locked", "--offline"), publicCLIObservation{
		stdout: "packages fetched: 2 package(s), 0 downloaded, 2 cache hit(s), 2 installed, 0 reused\n",
	})
	if compiler != "" {
		if got := runAt(candidate, "build", "--locked"); got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("build native reviewed candidate: %+v", got)
		}
		manifest, err := projectmanifest.Parse(readSourceFixture(t, candidate, projectmanifest.FileName))
		if err != nil {
			t.Fatal(err)
		}
		executable := filepath.Join(candidate, "build", manifest.Package.Name)
		if runtime.GOOS == "windows" {
			executable += ".exe"
		}
		requirePublicCLIObservation(t, observePublicCLI(t, candidate, executable), publicCLIObservation{status: 50})
	}
	if lock := readSourceFixture(t, candidate, lockfile.FileName); fmt.Sprintf("%x", sha256.Sum256(lock)) != lockSHA {
		t.Fatal("published workspace does not retain the reviewed lock")
	}
}
