package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

const packageBundleSchema = "fairyc.package-bundle/v1"
const maxPackageBundle = 32 << 20

type bundleIdentity struct {
	Compiler string `json:"compiler"`
	Lock     string `json:"lock_sha256"`
	Target   string `json:"target"`
	Profile  string `json:"profile"`
	Native   string `json:"native_sha256"`
}
type compiledBundle struct {
	Schema string `json:"schema"`
	bundleIdentity
	Records []packagecache.Record `json:"records"`
}

func readBundleFile(root, path string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := durablefile.OpenRegular(dir, filepath.Base(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("oversized package bundle input")
	}
	return data, err
}

func runPackageBundle(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	release := len(args) > 0 && args[len(args)-1] == "--release"
	if release {
		args = args[:len(args)-1]
	}
	if len(args) > 0 {
		switch {
		case args[0] == "verify", args[0] == "build",
			args[0] == "export" && len(args) > 1,
			args[0] == "import" && len(args) > 2 && args[2] == "--trust":
			return runBundleV2(ctx, root, args, release, out, stderr)
		}
	}
	importing := len(args) == 4 && args[0] == "import"
	if !importing && (len(args) != 1 || args[0] != "export") {
		return invocationError(stderr, "expected package-bundle export or import <bundle> <signature> <trusted-public-key-hex> [--release]")
	}
	if err := transferPackageBundle(ctx, root, args[1:], release, out); err != nil {
		return packageFailure(stderr, err)
	}
	return ExitSuccess
}

func transferPackageBundle(ctx context.Context, root string, inputs []string, release bool, out io.Writer) error {
	var digest [32]byte
	w, _, err := loadWorkspaceWithLockDigest(root, true, &digest)
	if err != nil {
		return err
	}
	if checkCacheOverlapsSources(w) {
		return fmt.Errorf("package cache overlaps sources")
	}
	opt, err := stableNativeTargetOptions(ctx, stableNativeOptions{release: release})
	if err != nil {
		return err
	}
	if err := bindNativeLock(root, &opt, workspaceCompilePolicy{}, &digest); err != nil {
		return err
	}
	id, err := buildidentity.Current()
	if err != nil {
		return err
	}
	identity := bundleIdentity{id.String(), fmt.Sprintf("%x", digest), string(opt.targetID), nativeProfileName(release), opt.control.Lock.Expected}

	bundle := compiledBundle{Schema: packageBundleSchema, bundleIdentity: identity}
	importing := len(inputs) > 0
	var data, key []byte
	if importing {
		bundle, data, key, err = readSignedBundle(root, inputs, identity)
		if err != nil {
			return err
		}

	}
	temp, err := os.MkdirTemp("", "fairyc-package-bundle-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	limits := bundleLimits()
	stage, err := packagecache.NewDiskStore(temp, limits)
	if err != nil {
		return err
	}
	defer stage.Close()
	for _, r := range bundle.Records {
		if err := stage.Put(r); err != nil {
			return err
		}
	}
	cfg := workspacecompiler.Configuration{Target: opt.targetID, MaxArtifactBytes: 2 << 20, Persistent: &workspacecompiler.PersistentConfiguration{Root: temp, Limits: limits, CompilerBuild: id.String()}}
	keys, err := workspacecompiler.CheckBundle(ctx, w, cfg, importing)
	if err != nil {
		return err
	}
	if !importing {
		for _, k := range keys {
			r, ok := stage.Get(k)
			if !ok {
				return fmt.Errorf("missing compiled package")
			}
			bundle.Records = append(bundle.Records, r)
		}
		data, err = json.Marshal(bundle)
		if err != nil {
			return err
		}
		if len(data) >= maxPackageBundle {
			return fmt.Errorf("package bundle exceeds size limit")
		}
		_, err = out.Write(append(data, '\n'))
		return err
	}
	if len(keys) != len(bundle.Records) {
		return fmt.Errorf("unexpected package count")
	}
	for i, k := range keys {
		if k != bundle.Records[i].Key {
			return fmt.Errorf("package key mismatch")
		}
	}
	if err := publishBundleRecords(ctx, w.Root, ".", limits, bundle.Records); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		Schema string `json:"schema"`
		bundleIdentity
		Bundle   string `json:"bundle_sha256"`
		Signer   string `json:"signer_sha256"`
		Packages int    `json:"packages"`
	}{"fairyc.package-bundle-import/v1", identity, fmt.Sprintf("%x", sha256.Sum256(data)), fmt.Sprintf("%x", sha256.Sum256(key)), len(keys)})
}

func readSignedBundle(root string, inputs []string, identity bundleIdentity) (compiledBundle, []byte, []byte, error) {
	var empty compiledBundle
	key, err := hex.DecodeString(inputs[2])
	if err != nil || len(key) != ed25519.PublicKeySize {
		return empty, nil, nil, fmt.Errorf("expected trusted Ed25519 public key")
	}
	data, err := readBundleFile(root, inputs[0], maxPackageBundle)
	if err != nil {
		return empty, nil, nil, err
	}
	sig, err := readBundleFile(root, inputs[1], ed25519.SignatureSize)
	if err != nil {
		return empty, nil, nil, err
	}
	if !ed25519.Verify(key, data, sig) {
		return empty, nil, nil, fmt.Errorf("package bundle signature mismatch")
	}
	var decoded compiledBundle
	if err = json.Unmarshal(data, &decoded); err != nil {
		return empty, nil, nil, err
	}
	canonical, err := json.Marshal(decoded)
	if err != nil || !bytes.Equal(data, append(canonical, '\n')) || decoded.Schema != packageBundleSchema || decoded.bundleIdentity != identity || len(decoded.Records) == 0 || len(decoded.Records) > 256 {
		return empty, nil, nil, fmt.Errorf("package bundle format or identity mismatch")
	}

	return decoded, data, key, nil
}

func publishBundleRecords(ctx context.Context, root, namespace string, limits packagecache.DiskLimits, records []packagecache.Record) error {
	boundary, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer boundary.Close()
	if info, err := boundary.Lstat("build"); (err == nil && !info.IsDir()) || (err != nil && !os.IsNotExist(err)) {
		return fmt.Errorf("invalid workspace build directory")
	}
	dest, err := packagecache.NewNamespacedDiskStoreInRoot(boundary, filepath.FromSlash(checkCachePath), namespace, limits)
	if err != nil {
		return err
	}
	defer dest.Close()
	for _, r := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := dest.Put(r); err != nil {
			return err
		}
	}
	return nil
}

func bundleLimits() packagecache.DiskLimits {
	return packagecache.DiskLimits{MaxEntries: 256, MaxBytes: 64 << 20, MaxRecordBytes: 8 << 20, TempMaxAge: 24 * time.Hour}
}
