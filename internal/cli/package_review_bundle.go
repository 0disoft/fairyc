package cli

import (
	"context"
	"io"
)

type registryReviewReplayReceipt struct {
	Effects      *registryEffectDelta `json:"effects,omitempty"`
	Schema       string               `json:"schema"`
	BundleSchema string               `json:"bundleSchema"`
	BundleSHA256 string               `json:"bundleSha256"`
	Result       string               `json:"result"`
	Workspace    string               `json:"workspace,omitempty"`
	Lock         registryReviewLock   `json:"lock"`
	Check        string               `json:"check"`
}

func runStableReviewBundle(ctx context.Context, args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		switch args[0] {
		case "verify-build":
			return runVerifyReviewedBuild(ctx, args[1:], sourceRoot, stdout, stderr)
		case "pack-build":
			return runPackReviewedBuild(ctx, args[1:], sourceRoot, stdout, stderr)
		case "verify-handoff":
			return runVerifyBuildHandoff(ctx, args[1:], sourceRoot, stdout, stderr)
		case "export", "replay":
			return runRegistryReviewTransfer(ctx, "registry-update-review-"+args[0], args[1:], sourceRoot, stdout, stderr, true)
		}
	}
	return invocationError(stderr, "review-bundle requires export, replay or verify-build, pack-build or verify-handoff")
}

func (transfer registryReviewTransfer) replayReceipt(report registryBatchUpdateReview) registryReviewReplayReceipt {
	result := "verified"
	if transfer.workspaceOutput != "" {
		result = "published"
	}
	return registryReviewReplayReceipt{
		Schema: "fairyc.registry-review-replay/v1", BundleSchema: transfer.replay.Schema, BundleSHA256: transfer.bundleSHA256,
		Result: result, Workspace: transfer.workspaceOutput, Lock: report.Lock, Check: report.Check,
	}
}
