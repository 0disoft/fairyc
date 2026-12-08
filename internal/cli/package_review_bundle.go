package cli

import "io"

type registryReviewReplayReceipt struct {
	Schema       string             `json:"schema"`
	BundleSchema string             `json:"bundleSchema"`
	BundleSHA256 string             `json:"bundleSha256"`
	Result       string             `json:"result"`
	Workspace    string             `json:"workspace,omitempty"`
	Lock         registryReviewLock `json:"lock"`
	Check        string             `json:"check"`
}

func runStableReviewBundle(args []string, sourceRoot string, stdout, stderr io.Writer) int {
	if len(args) != 0 && args[0] == "verify-build" {
		return runVerifyReviewedBuild(args[1:], sourceRoot, stdout, stderr)
	}
	if len(args) == 0 || args[0] != "export" && args[0] != "replay" {
		return invocationError(stderr, "review-bundle requires export, replay or verify-build")
	}
	return runRegistryReviewTransfer("registry-update-review-"+args[0], args[1:], sourceRoot, stdout, stderr, true)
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
