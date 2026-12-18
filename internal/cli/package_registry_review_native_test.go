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
	review, err := loadRegistryReviewNativeInputs(context.Background(), root, false)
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
	if compiler != "" && runtime.GOOS == "linux" && os.Getenv("FAIRYC_TEST_SQLITE_INDEX") == "1" {
		t.Run("SQLite index release", func(t *testing.T) { proveSQLiteIndexRelease(t, runAt, sender) })
	}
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
		requirePublicCLIObservation(t, runAt(root, "lock"), publicCLIObservation{stdout: "lock updated\n"})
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
	if compiler != "" {
		proveReviewBuildTransfer(t, runAt, recipient, receipt, evidence, "")
		proveReviewBuildFailure(t, runAt, sender, recipient, native["native/bridge.c"])
		proveVerifiedNativeReviewTransfer(t, runAt, sender, recipient, native, compiler)
	}
}

func proveVerifiedNativeReviewTransfer(t *testing.T, runAt func(string, ...string) publicCLIObservation, sender, recipient string, native map[string]string, compiler string) {
	t.Helper()
	const header = "native/review.h"
	const nested = "native/nested/value.h"
	const asset = "native/resource.bin"
	closure := fmt.Sprintf("{%q:%q,%q:[%q,%q],%q:[%q]}\n", "schema", nativeinput.ClosureSchema, "headers", header, nested, "resources", asset)
	files := map[string]string{
		nativeinput.ClosureFileName: closure,
		header:                      "#include \"nested/value.h\"\n",
		nested:                      "#define FAIRY_REVIEW_VALUE 0\n",
		asset:                       "\x00\xff\x34",
		"native/version.rc":         "1 RCDATA \"native/resource.bin\"\n",
		"native/bridge.c":           strings.Replace(native["native/bridge.c"], "int32_t bridge", "#include \"review.h\"\nint32_t bridge", 1),
	}
	files["native/bridge.c"] = strings.Replace(files["native/bridge.c"], "(); }", "() + FAIRY_REVIEW_VALUE; }", 1)
	for _, root := range []string{sender, recipient} {
		for name, data := range files {
			writeWorkspaceFile(t, root, name, data)
		}
	}
	const output = "build/verified-native.zip"
	export := []string{"review-bundle", "export", "trust.json", "catalog.json", "signature.json", "requests.json", output, "--verify-native"}
	writeWorkspaceFile(t, sender, nativeinput.ClosureFileName, strings.Replace(closure, fmt.Sprintf("%q", asset), "", 1))
	if got := runAt(sender, export...); got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "undeclared asset") {
		t.Fatalf("verified export accepted an undeclared asset: %+v", got)
	}
	writeWorkspaceFile(t, sender, nativeinput.ClosureFileName, strings.Replace(closure, ","+fmt.Sprintf("%q", nested), "", 1))
	if runtime.GOOS == "windows" {
		path := filepath.Join(sender, filepath.FromSlash(output))
		requireUnsupportedMSVCReview(t, runAt(sender, export...), path)
		writeWorkspaceFile(t, sender, nativeinput.ClosureFileName, closure)
		requireUnsupportedMSVCReview(t, runAt(sender, export...), path)
		return
	}
	if got := runAt(sender, export...); got.status != ExitBuildFailure || got.stdout != "" || !strings.Contains(got.stderr, "value.h") {
		t.Fatalf("verified export accepted an undeclared nested header: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(sender, filepath.FromSlash(output))); !os.IsNotExist(err) {
		t.Fatalf("failed native verification published a bundle: %v", err)
	}
	writeWorkspaceFile(t, sender, nativeinput.ClosureFileName, closure)
	bridge := "native/bridge.c"
	absoluteHeader := filepath.ToSlash(filepath.Join(sender, filepath.FromSlash(nested)))
	writeWorkspaceFile(t, sender, bridge, strings.Replace(files[bridge], "#include \"review.h\"", fmt.Sprintf("#include %q", absoluteHeader), 1))
	if got := runAt(sender, export...); got.status != ExitBuildFailure || got.stdout != "" || !strings.Contains(got.stderr, "undeclared native header") {
		t.Fatalf("verified export accepted a header outside the staged input tree: %+v", got)
	}
	writeWorkspaceFile(t, sender, bridge, files[bridge])
	observation := runAt(sender, export...)
	var receipt registryReviewExportReceipt
	if observation.status != ExitSuccess || observation.stderr != "" || json.Unmarshal([]byte(observation.stdout), &receipt) != nil {
		t.Fatalf("verified export: %+v", observation)
	}
	archive := readSourceFixture(t, sender, output)
	bundle, err := packagesource.ParseReviewBundle(archive)
	if err != nil {
		t.Fatal(err)
	}
	var evidence registryReviewEvidence
	if err := json.Unmarshal(bundle.Report, &evidence); err != nil || evidence.Schema != registryVerifiedReviewBundleSchema {
		t.Fatalf("incorrect native verification evidence: %s, %v", evidence.Schema, err)
	}
	for name, data := range files {
		identity := registryReviewNativeInput{Path: name, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
		if !slices.Contains(evidence.NativeInputs, identity) {
			t.Fatalf("missing evidence for %s", name)
		}
	}
	writeWorkspaceFile(t, recipient, nativeReviewInputPath, string(archive))
	const reviewed = "build/verified"
	replay := []string{"review-bundle", "replay", "trust.json", nativeReviewInputPath, receipt.SHA256, "--workspace", reviewed}
	for _, name := range []string{nested, asset} {
		writeWorkspaceFile(t, recipient, name, files[name]+"!")
		if got := runAt(recipient, replay...); got.status != ExitPackageFailure || got.stdout != "" || !strings.Contains(got.stderr, "native inputs differ") {
			t.Fatalf("verified replay accepted a changed %s: %+v", name, got)
		}
		if _, err := os.Stat(filepath.Join(recipient, filepath.FromSlash(reviewed))); !os.IsNotExist(err) {
			t.Fatalf("failed review published a workspace: %v", err)
		}
		writeWorkspaceFile(t, recipient, name, files[name])
	}
	if exchange := os.Getenv("FAIRYC_REVIEW_EXCHANGE_DIR"); exchange != "" {
		copyCrossHostReview(t, exchange, "verified-"+runtime.GOOS, recipient, observation.stdout, true)
	}
	requireStableReviewReplay(t, runAt(recipient, replay...), receipt, evidence, reviewed)
	candidate := filepath.Join(recipient, filepath.FromSlash(reviewed))
	for name, data := range files {
		if string(readSourceFixture(t, candidate, name)) != data {
			t.Fatalf("verified replay changed %s", name)
		}
	}
	proveReviewedNativeBuild(t, runAt, candidate, evidence.Review.Lock.AfterSHA256, compiler, "--verify-native")
	proveReviewBuildTransfer(t, runAt, recipient, receipt, evidence, nested)
}

func prepareReviewedBuild(t *testing.T, runAt func(string, ...string) publicCLIObservation, root string, reviewed []byte, flags ...string) []byte {
	t.Helper()
	if runtime.GOOS == "windows" {
		return reviewed
	}
	requirePublicCLIObservation(t, runAt(root, append([]string{"lock", "--native"}, flags...)...), publicCLIObservation{stdout: "lock updated\n"})
	prepared := readSourceFixture(t, root, lockfile.FileName)
	doc, err := lockfile.Parse(prepared)
	if err != nil {
		t.Fatal(err)
	}
	doc.Native = nil
	source, err := lockfile.Marshal(doc)
	if err != nil || !bytes.Equal(source, reviewed) {
		t.Fatalf("native preparation changed reviewed source lock: %v", err)
	}
	return prepared
}

func proveReviewedNativeBuild(t *testing.T, runAt func(string, ...string) publicCLIObservation, candidate, lockSHA, compiler string, flags ...string) {
	t.Helper()
	if err := os.Rename(filepath.Join(candidate, "vendor"), filepath.Join(candidate, "saved-vendor")); err != nil {
		t.Fatal(err)
	}
	requirePublicCLIObservation(t, runAt(candidate, "fetch", "--locked", "--offline"), publicCLIObservation{
		stdout: "packages fetched: 2 package(s), 0 downloaded, 2 cache hit(s), 2 installed, 0 reused\n",
	})
	lock := readSourceFixture(t, candidate, lockfile.FileName)
	if fmt.Sprintf("%x", sha256.Sum256(lock)) != lockSHA {
		t.Fatal("published workspace does not retain the reviewed lock")
	}
	if compiler != "" {
		lock = prepareReviewedBuild(t, runAt, candidate, lock, flags...)
		args, _ := releaseNativeArgs(t, runAt, candidate, "build", flags...)
		if got := runAt(candidate, args...); got.status != ExitSuccess || got.stderr != "" {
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
	if !bytes.Equal(readSourceFixture(t, candidate, lockfile.FileName), lock) {
		t.Fatal("published workspace does not retain the reviewed lock")
	}
}

// Exercise the real adapter under the test registry's signed update.
// Keep the source-only example independent of registry credentials.
func proveSQLiteIndexRelease(t *testing.T, runAt func(string, ...string) publicCLIObservation, baseline string) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(baseline)); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join("..", "..", "examples", "sqlite_index")
	for _, name := range []string{"fairy.linux.json", nativeinput.ClosureFileName, "native/sqlite_adapter.c", "native/sqlite_adapter.h", "src/main.fy", "src/sqlite.fy", "src/search.fy"} {
		writeWorkspaceFile(t, root, name, string(readSourceFixture(t, fixture, name)))
	}
	run := func(args ...string) string {
		t.Helper()
		got := runAt(root, args...)
		if got.status != ExitSuccess || got.stderr != "" {
			t.Fatalf("%v: %+v", args, got)
		}
		return got.stdout
	}
	run("lock")
	const review = "build/index-review.zip"
	const workspace = "build/index-approved"
	const pack = "build/index-handoff.zip"
	var bundle registryReviewExportReceipt
	if err := json.Unmarshal([]byte(run("review-bundle", "export", "trust.json", "catalog.json", "signature.json", "requests.json", review, "--verify-native")), &bundle); err != nil {
		t.Fatal(err)
	}
	raw := run("review-bundle", "replay", "trust.json", review, bundle.SHA256, "--workspace", workspace, "--build", "--release")
	var receipt registryReviewBuildReceipt
	if json.Unmarshal([]byte(raw), &receipt) != nil || receipt.Schema != releaseReviewBuildSchema || receipt.Build.Profile != "release" || receipt.Build.NativeInputs.Scope != "verified-local" {
		t.Fatal(raw)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	run("review-bundle", "pack-build", review, digest, pack, "--workspace", workspace)
	if got := run("review-bundle", "verify-handoff", pack, digest); !strings.Contains(got, receipt.Build.Artifact.SHA256) {
		t.Fatal(got)
	}
	exe := filepath.Join(root, workspace, receipt.Build.Artifact.Path)
	dir := t.TempDir()
	writeWorkspaceFile(t, dir, "files/nested/sample", "error\n")
	requirePublicCLIObservation(t, observePublicCLI(t, dir, exe, "files"), publicCLIObservation{stdout: "lines=1 matches=1\n"})
}
