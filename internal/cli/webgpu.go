package cli

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/interpreter"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/source"
)

func emitWebGPU(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	flags, err := parseCommandFlags(args, flagSchema{Command: "emit-webgpu", Experimental: true, Flags: []flagDefinition{{Name: "--locked"}}}, func(string, string) error { return nil })
	if err != nil {
		return invocationError(stderr, err.Error())
	}
	policy := workspaceCompilePolicy{stableDiagnostics: true}
	ws, _, _, code := loadForLowering(root, flags["--locked"], policy, stderr)
	if code != 0 {
		return code
	}
	if ws.Packages[0].Manifest.Package.Language != source.LanguageV4 {
		return invocationError(stderr, "emit-webgpu requires fairyc-language/24")
	}
	p, code := checkWorkspaceMIR(ws, policy, "webgpu", stderr)
	if code != 0 {
		return code
	}
	pkg, err := ws.RootPackageID()
	if err != nil {
		return buildFailure(stderr, err)
	}
	entry := hir.QualifiedModulePath(pkg, "main::encode")
	if err := checkGPUEncoder(p, entry, hir.QualifiedModulePath(pkg, "main::submit")); err != nil {
		return buildFailure(stderr, err)
	}
	words, err := interpreter.ExecuteWords(ctx, p, entry)
	if err != nil {
		return buildFailure(stderr, err)
	}
	packet, err := gpuPacket(words)
	if err != nil {
		return buildFailure(stderr, err)
	}
	const path = "build/webgpu/scene.bin"
	if err = publishBuildArtifactWithOptions(root, path, packet, true, buildPublicationOptions{Context: ctx, Mode: 0600}); err != nil {
		return buildFailure(stderr, err)
	}
	if _, err = fmt.Fprintln(out, "built:", path); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func gpuPacket(w []int32) ([]byte, error) {
	invalid := fmt.Errorf("invalid WebGPU sprite command list")
	var generation int32
	if len(w) >= 3 && w[0] == 2 {
		generation = w[1]
		if generation < 1 || w[2] != 1 {
			return nil, invalid
		}
		w = w[3:]
	}
	if len(w) < 17 || w[0] != 1 || w[1] < 1 || w[1] > 65536 {
		return nil, invalid
	}
	off := 2 + 4*int(w[1])
	if len(w) < off+12 {
		return nil, invalid
	}
	t := w[off:]
	if t[1] < 1 || t[2] < 1 || t[1] > 4096 || t[2] > 4096 || (generation == 0 && (t[1] != 64 || t[2] != 64)) {
		return nil, invalid
	}
	if t[0] != 2 || t[3] != 3 || t[4] != 4 || t[len(t)-1] != 6 || (len(t)-9)%3 != 0 {
		return nil, invalid
	}
	for i := 8; i < len(t)-1; i += 3 {
		if t[i] != 5 || t[i+1] < 0 || t[i+2] <= 0 || t[i+1] > w[1]-t[i+2] {
			return nil, invalid
		}
	}
	colors, n, err := layout.WGSL("storage", []layout.WGSLField{{Lanes: 3, Count: 2}})
	if err != nil {
		return nil, err
	}
	params, m, err := layout.WGSL("uniform", []layout.WGSLField{{Lanes: 3}, {Lanes: 1}})
	if err != nil {
		return nil, err
	}
	data := make([]byte, n+m)
	put := func(offset uint32, x float32) { binary.LittleEndian.PutUint32(data[offset:], math.Float32bits(x)) }
	for i, c := range t[5:8] {
		if c < 0 || c > 255 {
			return nil, invalid
		}
		put(colors[0].Stride+uint32(i)*4, float32(c)/255)
		put(n+params[0].Offset+uint32(i)*4, 1)
	}
	put(n+params[1].Offset, 1)
	packet := []byte("FGP1")
	if generation > 0 {
		packet = []byte("FGP2")
		for _, x := range []uint32{uint32(generation), 1, uint32(w[1]) * 16, n, m} {
			packet = binary.LittleEndian.AppendUint32(packet, x)
		}
		put(0, float32(t[1]))
		put(4, float32(t[2]))
	}
	for _, x := range w[:off+5] {
		packet = binary.LittleEndian.AppendUint32(packet, uint32(x))
	}
	packet = append(packet, data...)
	for _, x := range t[8:] {
		packet = binary.LittleEndian.AppendUint32(packet, uint32(x))
	}
	return packet, nil
}

// Resource movement is checked by the normal frontend. Require a consuming
// submit call in this profile so a plain copyable record cannot stand in for it.
func checkGPUEncoder(p mir.Program, entry, submit string) error {
	var root, finish *mir.Function
	for i := range p.Functions {
		f := &p.Functions[i]
		switch f.Name {
		case entry:
			root = f
		case submit:
			finish = f
		}
	}
	if root == nil || root.Execution != "frame.submit" {
		return fmt.Errorf("expected main::encode under frame.submit")
	}
	if finish == nil || len(finish.ParameterTypes) != 1 || finish.ResultType != root.ResultType || !slices.Contains(finish.Effects, hir.EffectSubmit) || !slices.ContainsFunc(p.ResourceTypes, func(r mir.ResourceType) bool { return r.Type == finish.ParameterTypes[0] }) {
		return fmt.Errorf("expected @effects(submit) main::submit consuming one resource")
	}
	calls := 0
	for _, b := range root.Blocks {
		if b.Terminator.Kind == mir.TerminatorCall && b.Terminator.Callee == finish.Symbol {
			calls++
		}
	}
	if calls != 1 {
		return fmt.Errorf("main::encode requires a single submit call site")
	}
	return nil
}
