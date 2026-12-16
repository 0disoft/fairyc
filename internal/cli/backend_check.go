package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"github.com/0disoft/fairyc/internal/target"
)

func checkBackend(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	var k backend.Kind
	var id target.ID
	locked, report := false, false
	for len(args) > 0 {
		switch {
		case args[0] == "--report" && !report:
			report = true
			args = args[1:]
		case args[0] == "--locked" && !locked:
			locked = true
			args = args[1:]
		case args[0] == "--backend" && k == "" && len(args) > 1 && args[1] != "":
			k = backend.Kind(args[1])
			args = args[2:]
		case args[0] == "--target" && id == "" && len(args) > 1 && args[1] != "":
			id = target.ID(args[1])
			args = args[2:]
		default:
			return invocationError(stderr, "expected check --backend <c|native|interpreter> [--target <id>] [--locked]")
		}
	}
	if id == "" {
		id = target.X8664LinuxGNU
	}
	if !backend.Supports(k, id) {
		return invocationError(stderr, fmt.Sprintf("unsupported backend %q for %s", k, id))
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	workspace, state, digest, code := loadForLowering(root, locked, policy, stderr)
	if code != ExitSuccess {
		return code
	}
	w, code := lowerFromSnapshot(workspace, state, digest, policy, "backend check", stderr)
	if code != ExitSuccess {
		return code
	}
	var err error
	if k == backend.Native {
		projected, _ := reachableSDK(w.program, workspace, w.sdkStorage)
		_, err = llvmbackend.GenerateWorkspace(projected, w.entryName, id, true, nil, w.sdkStorage, 0, nil, sdkPackage(workspace))
	} else {
		err = backend.Check(w.program, k, id)
		if err == nil {
			switch k {
			case backend.C:
				profile, ok := workspaceEmissionProfile(id)
				if !ok {
					return invocationError(stderr, "unknown C profile")
				}
				err = cbackend.CheckApplication(ctx, w.program, w.entryName, profile, w.sdkStorage)
			case backend.Interpreter:
				_, err = interpreter.Prepare(w.program)
			}
		}
	}
	if report {
		status, reason, detail, code := "ok", "verified", "", ExitSuccess
		if err != nil {
			status, reason, detail, code = "unsupported", "program-incompatible", err.Error(), ExitInvalidInvocation
		}
		if json.NewEncoder(out).Encode(map[string]any{"schemaVersion": "fairyc.backend-check/v1", "target": id, "backend": k, "status": status, "reason": reason, "detail": detail, "features": backend.Features(k, id)}) != nil {
			return outputError(stderr)
		}
		return code
	}
	if err != nil {
		return subsetCapabilityError(stderr, string(k), err)
	}
	if _, err = fmt.Fprintf(out, "check ok: %s (%s, %d functions, lock %s)\n", k, id, len(w.program.Functions), w.lockState); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func doctorRV(id target.ID, asJSON bool, out, stderr io.Writer) int {
	tools := []string{"clang"}
	if id == target.RISCV64LinuxGNU {
		tools = append(tools, "riscv64-linux-gnu-gcc", "qemu-riscv64")
	}
	found := map[string]bool{}
	var lines []string
	for _, tool := range tools {
		_, err := exec.LookPath(tool)
		found[tool] = err == nil
		lines = append(lines, fmt.Sprintf("%s on PATH: %t", tool, err == nil))
	}
	var err error
	if asJSON {
		err = json.NewEncoder(out).Encode(map[string]any{"schema": "fairyc.rv-doctor/v1", "target": id, "preview": true, "c": backend.Supports(backend.C, id), "native": backend.Supports(backend.Native, id), "tools": found})
	} else {
		_, err = fmt.Fprintf(out, "%s preview (c=%t native=%t)\n%s\n", id, backend.Supports(backend.C, id), backend.Supports(backend.Native, id), strings.Join(lines, "\n"))
	}
	if err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
