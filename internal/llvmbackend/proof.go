package llvmbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

// Proofs are local to a verified function. No optimizer assumptions are
// written back into MIR, serialized as front-end facts or applied to C calls.
type proofPlan struct {
	across      readProof
	carrying    bool
	minLength   map[mir.LocalID]uint64
	alias       map[mir.LocalID]string
	uses        map[mir.LocalID]int
	single      map[mir.LocalID]mir.BlockID
	addresses   map[mir.LocalID]int
	incoming    map[mir.BlockID][]*mir.Block
	entry       mir.BlockID
	predecessor map[mir.BlockID]*mir.Block
	direct      map[hir.SymbolID]bool
	// Block-local values. Only the certified shared read may cross an edge.
	values map[mir.LocalID]string
	reads  map[mir.LocalID]string
	loans  map[mir.LocalID]mir.LocalID
	block  *mir.Block
}

func (p *proofPlan) prepare(f *mir.Function) {
	p.uses = map[mir.LocalID]int{}
	p.single = map[mir.LocalID]mir.BlockID{}
	p.addresses = map[mir.LocalID]int{}
	p.incoming = map[mir.BlockID][]*mir.Block{}
	p.entry = f.Entry
	p.predecessor = map[mir.BlockID]*mir.Block{f.Entry: nil}
	p.direct = map[hir.SymbolID]bool{}
	p.values = map[mir.LocalID]string{}
	p.reads = map[mir.LocalID]string{}
	p.loans = map[mir.LocalID]mir.LocalID{}
	// Verification requires each reachable drop to be live and requires
	// agreement on live resources at every join. Keep dynamic flags when
	// another operation can define the slot outside initialize/move/drop.
	for _, r := range f.Resources {
		p.single[mir.LocalID(r.Symbol)] = mir.NoBlock
		if len(f.DropFlags) == 0 {
			p.direct[r.Symbol] = true
		}
	}
	for _, l := range f.Parameters {
		p.single[l] = mir.NoBlock
	}
	for i := range f.Blocks {
		block := &f.Blocks[i]
		touch := func(l mir.LocalID) {
			if l == mir.NoLocal {
				return
			}
			if old, ok := p.single[l]; ok && old != block.ID {
				p.single[l] = mir.NoBlock
			} else {
				p.single[l] = block.ID
			}
		}
		use := func(arg mir.Operand) {
			if arg.Kind == mir.OperandLocal {
				touch(arg.Local)
				p.uses[arg.Local]++
			}
		}
		for _, o := range block.Operations {
			touch(o.DestinationLocal)
			if o.Kind != mir.OperationInitialize {
				delete(p.direct, hir.SymbolID(o.DestinationLocal))
			}
			for _, a := range o.Operands {
				// A plain dereference observes the pointee without forwarding the
				// pointer. It still counts for block locality. Every other use,
				// including a second argument to the same call, consumes the proof.
				if o.Kind == mir.OperationUnary && o.Operator == "*" && a.Kind == mir.OperandLocal {
					touch(a.Local)
					continue
				}
				use(a)
			}
			// mem_compare defines its result on separate zero and nonzero
			// paths inside a single MIR block. Its join still needs storage.
			if o.Kind == mir.OperationMemory && o.Operator == "mem_compare" {
				p.single[o.DestinationLocal] = mir.NoBlock
			}
			// Bound insertvalue chains for large array literals.
			if o.Kind == mir.OperationArrayConstruct && len(o.Operands) > 32 {
				p.single[o.DestinationLocal] = mir.NoBlock
			}
			if len(o.Operands) == 0 || o.Operands[0].Kind != mir.OperandLocal {
				continue
			}
			l := o.Operands[0].Local
			switch o.Kind {
			case mir.OperationArrayBorrowView, mir.OperationRawAddress, mir.OperationFieldBorrow:
				p.addresses[l]++
				p.single[l] = mir.NoBlock
			case mir.OperationUnary:
				if o.Operator == "&" || o.Operator == "&mut" {
					p.addresses[l]++
					p.single[l] = mir.NoBlock
				}
			case mir.OperationFieldRead, mir.OperationFieldStore, mir.OperationArrayIndex, mir.OperationArrayIndexStore:
				p.single[l] = mir.NoBlock
			case mir.OperationMemory:
				if strings.HasPrefix(o.Operator, "atomic_local::") {
					p.single[l] = mir.NoBlock
					p.addresses[l]++
				}
			}
		}
		t := block.Terminator
		if t.Kind == mir.TerminatorCall {
			p.single[t.DestinationLocal] = mir.NoBlock
			delete(p.direct, hir.SymbolID(t.DestinationLocal))
		}
		for _, a := range t.Arguments {
			use(a)
		}
		for _, a := range t.SwitchOperands {
			use(a)
		}
		use(t.ReturnValue)
		for _, id := range t.Successors {
			p.incoming[id] = append(p.incoming[id], block)
			if _, seen := p.predecessor[id]; seen {
				p.predecessor[id] = nil
			} else {
				p.predecessor[id] = block
			}
		}
	}
}

func (p *proofPlan) begin(block *mir.Block) {
	// Preserve a dominating load only across the verified call and a
	// contiguous chain of unique-predecessor continuations. Never join.
	var carried string
	if p.across.contract != "" && p.block != nil && p.predecessor[block.ID] == p.block {
		kind := p.block.Terminator.Kind
		if kind == mir.TerminatorCall || p.carrying && (kind == mir.TerminatorGoto || kind == mir.TerminatorSwitch) {
			carried = p.reads[p.across.parameter]
		}
	}
	p.block = block
	p.beginVectorBounds(block)
	clear(p.values)
	clear(p.reads)
	p.carrying = carried != ""
	if p.carrying {
		p.reads[p.across.parameter] = carried
	}
	clear(p.loans)
}

func (p *proofPlan) promotes(l mir.LocalID) bool {
	id, ok := p.single[l]
	return ok && id != mir.NoBlock
}

// Reuse only ordinary loads through a shared scalar borrow. Any indirect
// mutation, opaque access, destructor or unproven edge ends this window.
func (p *proofPlan) invalidate(o mir.Operation) {
	if len(p.minLength) != 0 {
		delete(p.minLength, o.DestinationLocal)
		if o.Kind == mir.OperationAssign && len(o.Operands) == 1 && o.Operands[0].Kind == mir.OperandLocal && p.addresses[o.DestinationLocal] == 0 {
			if n := p.minLength[o.Operands[0].Local]; n != 0 {
				p.minLength[o.DestinationLocal] = n
			}
		}
	}
	delete(p.reads, o.DestinationLocal)
	delete(p.loans, o.DestinationLocal)
	switch o.Kind {
	case mir.OperationAssign:
		if len(o.Operands) == 1 && o.Operands[0].Kind == mir.OperandLocal {
			src := o.Operands[0].Local
			if owner, ok := p.loans[src]; ok && p.uses[src] == 1 && p.promotes(src) && p.addresses[src] == 0 {
				p.loans[o.DestinationLocal] = owner
			}
		}
		if p.addresses[o.DestinationLocal] != 0 {
			clear(p.reads)
		}
	case mir.OperationUnary, mir.OperationBinary, mir.OperationArithmeticCheck, mir.OperationUse:
	default:
		clear(p.reads)
	}
}

// A direct loan of an unexposed alloca forwarded only to this call cannot alias
// another argument. Do not infer this from the parameter type alone.
func (b *builder) loanAttribute(t hir.Type, a mir.Operand) string {
	elem, _, ok := hir.BorrowElement(t)
	if !ok || a.Kind != mir.OperandLocal || t != b.locals[a.Local] {
		return ""
	}
	owner, ok := b.proof.loans[a.Local]
	if !ok || b.proof.addresses[owner] != 1 || b.locals[owner] != elem || !b.proof.promotes(a.Local) || b.proof.uses[a.Local] != 1 {
		return ""
	}
	size := scalarSize(elem)
	if size == 0 {
		return ""
	}
	b.unit.ProvenLoans++
	return fmt.Sprintf(" noalias nonnull align %d dereferenceable(%d)", size, size)
}

func scalarSize(t hir.Type) int {
	switch t {
	case hir.TypeU8, hir.TypeI8:
		return 1
	case hir.TypeI16, hir.TypeU16:
		return 2
	case hir.TypeI32, hir.TypeU32, hir.TypeF32:
		return 4
	case hir.TypeI64, hir.TypeU64, hir.TypeISize, hir.TypeUSize, hir.TypeF64:
		return 8
	}
	return 0
}

// Restrict alias metadata to immutable view bindings in safe leaf functions.
// A single edit parameter is disjoint from every other active parameter.
// Never infer separation between two shared views.
func (p *proofPlan) markViews(f *mir.Function, symbol string) {
	if len(f.UnsafeOperations) != 0 || len(f.ParameterTypes) < 2 {
		return
	}
	for _, block := range f.Blocks {
		if block.Terminator.Kind == mir.TerminatorCall {
			return
		}
		for _, o := range block.Operations {
			for _, l := range f.Parameters {
				if l == o.DestinationLocal || p.addresses[l] != 0 {
					return
				}
			}
		}
	}
	scope := fmt.Sprintf(`!{!{!"%s.edit", !{!"%s.domain"}}}`, symbol, symbol)
	defs := map[mir.LocalID]int{}
	for _, block := range f.Blocks {
		for _, o := range block.Operations {
			defs[o.DestinationLocal]++
		}
	}
	for i, t := range f.ParameterTypes {
		if !hir.MutableIndexedView(t) {
			continue
		}
		p.alias = map[mir.LocalID]string{f.Parameters[i]: ", !alias.scope " + scope}
		for j, other := range f.ParameterTypes {
			if _, ok := hir.IndexedViewElement(other); ok && j != i {
				p.alias[f.Parameters[j]] = ", !noalias " + scope
			}
		}
		for _, block := range f.Blocks {
			for _, o := range block.Operations {
				if o.Kind == mir.OperationAssign && len(o.Operands) == 1 && o.Operands[0].Kind == mir.OperandLocal && defs[o.DestinationLocal] == 1 && p.addresses[o.DestinationLocal] == 0 {
					p.alias[o.DestinationLocal] = p.alias[o.Operands[0].Local]
				}
			}
		}
		return
	}
}
