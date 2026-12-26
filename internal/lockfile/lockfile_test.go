package lockfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestWorkspaceLockRoundTripAndAtomicReplacement(t *testing.T) {
	t.Parallel()
	workspace, err := workspaceloader.Load(filepath.Join("..", "..", "spec", "fixtures", "workspace-loader", "cases", "pass-feature-distinct"))
	if err != nil {
		t.Fatal(err)
	}
	document, err := FromWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(contents)
	if err != nil {
		t.Fatal(err)
	}
	if err := MatchesWorkspace(parsed, workspace); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(contents, []byte("\n")) || !bytes.Contains(contents, []byte(`"schema": "fairyc.lock/v2"`)) {
		t.Fatalf("noncanonical lock bytes: %q", contents)
	}
	if bytes.Contains(contents, []byte(`"features": null`)) || bytes.Contains(contents, []byte(`"dependencies": null`)) {
		t.Fatalf("canonical collections must be arrays: %q", contents)
	}
	path := filepath.Join(t.TempDir(), FileName)
	if err := WriteAtomic(path, contents); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(path, contents); err != nil {
		t.Fatalf("replace existing lockfile: %v", err)
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actual, contents) {
		t.Fatalf("written lock = %q, error = %v", actual, err)
	}
}

func TestLockRequiresExplicitDependencyArray(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeSDKWorkspace(t, root)
	if err := os.WriteFile(filepath.Join(root, "src", "main.fy"), []byte("module main;\nfn i32 main(){return 0;}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	document, err := FromWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if document.Dependencies == nil || len(document.Dependencies) != 0 {
		t.Fatalf("dependencies = %#v", document.Dependencies)
	}
	canonical, err := Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if err := MatchesWorkspace(parsed, workspace); err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(canonical, &raw); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"null", "omitted"} {
		t.Run(name, func(t *testing.T) {
			if name == "null" {
				raw["dependencies"] = json.RawMessage("null")
			} else {
				delete(raw, "dependencies")
			}
			input, err := json.Marshal(raw)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Parse(input); err == nil || !strings.Contains(err.Error(), "null dependencies") {
				t.Fatalf("Parse(%s) error = %v", name, err)
			}
		})
	}
	document.Dependencies = nil
	if err := Validate(document); err == nil || !strings.Contains(err.Error(), "null dependencies") {
		t.Fatalf("Validate(nil dependencies) = %v", err)
	}
	if _, err := Marshal(document); err == nil || !strings.Contains(err.Error(), "null dependencies") {
		t.Fatalf("Marshal(nil dependencies) = %v", err)
	}
}

func TestLockRejectsContradictionsAndStaleness(t *testing.T) {
	t.Parallel()
	workspace, err := workspaceloader.Load(filepath.Join("..", "..", "spec", "fixtures", "workspace-loader", "cases", "pass-feature-distinct"))
	if err != nil {
		t.Fatal(err)
	}
	document, err := FromWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("identity", func(t *testing.T) {
		mutated := document
		mutated.Packages = append([]PackageRecord(nil), document.Packages...)
		mutated.Packages[0].Version = "9.0.0"
		if err := Validate(mutated); err == nil || !strings.Contains(err.Error(), "contradictory identity") {
			t.Fatalf("Validate() error = %v", err)
		}
	})
	t.Run("source", func(t *testing.T) {
		mutated := document
		mutated.Packages = append([]PackageRecord(nil), document.Packages...)
		mutated.Packages[0].SourceDigest = document.Packages[1].SourceDigest
		if err := Validate(mutated); err == nil || !strings.Contains(err.Error(), "source identity") {
			t.Fatalf("Validate() error = %v", err)
		}
	})
	t.Run("stale", func(t *testing.T) {
		mutated := document
		mutated.Language = "fairyc-language/119"
		if err := MatchesWorkspace(mutated, workspace); err == nil || !strings.Contains(err.Error(), "invalid lockfile header") {
			t.Fatalf("MatchesWorkspace() error = %v", err)
		}
	})
	t.Run("duplicate json", func(t *testing.T) {
		contents, err := Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		duplicate := bytes.Replace(contents, []byte(`"schema": "fairyc.lock/v2"`), []byte(`"schema": "fairyc.lock/v2", "schema": "fairyc.lock/v2"`), 1)
		if _, err := Parse(duplicate); err == nil || !strings.Contains(err.Error(), "duplicate JSON key") {
			t.Fatalf("Parse() error = %v", err)
		}
	})
	t.Run("unknown json", func(t *testing.T) {
		contents, err := Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		unknown := bytes.Replace(contents, []byte("{\n"), []byte("{\n  \"unknown\": true,\n"), 1)
		if _, err := Parse(unknown); err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("Parse() error = %v", err)
		}
	})
}

func TestLockRecordsAndValidatesExactSDKOrigin(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeSDKWorkspace(t, root)
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	document, err := FromWorkspace(workspace)
	if err != nil {
		t.Fatal(err)
	}
	var sdkIndex = -1
	for index, record := range document.Packages {
		if record.SourceKind == workspaceloader.SourceKindSDK {
			sdkIndex = index
		}
	}
	if sdkIndex < 0 {
		t.Fatalf("lock packages = %+v", document.Packages)
	}
	record := document.Packages[sdkIndex]
	if record.Role != packagegraph.RoleStandardLibrary || record.PackageUID != sdkstdlib.PackageUID ||
		record.LocalPath != "" || record.SDKIdentity != sdkstdlib.SDKIdentity || record.RuntimeABI != sdkstdlib.RuntimeABI ||
		record.Version != sdkstdlib.Version || len(record.Features) != 0 {
		t.Fatalf("SDK lock record = %+v", record)
	}
	contents, err := Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(contents)
	if err != nil {
		t.Fatal(err)
	}
	if err := MatchesWorkspace(parsed, workspace); err != nil {
		t.Fatal(err)
	}

	for _, mutation := range []struct {
		name     string
		contains string
		change   func(*PackageRecord)
	}{
		{name: "sdk identity", contains: "source origin", change: func(record *PackageRecord) { record.SDKIdentity = "fairyc-sdk-stdlib/99" }},
		{name: "runtime abi", contains: "source origin", change: func(record *PackageRecord) { record.RuntimeABI = "fairyc-runtime/99" }},
		{name: "local path", contains: "source origin", change: func(record *PackageRecord) { record.LocalPath = "vendor/stdlib" }},
		{name: "source kind", contains: "invalid source kind", change: func(record *PackageRecord) { record.SourceKind = "registry" }},
	} {
		mutation := mutation
		t.Run(mutation.name, func(t *testing.T) {
			mutated := document
			mutated.Packages = append([]PackageRecord(nil), document.Packages...)
			mutation.change(&mutated.Packages[sdkIndex])
			if err := Validate(mutated); err == nil || !strings.Contains(err.Error(), mutation.contains) {
				t.Fatalf("Validate() error = %v", err)
			}
		})
	}
}

func writeSDKWorkspace(t *testing.T, root string) {
	t.Helper()
	manifest := `schema = "fairyc.manifest/v1"
[package]
uid = "example.app"
name = "app"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`
	source := `module main;

import std::alloc as alloc;

fn i32 inspect(ref mut alloc::Arena arena) {
    return 1;
}
`
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fairy.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "main.fy"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateAtomicWriterExclusionAndStalePin(t *testing.T) {
	root := t.TempDir()
	writeSDKWorkspace(t, root)
	path := filepath.Join(root, FileName)
	contents := func(value string) []byte {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "src", "main.fy"), []byte("module main; fn i32 main(){return "+value+";}"), 0600); err != nil {
			t.Fatal(err)
		}
		w, err := workspaceloader.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := FromWorkspace(w)
		if err != nil {
			t.Fatal(err)
		}
		data, err := Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	first, second := contents("1"), contents("2")
	if err := WriteAtomic(path, first); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(first)
	release, err := acquireWriter(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(path, second); err == nil {
		t.Error("ordinary writer bypassed held lock")
	}
	if _, err := UpdateAtomic(path, second, &digest); err == nil {
		t.Error("pin bypassed held lock")
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if changed, err := UpdateAtomic(path, second, &digest); err != nil || !changed {
		t.Fatalf("retry: changed=%t err=%v", changed, err)
	}
	for _, next := range [][]byte{first, second} {
		if changed, err := UpdateAtomic(path, next, &digest); err == nil || changed {
			t.Fatal("accepted stale pin")
		}
	}
	if _, data, err := Read(path); err != nil || !bytes.Equal(data, second) {
		t.Fatalf("winning lock was lost: %v", err)
	}
	fresh := sha256.Sum256(second)
	if changed, err := UpdateAtomic(path, second, &fresh); err != nil || changed {
		t.Fatalf("no-op: changed=%t err=%v", changed, err)
	}
}

func TestUpdateObservedPreservesConcurrentNativeProfiles(t *testing.T) {
	root := t.TempDir()
	writeSDKWorkspace(t, root)
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := FromWorkspace(w)
	if err != nil {
		t.Fatal(err)
	}
	base, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	doc.Native = map[string]string{"x86_64-linux-gnu/release": strings.Repeat("a", 64)}
	other, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, FileName)
	// Two preparations both observed absence. The release profile wins.
	if changed, err := UpdateObserved(path, other, nil); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if changed, err := UpdateObserved(path, base, nil); err == nil || changed {
		t.Fatal("overwrote concurrent creation")
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, other) {
		t.Fatal("lost release profile", err)
	}
	if changed, err := UpdateObserved(path, base, other); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if err := os.WriteFile(path, []byte{}, 0600); err != nil {
		t.Fatal(err)
	}
	if changed, err := UpdateObserved(path, base, nil); err == nil || changed {
		t.Fatal("empty file treated as missing")
	}
	if changed, err := UpdateObserved(path, base, []byte{}); err != nil || !changed {
		t.Fatal("failed to repair observed empty lock", err)
	}

	// Two writers observed the same existing release profile. A same-size
	// replacement must invalidate the stale snapshot even for a no-op retry.
	if err := WriteAtomic(path, other); err != nil {
		t.Fatal(err)
	}
	doc.Native["x86_64-linux-gnu/release"] = strings.Repeat("b", 64)
	winner, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(winner) != len(other) || bytes.Equal(winner, other) {
		t.Fatal("expected distinct equal-length native locks")
	}
	if changed, err := UpdateObserved(path, winner, other); err != nil || !changed {
		t.Fatalf("publish new profile: changed=%t err=%v", changed, err)
	}
	for _, desired := range [][]byte{base, winner} {
		if changed, err := UpdateObserved(path, desired, other); changed || err == nil || !strings.Contains(err.Error(), "changed during lock preparation") {
			t.Fatalf("stale update: changed=%t err=%v", changed, err)
		}
		if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, winner) {
			t.Fatalf("lost winning profile: %v", err)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if changed, err := UpdateObserved(path, base, winner); changed || err == nil || !strings.Contains(err.Error(), "changed during lock preparation") {
		t.Fatalf("concurrent deletion: changed=%t err=%v", changed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected deleted lock to remain absent: %v", err)
	}
}

func TestMSVCNativeProfiles(t *testing.T) {
	root := t.TempDir()
	writeSDKWorkspace(t, root)
	w, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := FromWorkspace(w)
	if err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("ab", 32)
	doc.Native = map[string]string{"x86_64-linux-gnu/debug": digest}
	for _, name := range []string{"development", "development-run", "release", "release-run", "host-development", "host-release"} {
		doc.Native["x86_64-windows-msvc/"+name] = digest
	}
	raw, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := Parse(raw); err != nil || len(saved.Native) != 7 {
		t.Fatal(err, saved.Native)
	}
	for _, key := range []string{"x86_64-windows-msvc/debug", "x86_64-windows-msvc/host-release-run", "x86_64-windows-msvc/other", "aarch64-windows-msvc/development"} {
		doc.Native[key] = digest
		if err := Validate(doc); err == nil {
			t.Fatal(key)
		}
		delete(doc.Native, key)
	}
}
