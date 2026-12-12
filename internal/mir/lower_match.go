package mir

import (
	"fmt"

	"github.com/0disoft/fairyc/internal/hir"
)

func (l *functionLowerer) lowerMatch(expression *hir.Expression) (Operand, error) {
	if len(expression.Children) == 1 && l.properties.Enum(expression.Children[0].Type) != nil {
		return l.lowerEnumMatch(expression)
	}
	return l.lowerBuiltinMatch(expression)
}

func (l *functionLowerer) lowerBuiltinMatch(expression *hir.Expression) (Operand, error) {
	if len(expression.Children) != 1 || len(expression.Arms) != 2 {
		return Operand{}, fmt.Errorf("built-in match has %d scrutinees and %d arms", len(expression.Children), len(expression.Arms))
	}
	family := ""
	firstVariant := ""
	secondVariant := ""
	payloadOperation := OperationInvalid
	if _, _, result := hir.ResultElements(expression.Children[0].Type); result {
		family, firstVariant, secondVariant = "result", "ok", "err"
		payloadOperation = OperationResultPayload
	} else if _, option := hir.OptionElement(expression.Children[0].Type); option {
		family, firstVariant, secondVariant = "option", "some", "none"
		payloadOperation = OperationOptionPayload
	} else {
		return Operand{}, fmt.Errorf("match scrutinee type %q is not an implemented built-in tag", expression.Children[0].Type)
	}
	scrutinee, err := l.lowerExpression(&expression.Children[0])
	if err != nil {
		return Operand{}, err
	}
	if scrutinee.Kind == OperandInvalid {
		return Operand{}, fmt.Errorf("%s match scrutinee has no value", family)
	}
	if path := l.liveResourcePath(&expression.Children[0]); path != nil {
		scrutinee = l.materializeMove(path, scrutinee, family+"-match", true)
	}
	branchLive := cloneLive(l.live)
	firstBlock := l.newBlock()
	secondBlock := l.newBlock()
	joinBlock := l.newBlock()
	l.terminate(Terminator{
		Kind: TerminatorSwitch, Span: expression.Children[0].Span,
		Successors: []BlockID{firstBlock, secondBlock}, UnwindSuccessor: NoBlock,
		SwitchKind: family, SwitchOperands: []Operand{scrutinee},
	})

	join := l.newMatchJoin(expression, family, joinBlock)
	blocks := map[string]BlockID{firstVariant: firstBlock, secondVariant: secondBlock}
	seen := make(map[string]struct{}, 2)
	for index := range expression.Arms {
		arm := &expression.Arms[index]
		block, found := blocks[arm.Variant]
		if !found {
			return Operand{}, fmt.Errorf("unsupported %s match variant %q", family, arm.Variant)
		}
		if _, duplicate := seen[arm.Variant]; duplicate {
			return Operand{}, fmt.Errorf("duplicate %s match variant %q", family, arm.Variant)
		}
		seen[arm.Variant] = struct{}{}
		l.current = block
		l.live = cloneLive(branchLive)
		if arm.Binding != hir.NoSymbol {
			binding := l.bindings[arm.Binding]
			if l.properties.NeedsDrop(binding.typ) {
				payload := l.newTemporary()
				l.appendOperation(Operation{
					Kind: payloadOperation, Span: arm.BindingSpan, DestinationLocal: payload,
					Operands: []Operand{scrutinee}, Variant: arm.Variant, MovePayload: true, Type: binding.typ,
				})
				l.appendOperation(Operation{
					Kind: OperationInitialize, Span: arm.BindingSpan, Symbol: arm.Binding,
					DestinationLocal: LocalID(arm.Binding), Operands: []Operand{{Kind: OperandLocal, Local: payload}},
				})
				l.live[arm.Binding] = true
			} else {
				l.appendOperation(Operation{
					Kind: payloadOperation, Span: arm.BindingSpan, DestinationLocal: LocalID(arm.Binding),
					Operands: []Operand{scrutinee}, Variant: arm.Variant, Type: binding.typ,
				})
			}
		} else if family != "option" || arm.Variant != "none" {
			return Operand{}, fmt.Errorf("%s match variant %q is missing its payload binding", family, arm.Variant)
		}
		if err := l.lowerMatchArm(&join, arm, arm.Binding); err != nil {
			return Operand{}, err
		}
	}
	if len(seen) != 2 {
		return Operand{}, fmt.Errorf("non-exhaustive %s match", family)
	}
	return l.finishMatch(&join, branchLive)
}

func (l *functionLowerer) lowerEnumMatch(expression *hir.Expression) (Operand, error) {
	if len(expression.Children) != 1 {
		return Operand{}, fmt.Errorf("enum match has %d scrutinees", len(expression.Children))
	}
	definition := l.properties.Enum(expression.Children[0].Type)
	if definition == nil || len(expression.Arms) != len(definition.Variants) || len(definition.Variants) == 0 {
		return Operand{}, fmt.Errorf("enum match for %q has %d arms, want %d", expression.Children[0].Type, len(expression.Arms), len(definition.Variants))
	}
	scrutinee, err := l.lowerExpression(&expression.Children[0])
	if err != nil {
		return Operand{}, err
	}
	if scrutinee.Kind == OperandInvalid {
		return Operand{}, fmt.Errorf("enum match scrutinee has no value")
	}
	branchLive := cloneLive(l.live)
	blocks := make(map[string]BlockID, len(definition.Variants))
	successors := make([]BlockID, 0, len(definition.Variants))
	variants := make([]string, 0, len(definition.Variants))
	for _, variant := range definition.Variants {
		block := l.newBlock()
		blocks[variant.Name] = block
		successors = append(successors, block)
		variants = append(variants, variant.Name)
	}
	joinBlock := l.newBlock()
	l.terminate(Terminator{
		Kind: TerminatorSwitch, Span: expression.Children[0].Span, Successors: successors, UnwindSuccessor: NoBlock,
		SwitchKind: "enum", SwitchType: definition.Type, SwitchVariants: variants, SwitchOperands: []Operand{scrutinee},
	})
	join := l.newMatchJoin(expression, "enum", joinBlock)
	seen := make(map[string]struct{}, len(definition.Variants))
	for index := range expression.Arms {
		arm := &expression.Arms[index]
		block, found := blocks[arm.Variant]
		if !found {
			return Operand{}, fmt.Errorf("enum match has unknown variant %q", arm.Variant)
		}
		if _, duplicate := seen[arm.Variant]; duplicate {
			return Operand{}, fmt.Errorf("enum match has duplicate variant %q", arm.Variant)
		}
		seen[arm.Variant] = struct{}{}
		variant, _ := enumVariantDefinition(definition, arm.Variant)
		l.current = block
		l.live = cloneLive(branchLive)
		bound := make(map[string]struct{}, len(arm.Bindings))
		for _, binding := range arm.Bindings {
			field, declared := enumFieldDefinition(variant, binding.Field)
			if !declared || binding.Symbol == hir.NoSymbol || field.Type != binding.Type {
				return Operand{}, fmt.Errorf("enum match binding %q does not match variant %q", binding.Field, arm.Variant)
			}
			if _, duplicate := bound[binding.Field]; duplicate {
				return Operand{}, fmt.Errorf("enum match binding %q is duplicated", binding.Field)
			}
			bound[binding.Field] = struct{}{}
			l.appendOperation(Operation{
				Kind: OperationEnumPayload, Span: binding.Span, DestinationLocal: LocalID(binding.Symbol),
				Operands: []Operand{scrutinee}, OwnerType: definition.Type, Variant: arm.Variant,
				Field: binding.Field, Type: binding.Type,
			})
		}
		if len(bound) != len(variant.Fields) {
			return Operand{}, fmt.Errorf("enum match variant %q has incomplete payload bindings", arm.Variant)
		}
		if err := l.lowerMatchArm(&join, arm, hir.NoSymbol); err != nil {
			return Operand{}, err
		}
	}
	if len(seen) != len(definition.Variants) {
		return Operand{}, fmt.Errorf("non-exhaustive enum match")
	}
	return l.finishMatch(&join, branchLive)
}

type matchJoin struct {
	expression  *hir.Expression
	family      string
	block       BlockID
	destination LocalID
	live        map[hir.SymbolID]bool // nil until the first arm reaches the join
}

func (l *functionLowerer) newMatchJoin(expression *hir.Expression, family string, block BlockID) matchJoin {
	join := matchJoin{expression: expression, family: family, block: block, destination: NoLocal}
	if expression.Type != hir.TypeVoid {
		join.destination = l.newTemporary()
	}
	return join
}

func (l *functionLowerer) lowerMatchArm(join *matchJoin, arm *hir.MatchArm, payload hir.SymbolID) error {
	armValue, lowerErr := l.lowerExpression(&arm.Expression)
	if lowerErr != nil {
		return lowerErr
	}
	if l.blockTerminated(l.current) {
		return nil
	}
	if join.destination != NoLocal {
		if armValue.Kind == OperandInvalid {
			return fmt.Errorf("value-producing %s match arm %q has no value", join.family, arm.Variant)
		}
		if path := l.liveResourcePath(&arm.Expression); l.properties.NeedsDrop(join.expression.Type) && path != nil {
			armValue = l.materializeMove(path, armValue, join.family+"-match-result", true)
		}
		l.appendOperation(Operation{Kind: OperationAssign, Span: arm.Expression.Span, DestinationLocal: join.destination, Operands: []Operand{armValue}})
	}
	if payload != hir.NoSymbol {
		if l.live[payload] {
			l.appendOperation(Operation{Kind: OperationDrop, Span: arm.BindingSpan, Symbol: payload, FlagClearedFirst: true})
		}
		delete(l.live, payload)
	}
	l.terminate(Terminator{Kind: TerminatorGoto, Span: arm.Expression.Span, Successors: []BlockID{join.block}, UnwindSuccessor: NoBlock})
	if join.live == nil {
		join.live = cloneLive(l.live)
	} else if !sameLiveState(join.live, l.live) {
		return fmt.Errorf("%s match arms disagree on resource state after Flow validation", join.family)
	}
	return nil
}

func (l *functionLowerer) finishMatch(join *matchJoin, branchLive map[hir.SymbolID]bool) (Operand, error) {
	l.current = join.block
	if join.live == nil {
		l.live = cloneLive(branchLive)
		l.terminate(Terminator{Kind: TerminatorUnreachable, Span: join.expression.Span, UnwindSuccessor: NoBlock})
		return Operand{}, nil
	}
	l.live = join.live
	if join.destination == NoLocal {
		return Operand{}, nil
	}
	return Operand{Kind: OperandLocal, Local: join.destination}, nil
}

func enumVariantDefinition(definition *EnumType, name string) (EnumVariant, bool) {
	if definition == nil {
		return EnumVariant{}, false
	}
	for _, variant := range definition.Variants {
		if variant.Name == name {
			return variant, true
		}
	}
	return EnumVariant{}, false
}

func enumFieldDefinition(variant EnumVariant, name string) (EnumField, bool) {
	for _, field := range variant.Fields {
		if field.Name == name {
			return field, true
		}
	}
	return EnumField{}, false
}

func enumFieldNames(fields []EnumField) []string {
	result := make([]string, len(fields))
	for index := range fields {
		result[index] = fields[index].Name
	}
	return result
}

func sameNames(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	seen := make(map[string]struct{}, len(left))
	for _, name := range left {
		if name == "" {
			return false
		}
		seen[name] = struct{}{}
	}
	if len(seen) != len(left) {
		return false
	}
	for _, name := range right {
		if _, found := seen[name]; !found {
			return false
		}
	}
	return true
}
