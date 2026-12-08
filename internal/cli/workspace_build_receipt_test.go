package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/windowsbuild"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestStableBuildJSONInvocation(t *testing.T) {
	for _, test := range []struct {
		args    []string
		status  int
		message string
	}{
		{[]string{"build", "--json"}, ExitInvalidInvocation, "requires --locked with --json"},
		{[]string{"build", "--locked", "--json", "--json"}, ExitInvalidInvocation, "received --json more than once"},
		{[]string{"run", "--locked", "--json"}, ExitInvalidInvocation, "accepts only optional --release and --locked"},
	} {
		code, stdout, stderr := runForTest(test.args, t.TempDir())
		if code != test.status || stdout != "" || !strings.Contains(stderr, test.message) {
			t.Fatalf("%q: exit=%d stdout=%q stderr=%q", test.args, code, stdout, stderr)
		}
	}
}

func TestReleaseInstalledBuildJSON(t *testing.T) {
	compiler := os.Getenv("FAIRYC_RELEASE_COMPILER")
	if compiler == "" {
		t.Skip("set FAIRYC_RELEASE_COMPILER to test the standalone compiler")
	}
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	run := func(root string, flags ...string) publicCLIObservation {
		return observePublicCLI(t, root, compiler, append([]string{"build", "--locked", "--json"}, flags...)...)
	}
	readReceipt := func(root, output, profile string, got publicCLIObservation) workspaceBuildReceipt {
		t.Helper()
		var receipt workspaceBuildReceipt
		if got.status != ExitSuccess || got.stderr != "" || json.Unmarshal([]byte(got.stdout), &receipt) != nil {
			t.Fatalf("build receipt: %+v", got)
		}
		artifact := readSourceFixture(t, root, output)
		lock := readSourceFixture(t, root, lockfile.FileName)
		if receipt.Schema != workspaceBuildReceiptSchema || receipt.Profile != profile || receipt.Target != string(host) ||
			receipt.Artifact != (nativeInputDigest{Path: output, SHA256: fmt.Sprintf("%x", sha256.Sum256(artifact))}) ||
			receipt.LockSHA256 != fmt.Sprintf("%x", sha256.Sum256(lock)) {
			t.Fatalf("build receipt does not describe the published build: %+v", receipt)
		}
		if receipt.Toolchain.Name == "" || receipt.Toolchain.Version == "" ||
			(native.Platform == "Linux") != (receipt.Toolchain.Libc != "") {
			t.Fatalf("missing host toolchain identity: %+v", receipt.Toolchain)
		}
		return receipt
	}
	t.Run("retained-sdk", func(t *testing.T) {
		fixture := preview6FileSearch()
		root := copyLockedFileSearch(t, fixture, retainedFileSearchLock(t))
		output := "build/file-search" + native.ExecutableSuffix
		receipt := readReceipt(root, output, "release", run(root, "--release"))
		if receipt.NativeInputs.Scope != "declared" || receipt.NativeInputs.Files == nil || len(receipt.NativeInputs.Files) != 0 {
			t.Fatalf("empty native input scope: %+v", receipt.NativeInputs)
		}
		lock, _, err := lockfile.Read(filepath.Join(root, lockfile.FileName))
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range lock.Packages {
			if record.SourceKind == workspaceloader.SourceKindSDK {
				want := workspaceBuildSDK{Identity: record.SDKIdentity, Version: record.Version, RuntimeABI: record.RuntimeABI, SourceDigest: record.SourceDigest}
				if receipt.SDK == nil || *receipt.SDK != want || !strings.HasSuffix(want.Version, "stage0.87") {
					t.Fatalf("receipt lost the retained SDK pin: got %+v, want %+v", receipt.SDK, want)
				}
				requirePublicCLIObservation(t, observePublicCLI(t, root, filepath.Join(root, filepath.FromSlash(output)), "sample.txt"),
					publicCLIObservation{stdout: "lines=4 matches=2\n"})
				requireFileSearchSourcesUnchanged(t, root, fixture)
				return
			}
		}
		t.Fatal("fixture must have an SDK pin")
	})
	t.Run("declared-and-verified", func(t *testing.T) {
		parent := t.TempDir()
		if got := observePublicCLI(t, parent, compiler, "new", "receipt", "--uid", "example.receipt"); got.status != ExitSuccess {
			t.Fatalf("create build fixture: %+v", got)
		}
		root := filepath.Join(parent, "receipt")
		const bridge, header = "native/bridge.c", "native/value.h"
		closure := "{\"schema\":\"fairyc.native-inputs/v1\",\"headers\":[\"native/value.h\"]}\n"
		files := map[string]string{
			windowsbuild.FileName:       "{\"schema\":\"fairyc.windows-build/v1\",\"subsystem\":\"console\",\"sources\":[\"native/bridge.c\"]}",
			linuxbuild.FileName:         "{\"schema\":\"fairyc.linux-build/v1\",\"sources\":[\"native/bridge.c\"]}",
			nativeinput.ClosureFileName: closure,
			bridge:                      "#include \"native/value.h\"\nint bridge(void) { return VALUE; }\n",
			header:                      "#define VALUE 17\n",
			"src/main.fy":               "module main;\nunsafe extern C fn i32 bridge();\nfn i32 main() { return unsafe { bridge() }; }\n",
		}
		for name, data := range files {
			writeWorkspaceFile(t, root, name, data)
		}
		if got := observePublicCLI(t, root, compiler, "check"); got.status != ExitSuccess {
			t.Fatalf("lock fixture: %+v", got)
		}
		config := linuxbuild.FileName
		if native.Platform == "Windows" {
			config = windowsbuild.FileName
		}
		output := "build/receipt" + native.ExecutableSuffix
		checkInputs := func(got workspaceBuildReceipt, scope string, paths ...string) {
			t.Helper()
			want := []nativeInputDigest{}
			for _, path := range paths {
				want = append(want, nativeInputDigest{Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(files[path])))})
			}
			if got.SDK != nil || got.NativeInputs.Scope != scope || !reflect.DeepEqual(got.NativeInputs.Files, want) {
				t.Fatalf("unexpected build input evidence: sdk=%+v, native=%+v; want %+v", got.SDK, got.NativeInputs, want)
			}
		}
		checkInputs(readReceipt(root, output, "development", run(root)), "declared", config, bridge)
		verifiedPaths := []string{config, nativeinput.ClosureFileName, bridge, header}
		if native.Platform == "Windows" {
			verifiedPaths[0], verifiedPaths[1] = verifiedPaths[1], verifiedPaths[0]
		}
		checkInputs(readReceipt(root, output, "development", run(root, "--verify-native")), "verified-local", verifiedPaths...)
		requirePublicCLIObservation(t, observePublicCLI(t, root, filepath.Join(root, filepath.FromSlash(output))), publicCLIObservation{status: 17})
		executable := readSourceFixture(t, root, output)
		lock := readSourceFixture(t, root, lockfile.FileName)
		writeWorkspaceFile(t, root, nativeinput.ClosureFileName, "{\"schema\":\"fairyc.native-inputs/v1\",\"headers\":[]}")
		if got := run(root, "--verify-native"); got.status != ExitBuildFailure || got.stdout != "" {
			t.Fatalf("native verification failure must not emit a receipt: %+v", got)
		}
		writeWorkspaceFile(t, root, "src/main.fy", files["src/main.fy"]+"// stale lock\n")
		if got := run(root); got.status != ExitPackageFailure || got.stdout != "" {
			t.Fatalf("stale lock must not emit a build receipt: %+v", got)
		}
		if !bytes.Equal(readSourceFixture(t, root, output), executable) || !bytes.Equal(readSourceFixture(t, root, lockfile.FileName), lock) {
			t.Fatal("a failed build replaced the executable or lock")
		}
	})
	t.Run("publication-failure", func(t *testing.T) {
		root := copyLockedFileSearch(t, preview6FileSearch(), nil)
		output := "build/file-search" + native.ExecutableSuffix
		sentinel := output + "/sentinel"
		writeWorkspaceFile(t, root, sentinel, "keep")
		if got := run(root); got.status != ExitBuildFailure || got.stdout != "" {
			t.Fatalf("publication failure must not emit a build receipt: %+v", got)
		}
		if string(readSourceFixture(t, root, sentinel)) != "keep" {
			t.Fatal("failed publication changed the existing destination")
		}
	})
}
