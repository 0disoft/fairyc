package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/target"
)

func emitBatch(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	schema := flagSchema{Command: "emit-batch", Experimental: true, Flags: []flagDefinition{{Name: "--target", Kind: flagScalar}, {Name: "--layout", Kind: flagScalar}, {Name: "--export", Kind: flagScalar}, {Name: "--simd128"}, {Name: "--scalar"}, {Name: "--workers", Kind: flagScalar}, {Name: "--locked"}}, Required: []string{"--target", "--layout", "--export"}}
	values := map[string]string{}
	flags, err := parseCommandFlags(args, schema, func(k, v string) error { values[k] = v; return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	if flags["--simd128"] && flags["--scalar"] {
		return invocationError(stderr, "choose either --simd128 or --scalar")
	}
	id := target.ID(values["--target"])
	switch id {
	case target.X8664LinuxGNU, target.X8664WindowsMSVC, target.Wasm32Emscripten:
	default:
		return invocationError(stderr, "unsupported batch target")
	}
	workers := 0
	if s, ok := values["--workers"]; ok {
		workers, err = strconv.Atoi(s)
		if err != nil || len(s) != 1 || (workers != 1 && workers != 2 && workers != 4 && workers != 8) || id == target.X8664WindowsMSVC {
			return invocationError(stderr, "--workers requires 1, 2, 4 or 8 on Linux amd64 or Emscripten")
		}
	}
	mode := values["--layout"]
	if mode != "aos" && mode != "soa" {
		return invocationError(stderr, "expected --layout aos or soa")
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true, selection: id}
	ws, _, _, code := loadForLowering(root, flags["--locked"], policy, stderr)
	if code != ExitSuccess {
		return code
	}
	if ws.Packages[0].Manifest.Package.Language != source.LanguageV4 {
		return invocationError(stderr, "batch requires fairyc-language/24")
	}
	program, code := checkWorkspaceMIR(ws, policy, "batch", stderr)
	if code != ExitSuccess {
		return code
	}
	pkg, err := ws.RootPackageID()
	if err != nil {
		return buildFailure(stderr, err)
	}
	// Linux amd64 passed both workload gates. Other hosts require opt-in.
	vector := flags["--simd128"] || (id == target.X8664LinuxGNU && mode == "soa" && !flags["--scalar"])
	bundle, err := cbackend.EmitBatch(ctx, program, hir.QualifiedModulePath(pkg, values["--export"]), id, mode, vector, workers)
	if err != nil {
		return buildFailure(stderr, err)
	}
	files := []cABILibraryMember{{"batch.c", []byte(bundle.Source)}, {"batch.h", []byte(bundle.Header)}, {"batch.json", bundle.Plan}}
	if id == target.Wasm32Emscripten {
		files = append(files, cABILibraryMember{"batch.mjs", []byte(bundle.Binding)})
		if workers > 0 {
			files = append(files, cABILibraryMember{"frame.mjs", []byte(bundle.Frame)}, cABILibraryMember{"worker.mjs", []byte(bundle.Worker)})
		}
	}
	data, err := zipLibraryMembers(files)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if flags["--simd128"] {
		mode += "-simd128"
	} else if flags["--scalar"] {
		mode += "-scalar"
	}
	if workers > 0 {
		mode += "-w" + strconv.Itoa(workers)
	}
	path := "build/batch/" + string(id) + "-" + mode + ".zip"
	if err = publishBuildArtifactWithOptions(root, path, data, true, buildPublicationOptions{Context: ctx, Mode: 0600}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err = fmt.Fprintln(out, "built:", path); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
