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
	"io/fs"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/moduleinterface"
	"github.com/0disoft/fairyc/internal/packagecache"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/packagesource"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
)

const bundleV2Schema = "fairyc.package-bundle/v2"

type bundleV2 struct {
	Mixed  bool   `json:"mixed_modules,omitempty"`
	Schema string `json:"schema"`
	bundleIdentity
	Root    string                       `json:"root"`
	Plan    workspacecompiler.BundlePlan `json:"plan"`
	Records []packagecache.Record        `json:"records"`
}
type bundleDecision struct {
	UID        string `json:"uid"`
	Coordinate string `json:"coordinate"`
	Source     string `json:"source"`
	Action     string `json:"action"`
}
type bundleReport struct {
	ModulesReused int `json:"modules_reused,omitempty"`
	reused        int
	Schema        string `json:"schema"`
	Operation     string `json:"operation"`
	bundleIdentity
	Trust          string                           `json:"trust_sha256"`
	ProducerNative string                           `json:"producer_native_sha256"`
	ProducerLock   string                           `json:"producer_lock_sha256"`
	Bundle         string                           `json:"bundle_sha256"`
	Signer         string                           `json:"signer_sha256"`
	KeyID          string                           `json:"key_id"`
	Packages       []bundleDecision                 `json:"packages"`
	Build          *workspaceBuildReceipt           `json:"build,omitempty"`
	NativeWork     *cdriver.NativeBuildObservations `json:"native_work,omitempty"`
}

func readTrustedBundle(root, file, trust string, report *bundleReport) (bundleV2, error) {
	var b bundleV2
	policy, err := readBundleFile(root, trust, packagesource.MaxTrustBytes)
	if err != nil {
		return b, err
	}
	data, err := readBundleFile(root, file, maxPackageBundle)
	if err != nil {
		return b, err
	}
	sig, err := readBundleFile(root, file+".sig", ed25519.SignatureSize)
	if err != nil {
		return b, err
	}
	signer, err := packagesource.VerifyBundleSignature(policy, data, sig)
	if err != nil {
		return b, err
	}
	if err = json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	canonical, err := json.Marshal(b)
	if err != nil || !bytes.Equal(data, append(canonical, '\n')) || b.Schema != bundleV2Schema || len(b.Records) == 0 || len(b.Records) > 256 || len(b.Plan.Packages) > 256 {
		return b, fmt.Errorf("invalid canonical v2 package bundle")
	}
	if !validSHA256Hex(b.Lock) || !validSHA256Hex(b.Native) || strings.ToLower(b.Lock) != b.Lock || strings.ToLower(b.Native) != b.Native {
		return b, fmt.Errorf("invalid producer digests")
	}
	seen := map[string]bool{}
	keys := map[packagecache.Key]bool{}
	n := 0
	stagingRecords := len(b.Records)
	for _, p := range b.Plan.Packages {
		if !slices.Contains(signer.Packages, p.UID) {
			return b, fmt.Errorf("signer %s not authorized for %s", signer.ID, p.UID)
		}
		if _, err := packagecontent.ParseDigest(p.Source); err != nil {
			return b, err
		}
		if _, err := moduleinterface.ParseHash(p.Interface); err != nil {
			return b, err
		}
		if p.Generic != "" {
			if _, err := moduleinterface.ParseGenericHash(p.Generic); err != nil {
				return b, err
			}
		}
		if _, err := packagegraph.ParseCoordinateID(p.Coordinate); err != nil || seen[p.Coordinate] {
			return b, fmt.Errorf("invalid bundle package coordinate")
		}
		seen[p.Coordinate] = true
		if b.Mixed {
			if p.Key != nil {
				stagingRecords++
				if stagingRecords > 256 {
					return b, fmt.Errorf("mixed bundle exceeds 256 staging records")
				}
			}
			if p.Key != nil && !p.SourceOnly || p.Key == nil && len(p.Modules) > 0 {
				return b, fmt.Errorf("invalid mixed package owner")
			}
			for i, m := range p.Modules {
				if !fs.ValidPath(m.Path) || !strings.HasSuffix(m.Path, ".fy") || i > 0 && m.Path <= p.Modules[i-1].Path {
					return b, fmt.Errorf("invalid module path or order")
				}
				if n >= len(b.Records) || b.Records[n].Key != m.Key || keys[m.Key] || b.Records[n].PublicInterface.String() != p.Interface {
					return b, fmt.Errorf("invalid module record ownership")
				}
				keys[m.Key] = true
				n++
			}
		} else if len(p.Modules) != 0 {
			return b, fmt.Errorf("unexpected module records")
		}
		if p.SourceOnly && p.Key == nil {
			return b, fmt.Errorf("missing source-only package key")
		}
		if p.Key == nil || p.SourceOnly {
			continue
		}
		if n >= len(b.Records) || b.Records[n].Key != *p.Key || keys[*p.Key] {
			return b, fmt.Errorf("bundle record ownership mismatch")
		}
		keys[*p.Key] = true
		n++
	}
	if n != len(b.Records) || !seen[b.Root] {
		return b, fmt.Errorf("bundle package graph mismatch")
	}
	for _, p := range b.Plan.Packages {
		for _, dep := range p.Dependencies {
			if !seen[dep] {
				return b, fmt.Errorf("unknown bundle dependency")
			}
		}
	}
	key, _ := hex.DecodeString(signer.PublicKey)
	report.Bundle = fmt.Sprintf("%x", sha256.Sum256(data))
	report.Signer = fmt.Sprintf("%x", sha256.Sum256(key))
	report.KeyID = signer.ID
	report.ProducerLock = b.Lock
	report.ProducerNative = b.Native
	report.Trust = fmt.Sprintf("%x", sha256.Sum256(policy))
	return b, nil
}

func runBundleV2(ctx context.Context, root string, args []string, release bool, out, stderr io.Writer) int {
	op := args[0]
	exporting := op == "export"
	mixed := len(args) > 1 && args[len(args)-1] == "--mixed-modules"
	if mixed {
		args = args[:len(args)-1]
	}
	if op == "import" && len(args) == 5 && args[4] == "--dry-run" {
		op = "dry-run"
		args = args[:4]
	}
	if exporting && (len(args) != 2 || args[1] != "--v2") || !exporting && (len(args) != 4 || args[2] != "--trust" || args[1] == "" || args[3] == "" || strings.HasPrefix(args[1], "-") || strings.HasPrefix(args[3], "-")) {
		return invocationError(stderr, "expected package-bundle export --v2 or verify/import/build <bundle> --trust <policy> [--dry-run for import] [--mixed-modules] [--release]")
	}
	fail := func(err error) int { return packageFailure(stderr, err) }
	report := bundleReport{Schema: "fairyc.package-bundle-report/v1", Operation: op}
	var signed bundleV2
	var err error
	if !exporting {
		signed, err = readTrustedBundle(root, args[1], args[3], &report)
		if err != nil {
			return fail(err)
		}
	}
	if !exporting && signed.Mixed != mixed {
		return fail(fmt.Errorf("bundle and --mixed-modules selection differ"))
	}
	var digest [32]byte
	w, lockState, err := loadWorkspaceWithLockDigest(root, true, &digest)
	if err != nil {
		return fail(err)
	}
	if checkCacheOverlapsSources(w) {
		return fail(fmt.Errorf("package cache overlaps sources"))
	}
	rootID, err := w.RootPackageID()
	if err != nil {
		return fail(err)
	}
	coords, err := w.PackageCoordinates()
	if err != nil {
		return fail(err)
	}
	var metrics *cdriver.NativeBuildMetrics
	if op == "build" {
		ctx, metrics = cdriver.ObserveNativeBuild(ctx)
	}
	opt, err := stableNativeTargetOptions(ctx, stableNativeOptions{locked: true, release: release})
	if err != nil {
		return fail(err)
	}
	if err = bindNativeLock(root, &opt, workspaceCompilePolicy{}, &digest); err != nil {
		return fail(err)
	}
	compilerID, err := buildidentity.Current()
	if err != nil {
		return fail(err)
	}
	report.bundleIdentity = bundleIdentity{compilerID.String(), fmt.Sprintf("%x", digest), string(opt.targetID), nativeProfileName(release), opt.control.Lock.Expected}
	current := bundleV2{Mixed: mixed, Schema: bundleV2Schema, bundleIdentity: report.bundleIdentity, Root: coords[rootID].String()}
	if !exporting && (signed.Root != current.Root || signed.Compiler != current.Compiler || signed.Target != current.Target || signed.Profile != current.Profile) {
		return fail(fmt.Errorf("bundle compiler, root, target or profile mismatch"))
	}
	temp, err := os.MkdirTemp("", "fairyc-bundle-v2-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(temp)
	limits := bundleLimits()
	cfg := workspacecompiler.Configuration{Target: opt.targetID, MaxArtifactBytes: 2 << 20, Persistent: &workspacecompiler.PersistentConfiguration{Root: temp, CompilerBuild: current.Compiler, Limits: limits, ReusePartial: true}}

	check := workspacecompiler.CheckBundleV2
	if mixed {
		check = workspacecompiler.CheckMixedBundleV2
	}
	checked, err := check(ctx, w, cfg, func(plan workspacecompiler.BundlePlan) error {
		current.Plan = plan
		if exporting {
			return nil
		}
		return report.stageMatching(ctx, temp, plan, signed)
	})
	if err != nil {
		return fail(err)
	}
	if checked.Cache.Hits != report.reused || mixed && checked.Cache.ModulesReused != report.ModulesReused {
		return fail(fmt.Errorf("staged bundle reuse mismatch"))
	}
	if exporting || op == "import" || op == "dry-run" {
		stage, err := packagecache.NewNamespacedDiskStore(temp, current.Plan.Namespace, limits)
		if err != nil {
			return fail(err)
		}
		defer stage.Close()
		skipped := checked.Cache.StoreSkipped
		if mixed {
			skipped = 0
		}
		for i, p := range current.Plan.Packages {
			if mixed {
				var available []workspacecompiler.BundleModule
				for _, m := range p.Modules {
					r, ok := stage.GetWithOptions(m.Key, packagecache.DiskGetOptions{Context: ctx})
					if ctx.Err() != nil {
						return fail(ctx.Err())
					}
					if ok {
						current.Records = append(current.Records, r)
						available = append(available, m)
					}
				}
				current.Plan.Packages[i].Modules = available
				continue
			}
			if p.Key == nil {
				continue
			}
			r, ok := stage.GetWithOptions(*p.Key, packagecache.DiskGetOptions{Context: ctx})
			if ctx.Err() != nil {
				return fail(ctx.Err())
			}
			if !ok && skipped > 0 {
				current.Plan.Packages[i].SourceOnly = true
				skipped--
				continue
			}
			if !ok {
				return fail(fmt.Errorf("missing verified record for %s", p.UID))
			}
			current.Records = append(current.Records, r)
		}
		if skipped != 0 || len(current.Records) == 0 && (!mixed || exporting) {
			return fail(fmt.Errorf("no complete set of cacheable package records"))
		}
		if exporting {
			data, err := json.Marshal(current)
			if err != nil || len(data) >= maxPackageBundle {
				return fail(fmt.Errorf("bundle encoding or size limit"))
			}
			if _, err = out.Write(append(data, '\n')); err != nil {
				return outputError(stderr)
			}
			return ExitSuccess
		}
		if err = bindNativeLock(root, &opt, workspaceCompilePolicy{}, &digest); err != nil {
			return fail(err)
		}
		if op == "import" && len(current.Records) > 0 {
			if err = publishBundleRecords(ctx, w.Root, current.Plan.Namespace, limits, current.Records); err != nil {
				return fail(err)
			}
		}
	}
	if op == "build" {
		// Use the exact staged program. An unrelated local cache or image hit
		// must never be attributed to the signed producer.
		policy := workspaceCompilePolicy{stableDiagnostics: true}
		lowered, code := lowerVerifiedExecutable(w, lockState, policy, "bundle C-emission", checked.Compiler.MIR, stderr)
		if code != ExitSuccess {
			return code
		}
		opt, err = loadWorkspaceNativeInputs(root, opt)
		if err != nil {
			return buildFailure(stderr, err)
		}
		plan, code := prepareLoweredNative(lowered, opt, policy, stderr)
		if code != ExitSuccess {
			return code
		}
		native, code := plan.compile(stderr)
		if code != ExitSuccess {
			return code
		}
		inputs := verifiedWorkspaceBuildInputs(w, digest)
		inputs.NativeSHA256 = current.Native
		inputs.NativeInputs = describeWorkspaceNativeInputs(opt)
		compiled := compiledNativeWorkspace{nativeCompilation: native, inputs: inputs}
		output := path.Join("build", lowered.rootPackageName+compiled.target.ExecutableSuffix)
		if err = bindNativeLock(root, &opt, policy, &digest); err != nil {
			return fail(err)
		}
		if err = publishBuildArtifactWithOptions(root, output, compiled.artifact.Bytes, true, buildPublicationOptions{Context: ctx}); err != nil {
			return buildFailure(stderr, err)
		}
		receipt := describeWorkspaceBuild(output, current.Profile, compiled)
		report.Build = &receipt
		observations := metrics.Observations()
		report.NativeWork = &observations
	}
	if err = json.NewEncoder(out).Encode(report); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

// Stage only locally derived keys. The final hit count is checked before
// exposing these decisions or publishing any records to the workspace.
func (report *bundleReport) stageMatching(ctx context.Context, temp string, plan workspacecompiler.BundlePlan, signed bundleV2) error {
	if plan.ABI != signed.Plan.ABI || plan.SDK != signed.Plan.SDK || plan.Runtime != signed.Plan.Runtime || plan.Language != signed.Plan.Language || plan.Namespace != signed.Plan.Namespace {
		return fmt.Errorf("bundle ABI, SDK or language mismatch")
	}
	stage, e := packagecache.NewNamespacedDiskStore(temp, plan.Namespace, bundleLimits())
	if e != nil {
		return e
	}
	defer stage.Close()
	batch := stage.BeginBatch()
	defer batch.Close()
	incoming := map[string]workspacecompiler.BundlePackage{}
	records := map[packagecache.Key]packagecache.Record{}
	for _, p := range signed.Plan.Packages {
		incoming[p.Coordinate] = p
	}
	for _, r := range signed.Records {
		records[r.Key] = r
	}
	for _, p := range plan.Packages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		action := "interface-only"
		if p.Key != nil {
			action = "lowered"
			if signed.Mixed {
				old := incoming[p.Coordinate]
				if old.UID == p.UID && old.Interface == p.Interface && reflect.DeepEqual(old.Ownership, p.Ownership) {
					for _, m := range p.Modules {
						if !slices.Contains(old.Modules, m) {
							continue
						}
						if err := batch.Put(records[m.Key]); err != nil {
							return err
						}
						report.ModulesReused++
						action = "partial"
					}
				}
			}
			if old, ok := incoming[p.Coordinate]; ok && !old.SourceOnly && old.Key != nil && *old.Key == *p.Key {
				if !reflect.DeepEqual(old, p) {
					return fmt.Errorf("inconsistent signed metadata for %s", p.UID)
				}
				if err := stage.Put(records[*p.Key]); err != nil {
					return err
				}
				action = "reused"
				report.reused++
			}
		}
		report.Packages = append(report.Packages, bundleDecision{p.UID, p.Coordinate, p.Source, action})
	}
	return batch.Close()
}
