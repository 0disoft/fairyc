package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagesource"
)

const (
	registryReviewBundleSchema         = "fairyc.registry-review-bundle/v1"
	registryNativeReviewBundleSchema   = "fairyc.registry-review-bundle/v2"
	registryVerifiedReviewBundleSchema = "fairyc.registry-review-bundle/v3"
)

type registryReviewEvidence struct {
	Schema           string                      `json:"schema"`
	SourcePlanSHA256 string                      `json:"sourcePlanSha256"`
	Review           registryBatchUpdateReview   `json:"review"`
	NativeInputs     []registryReviewNativeInput `json:"nativeInputs,omitempty"`
}

type registryReviewExportReceipt struct {
	Schema string `json:"schema"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type registryReviewTransfer struct {
	bundle          packagesource.ReviewBundle
	output          string
	workspaceOutput string
	replay          *registryReviewEvidence
	stableReplay    bool
	bundleSHA256    string
	verifyNative    bool
	build           bool
	release         bool
	single          bool
}

func runRegistryReviewTransfer(ctx context.Context, command string, args []string, sourceRoot string, stdout, stderr io.Writer, stable bool) int {
	var effects string
	export := command == "registry-update-review-export"
	transfer := registryReviewTransfer{stableReplay: stable && !export}
	if stable {
		command = "review-bundle " + strings.TrimPrefix(command, "registry-update-review-")
	}
	if export {
		if stable && len(args) > 5 {
			flags, err := parseCommandFlags(args[5:], flagSchema{Command: command,
				Flags: []flagDefinition{{Name: "--verify-native", Kind: flagSwitch}, {Name: "--single", Kind: flagSwitch}},
			}, func(string, string) error { return nil })
			if err != nil {
				return invocationError(stderr, err.Error())
			}
			transfer.verifyNative, transfer.single = flags["--verify-native"], flags["--single"]
			args = args[:5]
		}
		if len(args) != 5 {
			return invocationError(stderr, command+" requires trust, catalog, signature, requests and a ZIP output")
		}
		output, err := validateBuildOutput(args[4])
		if err != nil {
			return invocationError(stderr, err.Error())
		}
		if path.Ext(output) != ".zip" {
			return invocationError(stderr, command+" requires a .zip output")
		}
		transfer.output = output
	} else {
		if stable && len(args) > 3 && (args[len(args)-1] == "--effects" || args[len(args)-1] == "--deny-new-effects") {
			effects = args[len(args)-1]
			args = args[:len(args)-1]
		}
		if stable && len(args) == 7 && args[3] == "--workspace" && args[5] == "--build" && args[6] == "--release" {
			transfer.release = true
			args = args[:6]
		}
		if stable && len(args) == 6 && args[3] == "--workspace" && args[5] == "--build" {
			transfer.build = true
			args = args[:5]
		}
		if len(args) == 5 && args[3] == "--workspace" {
			if effects == "--effects" {
				return invocationError(stderr, "--effects is read-only, use --deny-new-effects with --workspace")
			}
			output, err := validateBuildOutput(args[4])
			if err != nil {
				return invocationError(stderr, err.Error())
			}
			transfer.workspaceOutput = output
			args = args[:3]
		}
		if len(args) != 3 {
			return invocationError(stderr, command+" requires trust, a review ZIP and its SHA-256, optionally followed by --workspace <build/directory>")
		}
		digest, err := hex.DecodeString(args[2])
		if err != nil || len(digest) != sha256.Size || strings.ToLower(args[2]) != args[2] {
			return invocationError(stderr, command+" requires a lowercase SHA-256 digest")
		}
		transfer.bundleSHA256 = args[2]
	}
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return packageFailure(stderr, err)
	}
	defer root.Close()
	trust, err := readPackageReview(root, args[0], packagesource.MaxTrustBytes)
	if err != nil {
		return packageFailure(stderr, err)
	}
	if export {
		transfer.bundle.Catalog, err = readPackageReview(root, args[1], packagesource.MaxCatalogBytes)
		if err != nil {
			return packageFailure(stderr, err)
		}
		transfer.bundle.Signature, err = readPackageReview(root, args[2], packagesource.MaxSignatureBytes)
		if err != nil {
			return packageFailure(stderr, err)
		}
		transfer.bundle.Requests, err = readPackageReview(root, args[3], packagesource.MaxPlanBytes)
		if err != nil {
			return packageFailure(stderr, err)
		}
	} else {
		data, err := readPackageReview(root, args[1], packagesource.MaxReviewBundleBytes)
		if err != nil {
			return packageFailure(stderr, err)
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != transfer.bundleSHA256 {
			return packageFailure(stderr, fmt.Errorf("review bundle SHA-256 does not match"))
		}
		transfer.bundle, err = packagesource.ParseReviewBundle(data)
		if err != nil {
			return packageFailure(stderr, err)
		}
		var evidence registryReviewEvidence
		if err := json.Unmarshal(transfer.bundle.Report, &evidence); err != nil {
			return packageFailure(stderr, err)
		}
		if stable && evidence.Schema == registryVerifiedReviewBundleSchema {
			transfer.verifyNative = true
		} else if evidence.Schema != registryReviewBundleSchema && evidence.Schema != registryNativeReviewBundleSchema {
			return packageFailure(stderr, fmt.Errorf("unsupported review bundle schema"))
		}
		if (evidence.Schema != registryReviewBundleSchema) != (len(evidence.NativeInputs) > 0) {
			return packageFailure(stderr, fmt.Errorf("review bundle schema does not match its native input evidence"))
		}
		transfer.single = stable && evidence.Review.Schema == registrySingleTransferReviewSchema
		transfer.replay = &evidence
	}
	bundle := transfer.bundle
	verified, err := packagesource.VerifyRegistryCatalog(trust, bundle.Catalog, bundle.Signature, time.Now().UTC())
	if err != nil {
		return packageFailure(stderr, err)
	}
	plan, err := readPackageReview(root, packagesource.FileName, packagesource.MaxPlanBytes)
	if err != nil {
		return packageFailure(stderr, err)
	}
	current, err := packagesource.Parse(plan)
	if err != nil {
		return packageFailure(stderr, err)
	}
	proposal, err := packagesource.ProposeRegistryUpdate(current, verified, bundle.Requests)
	if err != nil {
		return packageFailure(stderr, err)
	}
	return runRegistryUpdateReview(ctx, sourceRoot, root, bundle.Requests, plan, proposal, true, &transfer, effects, stdout, stderr)
}

func (transfer registryReviewTransfer) stageReplaySources(ctx context.Context, stage *os.Root) error {
	// The claimed lock binds the archives during import. The review independently
	// generates the candidate lock from the staged workspace afterwards.
	claimed := transfer.replay.Review.Lock
	document, err := lockfile.ParseReview(claimed.After)
	if err != nil {
		return err
	}
	lock, err := lockfile.MarshalReview(document)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(lock)) != claimed.AfterSHA256 {
		return fmt.Errorf("review bundle candidate lock digest differs")
	}
	if err := stage.WriteFile(lockfile.FileName, lock, 0o600); err != nil {
		return err
	}
	_, err = packagesource.ImportReviewedSources(ctx, stage, transfer.bundle.Sources)
	return err
}

func (transfer registryReviewTransfer) finish(ctx context.Context, sourceRoot string, stage *os.Root, plan []byte, review registryBatchUpdateReview, native []registryReviewNativeInput) (*registryReviewExportReceipt, error) {
	schema := registryReviewBundleSchema
	if len(native) > 0 {
		schema = registryNativeReviewBundleSchema
	}
	if transfer.verifyNative {
		schema = registryVerifiedReviewBundleSchema
	}
	if transfer.replay != nil {
		doc, err := lockfile.ParseReview(review.Lock.After)
		if err != nil {
			return nil, err
		}
		if doc.Schema != lockfile.SchemaVersion {
			// Only the old SDK's MIR function count is historical. Keep the current
			// independently checked summary in the public replay result.
			const format = "check ok: %d instance(s), %d source file(s), %d MIR function(s), lock verified"
			var instances, files, functions int
			archived := transfer.replay.Review.Check
			if n, err := fmt.Sscanf(archived, format, &instances, &files, &functions); err != nil || n != 3 || functions < 0 || fmt.Sprintf(format, instances, files, functions) != archived {
				return nil, fmt.Errorf("invalid historical review summary")
			}
			var current int
			if n, err := fmt.Sscanf(review.Check, format, &instances, &files, &current); err != nil || n != 3 || fmt.Sprintf(format, instances, files, functions) != archived {
				return nil, fmt.Errorf("archived source counts differ from migrated review")
			}
			review.Check = archived
		}
	}
	evidence, err := json.Marshal(registryReviewEvidence{
		Schema: schema, SourcePlanSHA256: fmt.Sprintf("%x", sha256.Sum256(plan)), Review: review, NativeInputs: native,
	})
	if err != nil {
		return nil, err
	}
	if transfer.replay != nil {
		if !bytes.Equal(evidence, transfer.bundle.Report) {
			return nil, fmt.Errorf("review bundle report differs from the reproduced review")
		}
		return nil, nil
	}
	bundle := transfer.bundle
	bundle.Report = evidence
	bundle.Sources, _, err = packagesource.ExportSourceBundle(ctx, stage)
	if err != nil {
		return nil, err
	}
	data, err := packagesource.MarshalReviewBundle(ctx, bundle)
	if err != nil {
		return nil, err
	}
	if err := publishBuildArtifactWithOptions(sourceRoot, transfer.output, data, false, buildPublicationOptions{Context: ctx, Mode: 0o600}); err != nil {
		return nil, err
	}
	return &registryReviewExportReceipt{Schema: "fairyc.registry-review-export/v1", Path: transfer.output, SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}
