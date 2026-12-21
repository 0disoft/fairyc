// Package llvmbackend lowers verified integer MIR to standalone LLVM IR.
// Each function has a stable link name and a separate compilation unit.
package llvmbackend

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/0disoft/fairyc/internal/cstdlibcontract"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cabi"
	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/target"
)

type Unit struct {
	ProvenBounds, ProvenLoans, DirectDrops, Promoted, ReusedLoads int
	Layouts                                                       []hir.Type
	Name, Source, Symbol, Body                                    string
	Declarations                                                  map[string]string
	Blocks, Slots, Checks, Bounds                                 int
}
type Module struct {
	boardImports map[string]bool
	SDKSymbols   []string
	Reused       int
	Target       target.ID
	Units        []Unit
}

func (m Module) HasBoardImport(symbol string) bool { return m.boardImports[symbol] }

func (m Module) IR(units []Unit) string {
	var out strings.Builder
	fmt.Fprintf(&out, "target triple = %q\n", m.Target)
	decls := map[string]string{}
	for _, u := range units {
		maps.Copy(decls, u.Declarations)
	}
	for _, u := range units {
		delete(decls, u.Symbol)
	}
	for _, name := range slices.Sorted(maps.Keys(decls)) {
		out.WriteString(decls[name] + "\n")
	}
	for _, u := range units {
		out.WriteString(u.Body)
	}
	return out.String()
}

var cSymbol = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]*$")

type generator struct {
	readProofs     map[hir.SymbolID]readProof
	dispatchMin    int
	dispatchFloors map[string]int
	resources      map[hir.Type]mir.ResourceType
	enums          map[hir.Type]mir.EnumType
	private        map[hir.Type]string
	Module
	funcs      map[hir.SymbolID]*mir.Function
	names      map[hir.SymbolID]string
	records    map[hir.Type]*record
	classifier *cabi.Engine
	plans      map[hir.SymbolID]signature
	access     map[hir.SymbolID][]string
}

// Check walks the same lowering rules as Generate without writing an IR module.
func Check(p mir.Program, entry string, id target.ID) error {
	_, err := GenerateApplication(p, entry, id, true, nil, false)
	return err
}

// Generate produces independently linkable units from verified MIR.
func Generate(p mir.Program, entry string, id target.ID) (Module, error) {
	return GenerateApplication(p, entry, id, false, nil, false)
}

// UnitCache stores generated IR only. Verification and ABI planning always
// precede reuse. Callers must namespace entries by compiler identity.
type UnitCache interface {
	Lookup([32]byte) (Unit, bool)
	Save([32]byte, Unit)
}

func GenerateCached(p mir.Program, entry string, id target.ID, cache UnitCache) (Module, error) {
	return GenerateApplication(p, entry, id, false, cache, false)
}

// GenerateApplication accepts storage admission only from authenticated SDK workspaces.
func GenerateApplication(p mir.Program, entry string, id target.ID, check bool, cache UnitCache, sdkStorage bool) (Module, error) {
	return GenerateTuned(p, entry, id, check, cache, sdkStorage, 0, nil)
}
func GenerateTuned(p mir.Program, entry string, id target.ID, check bool, cache UnitCache, sdkStorage bool, dispatchMin int, floors map[string]int) (Module, error) {
	return GenerateWorkspace(p, entry, id, check, cache, sdkStorage, dispatchMin, floors, 0)
}
func GenerateWorkspace(p mir.Program, entry string, id target.ID, check bool, cache UnitCache, sdkStorage bool, dispatchMin int, floors map[string]int, sdk hir.PackageID) (Module, error) {
	return GenerateWorkspaceWithReads(p, entry, id, check, cache, sdkStorage, dispatchMin, floors, sdk, nil)
}

func GenerateWorkspaceWithReads(p mir.Program, entry string, id target.ID, check bool, cache UnitCache, sdkStorage bool, dispatchMin int, floors map[string]int, sdk hir.PackageID, contracts map[hir.SymbolID]string) (Module, error) {
	if err := backend.Check(p, backend.Native, id); err != nil {
		return Module{}, err
	}
	verify := mir.Verify
	if sdkStorage {
		verify = mir.VerifyStorageTransfers
	}
	if failures := verify(p); len(failures) > 0 {
		return Module{}, fmt.Errorf("MIR verification failed: %v", failures[0])
	}
	profile := id
	if profile == target.RISCV64NoneELF {
		profile = target.RISCV64LinuxGNU
	}
	spec, _ := target.Lookup(profile)
	classifier, err := cabi.New(spec)
	if err != nil {
		return Module{}, err
	}
	g := generator{dispatchMin: dispatchMin, Module: Module{Target: id}, funcs: map[hir.SymbolID]*mir.Function{}, names: map[hir.SymbolID]string{}, records: map[hir.Type]*record{}, classifier: classifier, plans: map[hir.SymbolID]signature{}}
	g.access = map[hir.SymbolID][]string{}
	g.resources = map[hir.Type]mir.ResourceType{}
	g.enums = map[hir.Type]mir.EnumType{}
	g.private = map[hir.Type]string{}
	for _, r := range p.ResourceTypes {
		g.resources[r.Type] = r
	}
	for _, e := range p.EnumTypes {
		g.enums[e.Type] = e
	}
	for _, s := range p.StructTypes {
		g.records[s.Type] = &record{def: s}
	}
	for _, s := range p.StructTypes {
		if !s.ReprC {
			continue
		}
		v, err := g.layoutOf(s.Type)
		if err != nil {
			return Module{}, err
		}
		if id == target.AArch64LinuxGNU {
			continue
		}
		if _, err := classifier.Classify(v); err != nil {
			return Module{}, err
		}
	}
	for _, s := range p.StructTypes {
		if !s.ReprC {
			b := builder{generator: &g}
			g.records[s.Type].ir = b.privateType(s.Type)
			if b.err != nil {
				return Module{}, b.err
			}
		}
	}
	args := false
	for _, e := range p.ForeignFunctions {
		if !strings.HasPrefix(e.LinkName, "fy_") {
			continue
		}
		owner, _ := e.Span.SourceFile()
		if sdk == 0 || owner != sdk || target.Freestanding(id) || !cstdlibcontract.AdmittedForTarget(e.LinkName, id) {
			return Module{}, fmt.Errorf("invalid or reserved native C symbol %q", e.LinkName)
		}
		args = args || e.LinkName == "fy_std_process_arg_count_v0" || e.LinkName == "fy_std_process_arg_v0"
		g.SDKSymbols = append(g.SDKSymbols, e.LinkName)
	}
	slices.Sort(g.SDKSymbols)
	g.SDKSymbols = slices.Compact(g.SDKSymbols)
	found := false
	for i := range p.Functions {
		f := &p.Functions[i]
		plan, err := g.plan(f)
		if err != nil {
			return Module{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		g.access[f.Symbol] = borrowModes(f, nil)
		g.plans[f.Symbol] = plan
		g.funcs[f.Symbol] = f
		g.names[f.Symbol] = fmt.Sprintf("fy_%x", sha256.Sum256([]byte(f.Name)))[:27]
		if f.Name == entry {
			if found || len(f.Parameters) != 0 || f.ResultType != hir.TypeI32 {
				return Module{}, fmt.Errorf("invalid native entry")
			}
			found = true
			g.names[f.Symbol] = "main"
			if args {
				g.names[f.Symbol] = "fy_application_entry"
			}
		}
	}
	for key, minimum := range floors {
		name, isa, specific := strings.Cut(key, "@")
		if specific && (minimum < 1 || minimum > 1<<30 || !slices.ContainsFunc(dispatchVariants(id), func(v DispatchBranch) bool { return v.Feature == isa })) {
			return Module{}, fmt.Errorf("invalid dispatch variant %q for %s", key, id)
		}
		found := false
		for i := range p.Functions {
			f := &p.Functions[i]
			if f.Name == name && f.CPU == "auto" {
				if idx, _, _ := dispatchExtent(f); specific && idx < 0 {
					return Module{}, fmt.Errorf("no dispatch extent for %q", key)
				}
				found = true
				break
			}
		}
		if !found {
			return Module{}, fmt.Errorf("no auto dispatch function %q", name)
		}
	}
	propagateAccess(p.Functions, g.access)
	g.proveReads(contracts)
	// Foreign declarations share the ABI plan with definitions, but never
	// produce a function body or a cache unit.
	for _, e := range p.ForeignFunctions {
		if !cSymbol.MatchString(e.LinkName) || e.LinkName == "main" || e.LinkName == "_Exit" || e.LinkName == "abort" || e.LinkName == "memcmp" {
			return Module{}, fmt.Errorf("invalid or reserved native C symbol %q", e.LinkName)
		}
		f := &mir.Function{Symbol: e.Symbol, Name: e.Name, ParameterTypes: e.ParameterTypes, ResultType: e.ResultType}
		checkType := builder{generator: &g}
		for _, t := range e.ParameterTypes {
			if g.internalType(t) || hir.IsSIMD(t) {
				return Module{}, fmt.Errorf("private type %s in extern %s", t, e.LinkName)
			}
			checkType.typ(t)
		}
		if g.internalType(e.ResultType) || hir.IsSIMD(e.ResultType) {
			return Module{}, fmt.Errorf("private return type in extern %s", e.LinkName)
		}
		checkType.typ(e.ResultType)
		if checkType.err != nil {
			return Module{}, fmt.Errorf("extern %s: %w", e.LinkName, checkType.err)
		}
		plan, err := g.plan(f)
		if err != nil {
			return Module{}, fmt.Errorf("extern %s: %w", e.LinkName, err)
		}
		g.plans[e.Symbol] = plan
		g.funcs[e.Symbol] = f
		g.names[e.Symbol] = e.LinkName
		if target.Freestanding(id) {
			if g.boardImports == nil {
				g.boardImports = make(map[string]bool)
			}
			g.boardImports[e.LinkName] = true
		}
	}
	var problems []error
	if !found {
		return Module{}, fmt.Errorf("missing native entry %s", entry)
	}
	for i := range p.Functions {
		f := &p.Functions[i]
		g.dispatchMin = max(dispatchMin, floors[f.Name])
		g.dispatchFloors = floors
		locals, err := mir.LocalTypes(f, g.funcs, nil)
		if err != nil {
			return Module{}, err
		}
		var key [32]byte
		var deps []hir.Type
		if !check && (len(g.records)+len(g.resources)+len(g.enums) > 0) {
			deps = g.dependencies(f, locals)
		}
		if cache != nil {
			key, err = g.unitKey(f, locals, deps)
			if err != nil {
				return Module{}, err
			}
			if u, ok := cache.Lookup(key); ok && u.Symbol == g.names[f.Symbol] && u.Name == f.Name && u.Body != "" {
				u.Source = f.Span.Source
				g.Units = append(g.Units, u)
				g.Reused++
				continue
			}
		}
		b := builder{generator: &g, locals: locals, unit: Unit{Layouts: deps, Name: f.Name, Source: f.Span.Source, Symbol: g.names[f.Symbol], Declarations: map[string]string{}, Blocks: len(f.Blocks), Slots: len(locals)}}
		b.checkOnly = check
		b.function(f)
		if b.err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", f.Name, b.err))
			continue
		}
		if check {
			continue
		}
		b.unit.Body = strings.Replace(b.out.String(), "entry:\n", "entry:\n"+b.scratchSlots.String(), 1)
		if f.CPU == "auto" {
			b.dispatch(f)
		}

		if b.unit.Symbol == "fy_application_entry" {
			b.unit.Declarations["fy_std_process_set_args_v0"] = "declare void @fy_std_process_set_args_v0(i32, ptr)"
			b.unit.Body += `
define i32 @main(i32 %argc, ptr %argv) {
 call void @fy_std_process_set_args_v0(i32 %argc, ptr %argv)
 %ret = call i32 @fy_application_entry()
 ret i32 %ret
}
`
		}
		if cache != nil {
			cache.Save(key, b.unit)
		}
		g.Units = append(g.Units, b.unit)
	}
	return g.Module, errors.Join(problems...)
}

type builder struct {
	dotprod  bool
	avx512   bool
	avx2     bool
	proof    proofPlan
	flags    map[hir.SymbolID]string
	explicit map[string]string
	*generator
	unit         Unit
	checkOnly    bool
	scratchSlots strings.Builder
	locals       map[mir.LocalID]hir.Type
	out          strings.Builder
	next         int
	err          error
}

func (b *builder) fail(format string, a ...any) {
	if b.err == nil {
		b.err = fmt.Errorf(format, a...)
	}
}
func (b *builder) line(format string, a ...any) {
	if b.checkOnly {
		return
	}
	fmt.Fprintf(&b.out, format+"\n", a...)
}
func (b *builder) temp(format string, a ...any) string {
	b.next++
	if b.checkOnly {
		return "%v"
	}
	v := fmt.Sprintf("%%v%d", b.next)
	b.line("  %s = %s", v, fmt.Sprintf(format, a...))
	return v
}
func (b *builder) typ(t hir.Type) string {
	t = b.enumScalar(t)
	if _, _, ok := hir.BorrowElement(t); ok {
		if _, view := hir.IndexedViewElement(t); view || t == hir.SharedBorrow(hir.TypeStr) {
			return viewIR
		}
		return "ptr"
	}
	if b.internalType(t) {
		return b.privateType(t)
	}
	if _, _, ok := hir.RawPointerElement(t); ok {
		return "ptr"
	}
	switch t {
	case hir.TypeVoid:
		return "void"
	case hir.TypeF32:
		return "float"
	case hir.TypeF64:
		return "double"
	case hir.TypeBool:
		return "i1"
	case hir.TypeU8, hir.TypeI8:
		return "i8"
	case hir.TypeI16, hir.TypeU16:
		return "i16"
	case hir.TypeCInt, hir.TypeI32, hir.TypeU32:
		return "i32"
	case hir.TypeI64, hir.TypeU64, hir.TypeISize, hir.TypeUSize:
		return "i64"
	}
	if elem, n, ok := hir.FixedArrayParts(t); ok && n <= 4096 && (hir.FixedArrayScalarElement(elem) || hir.ReprCArrayField(t) || b.records[elem] != nil) {
		return fmt.Sprintf("[%d x %s]", n, b.typ(elem))
	}
	if r := b.records[t]; r != nil {
		return r.ir
	}
	if lane, n := hir.SIMDShape(t); n != 0 {
		return fmt.Sprintf("<%d x %s>", n, b.typ(lane))
	}
	b.fail("unsupported native type %q", t)
	return ""
}
func (b *builder) abi(t hir.Type, result bool) string {
	t = b.enumScalar(t)
	typ := b.typ(t)
	if b.Target == target.AArch64LinuxGNU {
		return typ
	}
	ext := ""
	switch t {
	case hir.TypeI8, hir.TypeI16:
		ext = "signext"
	case hir.TypeU8, hir.TypeU16, hir.TypeBool:
		ext = "zeroext"
	case hir.TypeI32, hir.TypeU32:
		if !target.SysVAMD64(b.Target) {
			ext = "signext"
		}
	}
	if ext == "" {
		return typ
	}
	if result {
		return ext + " " + typ
	}
	return typ + " " + ext
}
func (b *builder) value(o mir.Operand) string {
	switch o.Kind {
	case mir.OperandByteString, mir.OperandString:
		if o.Type != hir.SharedBorrow(hir.TypeByteSlice) && o.Type != hir.SharedBorrow(hir.TypeStr) {
			b.fail("unsupported byte operand")
			return ""
		}
		name := fmt.Sprintf("fy_bytes_%x", sha256.Sum256([]byte(o.StaticData)))
		var data strings.Builder
		for i := 0; i < len(o.StaticData); i++ {
			fmt.Fprintf(&data, "\\%02X", o.StaticData[i])
		}
		b.unit.Declarations[name] = fmt.Sprintf("@%s = private unnamed_addr constant [%d x i8] c\"%s\"", name, len(o.StaticData), data.String())
		return b.descriptor("@"+name, fmt.Sprint(len(o.StaticData)))
	case mir.OperandNull:
		return "null"
	case mir.OperandLocal:
		if v, ok := b.proof.values[o.Local]; ok {
			return v
		}
		if b.proof.promotes(o.Local) {
			b.fail("missing local definition %d", o.Local)
			return ""
		}
		return b.temp("load %s, ptr %%s%d", b.typ(b.locals[o.Local]), o.Local)
	case mir.OperandI32:
		return fmt.Sprint(o.I32)
	case mir.OperandI64:
		return fmt.Sprint(o.I64)
	case mir.OperandStorageScalar:
		if o.Type == hir.TypeI8 || o.Type == hir.TypeI16 || o.Type == hir.TypeISize {
			return fmt.Sprint(o.I64)
		}
		if o.Type == hir.TypeF32 || o.Type == hir.TypeF64 {
			bits := o.U64
			if o.Type == hir.TypeF32 {
				bits = math.Float64bits(float64(math.Float32frombits(uint32(bits))))
			}
			return fmt.Sprintf("0x%016X", bits)
		}
		return fmt.Sprint(o.U64)
	case mir.OperandU8, mir.OperandU32, mir.OperandUSize:
		return fmt.Sprint(o.U64)
	}
	b.fail("unsupported operand %s", o.Kind)
	return ""
}
func (b *builder) store(l mir.LocalID, v string) {
	if b.proof.promotes(l) {
		b.proof.values[l] = v
		return
	}
	b.line("  store %s %s, ptr %%s%d", b.typ(b.locals[l]), v, l)
}
func (b *builder) function(f *mir.Function) {
	b.proof.prepare(f)
	b.proof.across = b.readProofs[f.Symbol]
	b.proof.markViews(f, b.unit.Symbol)
	result, params := b.boundary(f, nil)
	if f.DropGlueFor != (hir.Type{}) {
		result, params = "void", "ptr %owner"
	}
	attr := ""
	if feature, ok := hardware.Lookup(f.CPU); ok {
		spec, _ := target.Lookup(b.Target)
		if feature.Arch == spec.Architecture {
			b.dotprod = f.CPU == "dotprod"
			b.avx512 = strings.HasPrefix(f.CPU, "avx512")
			b.avx2 = f.CPU == "avx2" || f.CPU == "fma"
			attr = fmt.Sprintf(` noinline "target-features"="%s"`, feature.LLVM)
		}
	}
	if b.Target == target.X8664NoneELF {
		attr += " noredzone nounwind"
	}
	if f.CPU != "auto" || len(dispatchVariants(b.Target)) == 0 {
		b.line("define %s @%s(%s)%s {", result, b.unit.Symbol, params, attr)
	}
	b.line("entry:")
	for _, l := range slices.Sorted(maps.Keys(b.locals)) {
		typ := b.typ(b.locals[l])
		if b.proof.promotes(l) {
			b.unit.Promoted++
			b.unit.Slots--
			continue
		}
		if r := b.records[b.locals[l]]; r != nil && r.def.Alignment != 0 {
			b.line("  %%s%d = alloca %s, align %d", l, typ, r.def.Alignment)
		} else {
			b.line("  %%s%d = alloca %s", l, typ)
		}
	}
	b.initFlags(f)
	if f.DropGlueFor != (hir.Type{}) {
		if len(f.Parameters) != 1 {
			b.fail("invalid drop receiver")
			return
		}
		b.store(f.Parameters[0], b.temp("load %s, ptr %%owner", b.typ(f.DropGlueFor)))
	} else {
		b.decodeParams(f)
	}
	b.line("  br label %%b%d", f.Entry)
	for i := range f.Blocks {
		block := &f.Blocks[i]
		b.proof.begin(block)
		b.line("b%d:", block.ID)
		for _, o := range block.Operations {
			b.operation(o)
			if b.err != nil {
				return
			}
		}
		b.end(f, block.Terminator)
		if b.err != nil {
			return
		}
	}
	b.line("}")
}
