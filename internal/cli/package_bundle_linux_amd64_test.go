package cli

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

func TestSignedPackageBundle(t *testing.T) {
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	prepareNativeProfile(t, root)
	code, out, diag := runForTest([]string{"package-bundle", "export"}, root)
	if code != 0 {
		t.Fatal(diag)
	}
	pub, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"package-bundle", "import", "bundle.json", "bundle.sig", hex.EncodeToString(pub)}
	transfer := func(body, signed string, success bool) {
		t.Helper()
		writeWorkspaceFile(t, root, "bundle.json", body)
		writeWorkspaceFile(t, root, "bundle.sig", string(ed25519.Sign(private, []byte(signed))))
		code, receipt, diag := runForTest(args, root)
		if (code == 0) != success || success && !json.Valid([]byte(receipt)) {
			t.Fatalf("code %d receipt %s diag %s", code, receipt, diag)
		}
	}
	transfer(out+" ", out, false)
	var b compiledBundle
	if err := json.Unmarshal([]byte(out), &b); err != nil || len(b.Records) != 2 {
		t.Fatal(err, len(b.Records))
	}
	modified := func() {
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		s := string(data) + "\n"
		transfer(s, s, false)
	}
	b.Profile = "debug"
	modified()
	b.Profile = "development"
	b.Records[0].Artifacts[0].Data[0] ^= 1
	modified()
	if _, err := os.Stat(filepath.Join(root, checkCachePath)); !os.IsNotExist(err) {
		t.Fatal("unverified cache write")
	}
	transfer(out, out, true)
	w, _, err := loadWorkspaceWithLock(root, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := workspacecompiler.Prepare(w)
	if err != nil {
		t.Fatal(err)
	}
	result, ok := checkWorkspaceFromCache(p)
	if !ok || result.Cache.Outcome != workspacecompiler.OutcomeAllHit {
		t.Fatal(result.Cache)
	}
	if code, _, diag := runForTest([]string{"build", "--locked", "--cache"}, root); code != 0 {
		t.Fatal(diag)
	}
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer; pub fn i32 value(){return 44;}")
	transfer(out, out, false)
}

func TestSignedPackageBundleV2(t *testing.T) {
	for _, generic := range []bool{false, true} {
		t.Run(fmt.Sprintf("generic-%t", generic), func(t *testing.T) {
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			source := "module main;import answer as answer;fn i32 main(){return answer::value()-42;}"
			if generic {
				source = strings.Replace(source, "value()", "value<i32>(42)", 1)
			}
			fixture := func() string {
				root := writeWorkspaceSessionFixture(t, source)
				if generic {
					writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer;pub fn T value<T>(T x){return x;}")
				}
				prepareNativeProfile(t, root)
				return root
			}
			producer, consumer := fixture(), fixture()
			code, data, diag := runForTest([]string{"package-bundle", "export", "--v2"}, producer)
			if code != 0 {
				t.Fatal(diag)
			}
			var b bundleV2
			if err := json.Unmarshal([]byte(data), &b); err != nil || len(b.Records) != 2 || b.Schema != bundleV2Schema {
				t.Fatal(err, len(b.Records))
			}
			pub, priv, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			writeWorkspaceFile(t, consumer, "packages.json", data)
			signature := ed25519.Sign(priv, []byte(data))
			trust := fmt.Sprintf(`{"schema":"fairyc.package-bundle-trust/v1","keys":[{"id":"team","publicKey":"%x","revoked":false,"packages":["example.session.app","example.session.answer"]}]}`, pub)
			writeWorkspaceFile(t, consumer, "trust.json", trust)
			run := func(op string, want int, flags ...string) bundleReport {
				t.Helper()
				args := append([]string{"package-bundle", op, "packages.json", "--trust", "trust.json"}, flags...)
				code, out, diag := runForTest(args, consumer)
				var r bundleReport
				if code != want || want != 0 && out != "" || want == 0 && (json.Unmarshal([]byte(out), &r) != nil || r.KeyID != "team" || len(r.Packages) != 2 || r.Bundle != fmt.Sprintf("%x", sha256.Sum256([]byte(data)))) {
					t.Fatalf("%v: %d %s %s", args, code, out, diag)
				}
				return r
			}
			noCache := func() {
				t.Helper()
				if _, err := os.Stat(filepath.Join(consumer, checkCachePath)); !os.IsNotExist(err) {
					t.Fatal("unexpected cache write", err)
				}
			}
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(ed25519.Sign(priv, []byte(data+" "))))
			run("import", ExitPackageFailure)
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(signature))
			for _, bad := range []string{strings.Replace(trust, "false", "true", 1), strings.Replace(trust, `,"example.session.answer"`, "", 1), strings.Replace(trust, `"revoked":false`, `"revoked":true,"revoked":false`, 1)} {
				writeWorkspaceFile(t, consumer, "trust.json", bad)
				run("import", ExitPackageFailure)
			}
			// A retired key can remain in the policy while its replacement signs.
			oldPub, oldPriv, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			rotation := strings.Replace(trust, `"keys":[`, fmt.Sprintf(`"keys":[{"id":"old","publicKey":"%x","revoked":true,"packages":["example.session.app","example.session.answer"]},`, oldPub), 1)
			writeWorkspaceFile(t, consumer, "trust.json", rotation)
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(ed25519.Sign(oldPriv, []byte(data))))
			run("verify", ExitPackageFailure)
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(signature))
			run("verify", 0)
			writeWorkspaceFile(t, consumer, "trust.json", trust)
			sourceOnly := b
			sourceOnly.Plan.Packages = slices.Clone(b.Plan.Packages)
			sourceOnly.Plan.Packages[0].SourceOnly = true
			sourceOnly.Records = b.Records[1:]
			partial, err := json.Marshal(sourceOnly)
			if err != nil {
				t.Fatal(err)
			}
			partial = append(partial, '\n')
			writeWorkspaceFile(t, consumer, "packages.json", string(partial))
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(ed25519.Sign(priv, partial)))
			code, receipt, diag := runForTest([]string{"package-bundle", "verify", "packages.json", "--trust", "trust.json"}, consumer)
			var decisions bundleReport
			if code != 0 || json.Unmarshal([]byte(receipt), &decisions) != nil || len(decisions.Packages) != 2 || decisions.Packages[0].Action != "lowered" || decisions.Packages[1].Action != "reused" {
				t.Fatal(code, receipt, diag)
			}
			noCache()
			b.Records[0].Artifacts[0].Data[0] ^= 1
			corrupted, _ := json.Marshal(b)
			corrupted = append(corrupted, '\n')
			writeWorkspaceFile(t, consumer, "packages.json", string(corrupted))
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(ed25519.Sign(priv, corrupted)))
			run("import", ExitPackageFailure)
			writeWorkspaceFile(t, consumer, "packages.json", data)
			writeWorkspaceFile(t, consumer, "packages.json.sig", string(signature))
			for _, p := range run("verify", 0).Packages {
				if p.Action != "reused" {
					t.Fatal(p)
				}
			}
			noCache()
			writeWorkspaceFile(t, consumer, "src/main.fy", strings.Replace(source, "-42", "-41-1", 1))
			prepareNativeProfile(t, consumer)
			run("verify", ExitPackageFailure, "--release")
			r := run("import", 0, "--dry-run")
			if r.Operation != "dry-run" || r.Lock == r.ProducerLock {
				t.Fatal(r)
			}
			for _, p := range r.Packages {
				if (p.UID == "example.session.app") != (p.Action == "lowered") {
					t.Fatal(p)
				}
			}
			noCache()
			r = run("build", 0)
			if r.Build == nil || r.Build.LockSHA256 != r.Lock || r.Build.NativeSHA256 != r.Native || r.NativeWork == nil || len(r.NativeWork.Steps) == 0 {
				t.Fatal(r)
			}
			image := filepath.Join(consumer, r.Build.Artifact.Path)
			bytes, err := os.ReadFile(image)
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(bytes)) != r.Build.Artifact.SHA256 {
				t.Fatal(err, r.Build)
			}
			if err := exec.Command(image).Run(); err != nil {
				t.Fatal(err)
			}
			noCache()
			run("import", 0)
			w, _, err := loadWorkspaceWithLock(consumer, true)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := workspacecompiler.Prepare(w)
			if err != nil {
				t.Fatal(err)
			}
			hit, ok := checkWorkspaceFromCache(prepared)
			if !ok || hit.Cache.Outcome != workspacecompiler.OutcomeAllHit {
				t.Fatal(hit.Cache)
			}
			// Both the producer and the imported executable return zero. Change
			// only the consumer and distinguish its output from either stale image.
			writeWorkspaceFile(t, consumer, "src/main.fy", strings.Replace(source, "-42", "-35", 1))
			prepareNativeProfile(t, consumer)
			current := run("build", 0)
			if current.Operation != "build" || current.Build == nil || current.Lock == r.Lock || current.ProducerLock != b.Lock || current.Build.Artifact.Path != r.Build.Artifact.Path {
				t.Fatalf("wrong consumer build evidence: %+v", current)
			}
			want := map[string]string{"example.session.app": "lowered", "example.session.answer": "reused"}
			for _, pkg := range current.Packages {
				action, ok := want[pkg.UID]
				if !ok || pkg.Action != action {
					t.Fatalf("unexpected package decision: %+v", pkg)
				}
				delete(want, pkg.UID)
			}
			updated := readSourceFixture(t, consumer, current.Build.Artifact.Path)
			if current.Build.Artifact.SHA256 == r.Build.Artifact.SHA256 || fmt.Sprintf("%x", sha256.Sum256(updated)) != current.Build.Artifact.SHA256 {
				t.Fatal("consumer artifact does not match the new receipt")
			}
			output, err := exec.Command(image).CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 7 || len(output) != 0 {
				t.Fatalf("expected consumer exit 7, got %v %q", err, output)
			}

		})
	}
}

// Both native locks must exist before either export. Otherwise a missing
// lock masks the signed profile comparison during verification.
func TestSignedPackageBundleV2ProfileMatrix(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	prepareNativeProfile(t, root)
	prepareNativeProfile(t, root, "--release")
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	trust := fmt.Sprintf(`{"schema":"fairyc.package-bundle-trust/v1","keys":[{"id":"profiles","publicKey":"%x","revoked":false,"packages":["example.session.app","example.session.answer"]}]}`, pub)
	writeWorkspaceFile(t, root, "trust.json", trust)
	profiles := []struct {
		name  string
		flags []string
	}{{"development", nil}, {"release", []string{"--release"}}}
	for _, from := range profiles {
		code, data, diag := runForTest(append([]string{"package-bundle", "export", "--v2"}, from.flags...), root)
		var bundle bundleV2
		if code != 0 || diag != "" || json.Unmarshal([]byte(data), &bundle) != nil || bundle.Profile != from.name {
			t.Fatalf("export %s: %d %s", from.name, code, diag)
		}
		file := from.name + ".json"
		writeWorkspaceFile(t, root, file, data)
		writeWorkspaceFile(t, root, file+".sig", string(ed25519.Sign(priv, []byte(data))))
		for _, to := range profiles {
			t.Run(from.name+"-to-"+to.name, func(t *testing.T) {
				args := append([]string{"package-bundle", "verify", file, "--trust", "trust.json"}, to.flags...)
				code, out, diag := runForTest(args, root)
				if from.name != to.name {
					if code != ExitPackageFailure || out != "" || !strings.Contains(diag, "bundle compiler, root, target or profile mismatch") {
						t.Fatalf("wrong rejection: %d %s %s", code, out, diag)
					}
					return
				}
				var report bundleReport
				if code != 0 || diag != "" || json.Unmarshal([]byte(out), &report) != nil || report.Profile != from.name || report.Native != bundle.Native || report.Lock != bundle.Lock || report.ProducerLock != report.Lock || report.ProducerNative != report.Native {
					t.Fatalf("matching profile: %d %s %s", code, out, diag)
				}
			})
		}
	}
}

func TestSignedPackageBundleMixed(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	main := "module main; import leaf as leaf; import mid as mid; import answer as answer; fn i32 main(){return mid::value()+leaf::value()+answer::value()-46;}"
	root := writeWorkspaceSessionFixture(t, main)
	writeWorkspaceFile(t, root, "src/mid.fy", "module mid; import special as special; pub fn i32 value(){return special::value();}")
	writeWorkspaceFile(t, root, "src/special.fy", "module special; @inline pub fn i32 value(){return 1;}")
	writeWorkspaceFile(t, root, "src/leaf.fy", "module leaf; pub fn i32 value(){return 2;}")
	prepareNativeProfile(t, root)
	run := func(want int, args ...string) string {
		t.Helper()
		code, out, diag := runForTest(append([]string{"package-bundle"}, args...), root)
		if code != want {
			t.Fatalf("%v returned %d: %s %s", args, code, diag, out)
		}
		return out
	}
	run(ExitPackageFailure, "export", "--v2")
	data := run(0, "export", "--v2", "--mixed-modules")
	var b bundleV2
	if err := json.Unmarshal([]byte(data), &b); err != nil || len(b.Records) != 1 || !b.Mixed {
		t.Fatal(err, len(b.Records))
	}
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "trust.json", fmt.Sprintf(`{"schema":"fairyc.package-bundle-trust/v1","keys":[{"id":"team","publicKey":"%x","revoked":false,"packages":["example.session.app","example.session.answer"]}]}`, pub))
	sign := func(payload string) {
		writeWorkspaceFile(t, root, "packages.json", payload)
		writeWorkspaceFile(t, root, "packages.json.sig", string(ed25519.Sign(priv, []byte(payload))))
	}
	sign(data)
	run(ExitPackageFailure, "verify", "packages.json", "--trust", "trust.json")
	check := func(op string, want int, extra ...string) bundleReport {
		t.Helper()
		args := append([]string{op, "packages.json", "--trust", "trust.json"}, extra...)
		out := run(0, append(args, "--mixed-modules")...)
		var report bundleReport
		if err := json.Unmarshal([]byte(out), &report); err != nil || report.ModulesReused != want {
			t.Fatal(err, out)
		}
		return report
	}
	check("verify", 1)
	original := b.Records[0].Artifacts[0].Data
	b.Records[0].Artifacts[0].Data = []byte("{}")
	broken, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	sign(string(broken) + "\n")
	run(ExitPackageFailure, "import", "packages.json", "--trust", "trust.json", "--mixed-modules")
	b.Records[0].Artifacts[0].Data = original
	sign(data)
	writeWorkspaceFile(t, root, "src/special.fy", "module special; @inline pub fn i32 value(){return 2;}")
	prepareNativeProfile(t, root)
	check("import", 1, "--dry-run")
	report := check("build", 1)
	if report.Build == nil {
		t.Fatal("missing receipt")
	}
	if err := exec.Command(filepath.Join(root, report.Build.Artifact.Path)).Run(); err != nil {
		t.Fatal(err)
	}
	check("import", 1)
	writeWorkspaceFile(t, root, "src/leaf.fy", "module leaf; pub fn i32 value(){return 4;}")
	prepareNativeProfile(t, root)
	check("verify", 0)
	for i, p := range b.Plan.Packages {
		if len(p.Modules) == 0 {
			continue
		}
		if p.Modules[0].Path != "leaf.fy" {
			t.Fatal(p.Modules)
		}
		b.Plan.Packages[i].Modules[0].Path = "../leaf.fy"
	}
	bad, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	sign(string(bad) + "\n")
	run(ExitPackageFailure, "verify", "packages.json", "--trust", "trust.json", "--mixed-modules")
}
