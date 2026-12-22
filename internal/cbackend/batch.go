package cbackend

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/layout"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/parallel"
	"github.com/0disoft/fairyc/internal/target"
)

//go:embed batch/runtime.inc
var batchRuntime string

//go:embed batch/api.h
var batchHeader string

//go:embed batch/session.mjs
var batchSession string

type BatchBundle struct {
	Frame, Worker           string
	Source, Header, Binding string
	Plan                    []byte
}
type batchField struct {
	layout.FieldResult
	Element string `json:"element"`
	Length  uint64 `json:"length"`
	Step    uint64 `json:"stepBytes"`
}
type batchRecord struct {
	Stride uint64       `json:"strideBytes"`
	Align  uint64       `json:"alignmentBytes"`
	Fields []batchField `json:"fields"`
}

func (a *emissionAnalysis) batchRecord(index int, mode string) (batchRecord, error) {
	s := a.structTypes[index]
	r := batchRecord{Stride: s.layout.SizeBytes, Align: s.layout.AlignmentBytes}
	if r.Stride == 0 || r.Stride > 4096 || len(s.definition.Fields) == 0 {
		return r, fmt.Errorf("batch requires a nonempty record up to 4096 bytes")
	}
	for i, f := range s.definition.Fields {
		typ, n, array := hir.FixedArrayParts(f.Type)
		if !array {
			typ, n = f.Type, 1
		}
		if _, ok := cABIFixedInteger(typ); !ok && typ != hir.TypeF32 {
			return r, fmt.Errorf("batch field %s requires fixed-width integer or f32 elements", f.Name)
		}
		field := s.layout.Fields[i]
		field.Name = f.Name
		step := r.Stride
		if mode == "soa" {
			step = field.SizeBytes
		}
		r.Fields = append(r.Fields, batchField{field, typ.String(), n, step})
	}
	return r, nil
}

// EmitBatch uses target layouts for both the host plan and private row access.
func EmitBatch(ctx context.Context, p mir.Program, name string, id target.ID, mode string, simd128 bool, workers int) (BatchBundle, error) {
	var b BatchBundle
	if mode != "aos" && mode != "soa" {
		return b, fmt.Errorf("invalid batch layout")
	}
	if err := backend.CheckBrowserLibrary(p, []string{name}, nil); err != nil {
		return b, err
	}
	a, err := prepareEmission(ctx, p, Profile{Target: id, Dialect: DialectC11}, emissionRequest{entry: name, library: true})
	if err != nil {
		return b, err
	}
	indices, err := cABIAdditionalRoots(a.functions, []string{name}, "batch")
	if err != nil {
		return b, err
	}
	for _, fn := range a.functions {
		if workers > 0 && fn.Execution == "kernel.irq" {
			return b, fmt.Errorf("frame workers unavailable in kernel.irq")
		}
		if fn.ClosureTarget || len(fn.Effects)+len(fn.Resources)+len(fn.RegionScopes) != 0 || !allowedLibraryUnsafe(fn, false) {
			return b, fmt.Errorf("batch requires effect-free safe functions")
		}
	}
	idx := indices[0]
	fn := a.functions[idx]
	if len(fn.ParameterTypes) != 1 {
		return b, fmt.Errorf("batch requires one input record")
	}
	in, ok := a.structByType[fn.ParameterTypes[0]]
	out, found := a.structByType[fn.ResultType]
	if !ok || !found {
		return b, fmt.Errorf("batch requires record input and output")
	}
	input, err := a.batchRecord(in, mode)
	if err != nil {
		return b, err
	}
	output, err := a.batchRecord(out, mode)
	if err != nil {
		return b, err
	}
	if f := a.structTypes[out].definition.Fields[0]; f.Name != "status" || f.Type != hir.TypeU32 {
		return b, fmt.Errorf("batch output must start with status: u32")
	}
	capacity := min(uint64(65536), (8<<20)/(input.Stride+2*output.Stride))
	multiplier := "one"
	if mode == "soa" {
		multiplier = "count"
	}
	b.Plan, err = json.MarshalIndent(map[string]any{
		"schema": "fairyc.batch/v3", "target": id, "layout": mode, "capacity": capacity,
		"input": input, "output": output, "overlap": "disjoint", "byteOrder": "little",
		"offsetMultiplier": multiplier,
	}, "", "  ")
	if err != nil {
		return b, err
	}
	b.Header = fmt.Sprintf("#define FY_CAPACITY %du\n#define FY_INPUT %du\n#define FY_OUTPUT %du\n", capacity, input.Stride, output.Stride) + batchHeader
	e := &emitter{analysis: a, batch: true}
	if err = e.emitUnitPrefix(&e.output); err != nil {
		return b, err
	}
	for i := range a.functions {
		if err = e.emitFunction(&e.output, i); err != nil {
			return b, err
		}
	}
	w := &e.output
	w.WriteString("\n#include \"batch.h\"\n#include <string.h>\n")
	fmt.Fprintf(w, "static uint32_t fy_row(const unsigned char *src, unsigned char *dst, uint32_t i, uint32_t count) {\n    (void)count;\n    %s x;\n", a.structCTypeName(in))
	address := func(base string, f batchField) string {
		factor := "1"
		if mode == "soa" {
			factor = "count"
		}
		return fmt.Sprintf("%s + %d * %s + %d * i", base, f.OffsetBytes, factor, f.Step)
	}
	for j, f := range input.Fields {
		fmt.Fprintf(w, "    memcpy(&x.%s, %s, %d);\n", a.structCFieldName(in, j), address("src", f), f.SizeBytes)
	}
	fmt.Fprintf(w, "    %s y = fy_fn_%d(x);\n    if (y.%s) return y.%s;\n", a.structCTypeName(out), idx, a.structCFieldName(out, 0), a.structCFieldName(out, 0))
	for j, f := range output.Fields {
		fmt.Fprintf(w, "    memcpy(%s, &y.%s, %d);\n", address("dst", f), a.structCFieldName(out, j), f.SizeBytes)
	}
	w.WriteString("    return 0;\n}\n")
	if len(a.structTypes[out].layout.Padding) != 0 {
		w.WriteString("#define FY_PADDED_OUTPUT 1\n")
	}
	if simd128 {
		lanes := 1
		if mode == "soa" {
			if code, ok := batchVectors(fn, input, output); ok {
				w.WriteString(code)
				lanes = 4
			}
		}
		b.Header = fmt.Sprintf("#define FY_BATCH_LANES %d\n", lanes) + b.Header
	}
	w.WriteString(batchRuntime)
	b.Source = w.String()
	b.Binding = batchSession
	if workers > 0 {
		cuts, err := parallel.FrameCuts(workers)
		if err != nil {
			return b, err
		}
		data, _ := json.Marshal(cuts)
		switch id {
		case target.X8664LinuxGNU:
			b.Header += fmt.Sprintf("\n#define FY_WORKERS %d\n", workers) + frameHeader
			b.Source = "#define FY_FRAME_POOL 1\n" + b.Source + "\nstatic const unsigned fy_cuts[] = {" + string(data[1:len(data)-1]) + "};\n" + framePool
		case target.Wasm32Emscripten:
			b.Frame = strings.NewReplacer("__PLAN__", string(b.Plan), "__CUTS__", string(data)).Replace(frameSession)
			b.Worker = frameWorker
		default:
			return b, fmt.Errorf("unsupported frame target")
		}
	}
	return b, nil
}

// The jump target spans only the pure row loop. Resource-owning and foreign
// functions are excluded before emission, so no cleanup crosses the jump.
const batchTraps = `
#include <setjmp.h>
#define FY_BATCH_TRAPS 1
#ifdef FY_FRAME_POOL
static _Thread_local jmp_buf fy_escape;
static _Thread_local uint32_t fy_category;
#else
static jmp_buf fy_escape;
static uint32_t fy_category;
#endif
_Noreturn void fy_runtime_trap(uint32_t category) {
    fy_category = category;
    longjmp(fy_escape, 1);
}
_Noreturn void fy_runtime_trap_at_v0(uint32_t category, const char *source,
    uint32_t length, uint64_t start, uint64_t end) {
    (void)source; (void)length; (void)start; (void)end;
    fy_runtime_trap(category);
}
`

//go:embed batch/pool.h
var frameHeader string

//go:embed batch/pool.inc
var framePool string

//go:embed batch/frame.mjs
var frameSession string

//go:embed batch/worker.mjs
var frameWorker string
