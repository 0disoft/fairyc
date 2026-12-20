package mir

import (
	"context"
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
	"slices"
)

// Lower normalizes typed HIR into executable mutable-local MIR.
func Lower(input hir.Package) (Program, error) { return LowerContext(context.Background(), input) }

const defaultArrayOperandBudget uint64 = 1 << 20

func LowerContext(ctx context.Context, input hir.Package) (Program, error) {
	return lowerContextWithArrayOperandBudget(ctx, input, defaultArrayOperandBudget)
}

func lowerContextWithArrayOperandBudget(ctx context.Context, input hir.Package, arrayOperandLimit uint64) (Program, error) {
	return lowerWithReuse(ctx, input, arrayOperandLimit, nil)
}

// BodyReuse resolves retained bodies against freshly lowered declarations.
// Every returned function must be consumed by its live signature.
type BodyReuse func(Program) (map[hir.SymbolID]Function, error)

func LowerReusingContext(ctx context.Context, input hir.Package, reuse BodyReuse) (Program, error) {
	return lowerWithReuse(ctx, input, defaultArrayOperandBudget, reuse)
}

func lowerWithReuse(ctx context.Context, input hir.Package, arrayOperandLimit uint64, reuse BodyReuse) (result Program, err error) {
	if err := ctx.Err(); err != nil {
		return Program{}, err
	}
	defer func() {
		if canceled := ctx.Err(); canceled != nil {
			result, err = Program{}, canceled
		}
	}()
	structTypes, err := lowerStructTypes(input)
	if err != nil {
		return Program{}, err
	}
	enumTypes, err := lowerEnumTypes(input)
	if err != nil {
		return Program{}, err
	}
	resourceTypes, err := lowerResourceTypes(input)
	if err != nil {
		return Program{}, err
	}
	foreignFunctions, err := lowerForeignFunctions(input)
	if err != nil {
		return Program{}, err
	}
	program := Program{USizeBits: input.USizeBits, StructTypes: structTypes, EnumTypes: enumTypes, ResourceTypes: resourceTypes, ForeignFunctions: foreignFunctions}
	var retained map[hir.SymbolID]Function
	if reuse != nil {
		retained, err = reuse(program)
		if err != nil {
			return Program{}, err
		}
	}
	properties := newTypeProperties(resourceTypes, structTypes, enumTypes)
	arrayOperands := &arrayOperandBudget{remaining: arrayOperandLimit}
	for _, module := range input.Modules {
		moduleIdentity := hir.QualifiedModulePath(module.Package, module.Path)
		for index := range module.Functions {
			if err := ctx.Err(); err != nil {
				return Program{}, err
			}
			function := &module.Functions[index]
			if cached, ok := retained[function.Symbol]; ok {
				if cached.Symbol != function.Symbol || cached.Name != moduleIdentity+"::"+function.Name || cached.Span != function.Span {
					return Program{}, fmt.Errorf("stale function identity")
				}
				for _, block := range cached.Blocks {
					for _, op := range block.Operations {
						if op.Kind == OperationArrayConstruct {
							if err := arrayOperands.reserve(uint64(len(op.Operands))); err != nil {
								return Program{}, err
							}
						}
					}
				}
				delete(retained, function.Symbol)
				program.Functions = append(program.Functions, cached)
				continue
			}
			lowerer := newFunctionLowerer(moduleIdentity, function, properties)
			lowerer.ctx = ctx
			lowerer.arrayOperands = arrayOperands
			lowered, err := lowerer.lower()
			if err != nil {
				return Program{}, fmt.Errorf("lower %s::%s: %w", moduleIdentity, function.Name, err)
			}
			program.Functions = append(program.Functions, lowered)
		}
	}
	if len(retained) != 0 {
		return Program{}, fmt.Errorf("unused retained functions")
	}
	slices.SortFunc(program.Functions, func(left, right Function) int {
		if left.Name < right.Name {
			return -1
		}
		if left.Name > right.Name {
			return 1
		}
		return 0
	})
	return program, nil
}
