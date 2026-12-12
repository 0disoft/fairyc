package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const workspaceBuildReceiptSchema = "fairyc.workspace-build-receipt/v2"

type nativeInputDigest struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func describeNativeInput(file nativeinput.File) nativeInputDigest {
	return nativeInputDigest{Path: file.Name, SHA256: file.SHA256()}
}

type workspaceBuildReceipt struct {
	Schema    string                  `json:"schema"`
	Target    string                  `json:"target"`
	Profile   string                  `json:"profile"`
	Artifact  nativeInputDigest       `json:"artifact"`
	Toolchain workspaceBuildToolchain `json:"toolchain"`
	workspaceBuildInputs
}

type workspaceBuildInputs struct {
	NativeSHA256 string                `json:"nativeSha256"`
	LockSHA256   string                `json:"lockSha256"`
	SDK          *workspaceBuildSDK    `json:"sdk"`
	NativeInputs workspaceNativeInputs `json:"nativeInputs"`
}

type workspaceBuildSDK struct {
	Identity     string `json:"identity"`
	Version      string `json:"version"`
	RuntimeABI   string `json:"runtimeAbi"`
	SourceDigest string `json:"sourceDigest"`
}

type workspaceNativeInputs struct {
	Scope string              `json:"scope"`
	Files []nativeInputDigest `json:"files"`
}

type workspaceBuildToolchain struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Libc    string `json:"libc,omitempty"`
}

func verifiedWorkspaceBuildInputs(workspace workspaceloader.Workspace, lockHash [sha256.Size]byte) *workspaceBuildInputs {
	inputs := &workspaceBuildInputs{LockSHA256: hex.EncodeToString(lockHash[:])}
	if pkg, found := workspace.Package(sdkstdlib.PackagePath); found && pkg.SourceKind == workspaceloader.SourceKindSDK {
		inputs.SDK = &workspaceBuildSDK{
			Identity: pkg.SDKIdentity, Version: pkg.Manifest.Package.Version, RuntimeABI: pkg.RuntimeABI, SourceDigest: pkg.Digest.String(),
		}
	}
	return inputs
}

func describeWorkspaceNativeInputs(options workspaceTargetOptions) workspaceNativeInputs {
	inputs := workspaceNativeInputs{Scope: "declared", Files: []nativeInputDigest{}}
	var files []nativeinput.File
	var closure *nativeinput.Closure
	switch {
	case options.windows != nil:
		files, closure = options.windows.Files(), options.windows.Verified
	case options.linux != nil:
		files, closure = options.linux.Files(), options.linux.Verified
	}
	if closure != nil {
		inputs.Scope = "verified-local"
		files = append(files, closure.Manifest)
		files = append(files, closure.Files...)
	}
	for _, file := range files {
		inputs.Files = append(inputs.Files, describeNativeInput(file))
	}
	slices.SortFunc(inputs.Files, func(a, b nativeInputDigest) int { return strings.Compare(a.Path, b.Path) })
	return inputs
}

func writeWorkspaceBuildReceipt(stdout io.Writer, output, profile string, compiled compiledNativeWorkspace) error {
	return json.NewEncoder(stdout).Encode(describeWorkspaceBuild(output, profile, compiled))
}

func describeWorkspaceBuild(output, profile string, compiled compiledNativeWorkspace) workspaceBuildReceipt {
	digest := sha256.Sum256(compiled.artifact.Bytes)
	toolchain := compiled.artifact.Toolchain
	return workspaceBuildReceipt{
		Schema: workspaceBuildReceiptSchema, Target: string(compiled.target.ID), Profile: profile,
		Artifact:             nativeInputDigest{Path: output, SHA256: hex.EncodeToString(digest[:])},
		Toolchain:            workspaceBuildToolchain{Name: toolchain.Name, Version: toolchain.Version, Libc: toolchain.Libc},
		workspaceBuildInputs: *compiled.inputs,
	}
}
