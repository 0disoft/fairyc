package cli

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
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
