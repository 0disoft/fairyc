package semantic

import (
	"fmt"
	"maps"
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

type resourceUse uint8

const (
	resourceRead resourceUse = iota
	resourceBorrow
	resourceCleanup
	resourceMove
	resourceClose
	resourceConsumePointer
	resourceReassign
	resourceUnpack
)

type dropEffectRequirement struct {
	owner   *symbol
	effects []hir.Effect
}

type resourceValueState struct {
	parents     *[]*symbol
	state       ResourceState
	declaration hir.Span
	move        *hir.Span
}

type resourceEnvironment map[*symbol]resourceValueState

type resourceBranch struct {
	environment resourceEnvironment
	reachable   bool
}

type resourceLoopEdge struct {
	environment resourceEnvironment
	back        bool
}

type resourceLoopFrame struct {
	header     hir.Span
	baseline   resourceEnvironment
	edges      []resourceLoopEdge
	scopeDepth int
}

func (a *analyzer) resourceFlowFunction(module *moduleScope, function *ast.Function) {
	if function.Body == nil {
		return
	}
	environment := make(resourceEnvironment)
	a.beginResourceEffects(a.functions[function], nil)
	defer a.endResourceEffects()
	for index := range function.Parameters {
		parameter := &function.Parameters[index]
		value := a.parameter[parameter]
		if value != nil && (a.isResource(value.typ) || rawSlot(value)) {
			environment[value] = resourceValueState{
				state:       ResourceLive,
				declaration: span(module.file.Path, parameter.NameSpan),
			}
			a.recordUse(environment[value].declaration, value, environment[value], resourceRead)
		}
	}
	tailMode := resourceRead
	if value := a.functions[function]; value != nil && a.isResource(value.typ) {
		tailMode = resourceMove
	}
	reachable := a.resourceBlock(module, function.Body, environment, false, tailMode)
	if reachable {
		a.checkResourceEnvironmentEffects(environment, span(module.file.Path, function.Body.Span), nil)
	}
}

func (a *analyzer) resourceFlowDropFunction(module *moduleScope, function *ast.Function) {
	if function.Body == nil || len(function.Parameters) != 1 {
		return
	}
	parameter := &function.Parameters[0]
	receiver := a.parameter[parameter]
	if receiver == nil || !a.isResource(receiver.typ) {
		return
	}
	environment := resourceEnvironment{
		receiver: {
			state:       ResourceLive,
			declaration: span(module.file.Path, parameter.NameSpan),
		},
	}
	a.beginResourceEffects(a.functions[function], receiver)
	defer a.endResourceEffects()
	reachable := a.resourceBlock(module, function.Body, environment, false, resourceRead)
	if reachable {
		a.checkResourceEnvironmentEffects(environment, span(module.file.Path, function.Body.Span), nil)
	}
	owner := a.dropOwners[function]
	for _, field := range owner.Fields {
		count := a.consumedFields[field.Name]
		if count == 0 {
			continue
		}
		flow := ffiFlow{a: a, receiver: receiver, field: field.Name}
		name := owner.Name + "." + field.Name
		status := flow.analyze(module, "cleanup", name, function.Body.Span, function.Body)
		if flow.borrowAfterRelease {
			a.addUnsupportedRecord(Unsupported{Span: span(module.file.Path, function.Body.Span), FFIName: name, Feature: "borrow after consuming cleanup field " + name})
		} else if len(a.consumedFields) > 1 && status == "missing" {
			a.addUnsupportedRecord(Unsupported{Span: span(module.file.Path, function.Body.Span), FFIName: name, Feature: "missing cleanup of owned FFI field " + name + " on a reachable exit"})
		} else if count == 1 && flow.repeatedCleanup {
			a.addUnsupportedRecord(Unsupported{Span: span(module.file.Path, function.Body.Span), FFIName: name, Feature: "cleanup loop can consume " + name + " more than once"})
		} else if count > 1 && (flow.duplicate || flow.unknown) {
			a.addUnsupportedRecord(Unsupported{Span: span(module.file.Path, function.Body.Span), FFIName: name, Feature: "multiple consuming sites for one cleanup field: " + status})
		}
	}
	state := environment[receiver]
	if state.state == ResourceLive {
		return
	}
	primary := span(module.file.Path, function.Body.Span)
	related := []RelatedSpan{{Role: "declaration", Span: state.declaration}}
	if state.move != nil {
		primary = *state.move
		related = append(related, RelatedSpan{Role: "move", Span: *state.move})
	}
	a.addDiagnostic("E1102", primary, related...)
}

func (a *analyzer) resourceBlock(module *moduleScope, block *ast.Block, environment resourceEnvironment, scoped bool, tailMode resourceUse) bool {
	if a.canceled() {
		return false
	}
	if block == nil {
		return true
	}
	a.resourceScopes = append(a.resourceScopes, make(map[*symbol]struct{}))
	scopeIndex := len(a.resourceScopes) - 1
	defer func() { a.resourceScopes = a.resourceScopes[:scopeIndex] }()
	reachable := true
	for index := range block.Statements {
		if !reachable {
			break
		}
		statement := &block.Statements[index]
		switch {
		case statement.Binding != nil:
			binding := statement.Binding
			owners := a.dependentBinding(module, binding, environment)
			a.indexAdoption(binding, ast.Block{Span: block.Span, Statements: block.Statements[index+1:], Tail: block.Tail})
			value := a.bindingSymbols[binding]
			mode := resourceRead
			if value != nil && a.isResource(value.typ) {
				mode = resourceMove
			}
			reachable = a.resourceExpression(module, binding.Expression, environment, mode)
			if !reachable {
				continue
			}
			a.trackSharedBinding(binding, value, environment)
			if value != nil && (a.isResource(value.typ) || rawSlot(value)) {
				parents := a.attachParents(value, owners)
				environment[value] = resourceValueState{parents: parents,
					state:       ResourceLive,
					declaration: span(module.file.Path, binding.NameSpan),
				}
				a.recordUse(environment[value].declaration, value, environment[value], resourceRead)
				a.resourceScopes[scopeIndex][value] = struct{}{}
			}
		case statement.Kind == syntax.KindAssignment:
			a.resourceAssignment(module, statement, environment)
		case statement.Kind == syntax.KindWhile:
			a.resourceWhile(module, statement.Expression, environment)
		case statement.Kind == syntax.KindFor:
			a.resourceFor(module, statement.For, environment)
		case statement.Kind == syntax.KindReturn:
			if a.resourceExpression(module, statement.Expression, environment, resourceMove) {
				a.checkResourceEnvironmentEffects(environment, span(module.file.Path, statement.Span), nil)
			}
			reachable = false
		case statement.Kind == syntax.KindBurn:
			a.resourceExpression(module, statement.Expression, environment, resourceMove)
		case statement.Kind == syntax.KindBreak || statement.Kind == syntax.KindContinue:
			a.checkResourceLoopExitEffects(environment, span(module.file.Path, statement.Span))
			a.captureResourceLoopEdge(environment, statement.Kind == syntax.KindContinue)
			reachable = false
		default:
			previous := a.directStatement
			if statement.Kind == syntax.KindExprStmt {
				a.directStatement = statement.Expression
			}
			reachable = a.resourceExpression(module, statement.Expression, environment, resourceRead)
			a.directStatement = previous
			if reachable && (statement.Kind == syntax.KindExprStmt || statement.Kind == syntax.KindDiscard) {
				a.checkDiscardedResourceCleanup(module, statement.Expression)
			}
		}
	}
	if reachable && block.Tail != nil {
		reachable = a.resourceExpression(module, block.Tail, environment, tailMode)
	}
	if scoped {
		if reachable {
			a.checkResourceEnvironmentEffects(environment, span(module.file.Path, block.Span), a.resourceScopes[scopeIndex])
		}
		for value := range a.resourceScopes[scopeIndex] {
			delete(environment, value)
		}
	}
	return reachable
}

func (a *analyzer) resourceFor(module *moduleScope, loop *ast.ForLoop, environment resourceEnvironment) {
	if loop == nil {
		return
	}
	a.resourceScopes = append(a.resourceScopes, make(map[*symbol]struct{}))
	scopeIndex := len(a.resourceScopes) - 1
	defer func() { a.resourceScopes = a.resourceScopes[:scopeIndex] }()
	if initializer := loop.Initializer; initializer != nil {
		if initializer.Binding != nil {
			binding := initializer.Binding
			value := a.bindingSymbols[binding]
			mode := resourceRead
			if value != nil && a.isResource(value.typ) {
				mode = resourceMove
			}
			a.resourceExpression(module, binding.Expression, environment, mode)
			a.trackSharedBinding(binding, value, environment)
			if value != nil && (a.isResource(value.typ) || rawSlot(value)) {
				environment[value] = resourceValueState{state: ResourceLive, declaration: span(module.file.Path, binding.NameSpan)}
				a.recordUse(environment[value].declaration, value, environment[value], resourceRead)
				a.resourceScopes[scopeIndex][value] = struct{}{}
			}
		} else if initializer.Kind == syntax.KindAssignment {
			a.resourceAssignment(module, initializer, environment)
		} else {
			a.resourceExpression(module, initializer.Expression, environment, resourceRead)
		}
	}
	a.resourceWhile(module, forAsWhile(loop), environment)
	a.checkResourceEnvironmentEffects(environment, span(module.file.Path, loop.Span), a.resourceScopes[scopeIndex])
	for value := range a.resourceScopes[scopeIndex] {
		delete(environment, value)
	}
}

func (a *analyzer) resourceAssignment(module *moduleScope, statement *ast.Statement, environment resourceEnvironment) {
	a.checkDependentWrite(statement.Target, environment)
	if indexedAssignmentTarget(statement.Target) {
		a.resourceExpression(module, statement.Target, environment, resourceRead)
		a.resourceExpression(module, statement.Expression, environment, resourceRead)
		return
	}
	a.resourceExpression(module, statement.Expression, environment, resourceMove)
	if statement.Target == nil {
		return
	}
	target := a.resolved[statement.Target]
	if target == nil || !a.isResource(target.typ) {
		a.resourceExpression(module, statement.Target, environment, resourceRead)
		return
	}
	state, tracked := environment[target]
	if !tracked {
		return
	}
	if state.parents != nil {
		a.addUnsupported(module.file.Path, statement.Target.Span, "dependent resource cannot be replaced")
		return
	}
	at := span(module.file.Path, statement.Target.Span)
	a.recordResourceStates(environment, at, "before")
	if state.state == ResourceLive {
		a.checkResourceValueEffects(target, at)
	}
	if state.state != ResourceMaybeLive {
		a.recordUse(at, target, state, resourceReassign)
		state.state = ResourceLive
		state.move = nil
		environment[target] = state
	}
	a.recordResourceStates(environment, at, "after")
}

func (a *analyzer) resourceExpression(module *moduleScope, expression *ast.Expression, environment resourceEnvironment, mode resourceUse) bool {
	if a.canceled() {
		return false
	}
	if expression == nil {
		return true
	}
	at := span(module.file.Path, expression.Span)
	a.recordResourceStates(environment, at, "before")
	reachable := true
	switch expression.Kind {
	case syntax.KindPath:
		if module.file.Module.V2 {
			transferring := mode == resourceMove || mode == resourceClose || mode == resourceUnpack
			_, tracked := environment[a.resolved[expression]]
			// A by-value T parameter may specialize to a copyable value.
			// Owned specializations still require a real consuming use.
			sym := a.resolved[expression]
			copied := sym != nil && sym.genericValue && !tracked && !a.isResource(sym.typ)
			if expression.Cooked == "move" && !copied && (!tracked || !transferring) {
				a.addUnsupported(module.file.Path, expression.Span, "move requires a consuming resource use")
			}
			if transferring && tracked && expression.Cooked != "move" && a.isResource(a.resolved[expression].typ) {
				a.addUnsupported(module.file.Path, expression.Span, "resource transfer requires move "+expression.Text)
			}
		}
		a.resourcePath(expression, environment, mode)
	case syntax.KindGroup, syntax.KindUnsafe:
		if len(expression.Children) == 1 {
			reachable = a.resourceExpression(module, expression.Children[0], environment, mode)
		}
	case syntax.KindPrefix:
		if expression.Text == "&mut" && len(expression.Children) == 1 {
			a.checkDependentWrite(expression.Children[0], environment)
		}
		childMode := resourceRead
		if expression.Text == "&" || expression.Text == "&mut" {
			childMode = resourceBorrow
		}
		if expression.Text != "&" && expression.Text != "&mut" && expression.Text != "*" {
			childMode = mode
		}
		if len(expression.Children) == 1 {
			a.resourceExpression(module, expression.Children[0], environment, childMode)
		}
	case syntax.KindCall:
		reachable = a.resourceCall(module, expression, environment)
	case syntax.KindPropagate:
		if len(expression.Children) == 1 {
			reachable = a.resourceExpression(module, expression.Children[0], environment, resourceMove)
			if reachable {
				// The error alternative returns before any subsequent success-path
				// transfer. The operand is consumed on both alternatives.
				a.checkResourceEnvironmentEffects(environment, at, nil)
			}
		}
	case ast.PrivateStoragePut:
		if len(expression.Children) == 2 {
			a.resourceExpression(module, expression.Children[0], environment, resourceRead)
			a.resourceExpression(module, expression.Children[1], environment, resourceMove)
		}
	case syntax.KindRecord:
		reachable = a.resourceRecord(module, expression, environment)
	case syntax.KindFieldExpr:
		if expression.Text == "is_ok" && len(expression.Children) == 1 && isResultType(a.expressionTypes[expression.Children[0]]) {
			scrutinee := expression.Children[0]
			scrutineeMode := resourceRead
			if a.isResource(a.expressionTypes[scrutinee]) {
				scrutineeMode = resourceMove
			}
			a.resourceExpression(module, scrutinee, environment, scrutineeMode)
			if scrutineeMode == resourceMove {
				a.checkResourceValueEffects(&symbol{typ: a.expressionTypes[scrutinee]}, at)
			}
		} else {
			a.resourceField(module, expression, environment, mode)
		}
	case syntax.KindIf:
		reachable = a.resourceIf(module, expression, environment, mode)
	case syntax.KindBinary:
		if len(expression.Children) == 2 && (expression.Text == "&&" || expression.Text == "||") {
			reachable = a.resourceExpression(module, expression.Children[0], environment, resourceRead)
			if reachable {
				baseline := cloneResourceEnvironment(environment)
				right := cloneResourceEnvironment(baseline)
				rightReachable := a.resourceExpression(module, expression.Children[1], right, resourceRead)
				reachable = a.mergeResourceBranches(at, environment, baseline, []resourceBranch{
					{environment: baseline, reachable: true},
					{environment: right, reachable: rightReachable},
				})
			}
		} else {
			for _, child := range expression.Children {
				a.resourceExpression(module, child, environment, resourceRead)
			}
		}
	case syntax.KindWhile:
		a.resourceWhile(module, expression, environment)
	case syntax.KindSwitch:
		reachable = a.resourceMatch(module, expression, environment, mode)
	case syntax.KindBlock:
		reachable = a.resourceBlock(module, expression.Block, environment, true, mode)
	case syntax.KindRegion:
		if len(expression.Children) == 2 {
			a.resourceExpression(module, expression.Children[0], environment, resourceRead)
			reachable = a.resourceExpression(module, expression.Children[1], environment, mode)
		}
	default:
		for _, child := range expression.Children {
			a.resourceExpression(module, child, environment, resourceRead)
		}
	}
	a.recordResourceStates(environment, at, "after")
	return reachable
}

func (a *analyzer) resourcePath(expression *ast.Expression, environment resourceEnvironment, mode resourceUse) {
	value := a.resolved[expression]
	state, tracked := environment[value]
	if !tracked {
		return
	}
	use := span(value.source, expression.Span)
	a.recordUse(use, value, state, mode)
	if state.state == ResourceDead {
		related := []RelatedSpan{{Role: "declaration", Span: state.declaration}}
		if state.move != nil {
			related = append(related, RelatedSpan{Role: "move", Span: *state.move})
		}
		a.addDiagnosticRecord(Diagnostic{Code: "E1101", Primary: use, Related: related, ResourceName: value.name})
		return
	}
	if rawSlot(value) && mode != resourceConsumePointer {
		return
	}
	if state.state != ResourceLive || mode == resourceRead || mode == resourceBorrow {
		return
	}
	if state.parents != nil && mode != resourceClose && mode != resourceUnpack {
		a.addUnsupported(value.source, expression.Span, "dependent resource "+value.name+" cannot escape its cleanup scope; pass a shared reference")
		return
	}
	a.protectParent(value, expression, environment)
	move := use
	state.state = ResourceDead
	state.move = &move
	environment[value] = state
}

func (a *analyzer) resourceCall(module *moduleScope, expression *ast.Expression, environment resourceEnvironment) bool {
	if len(expression.Children) == 0 {
		return true
	}
	base := len(a.resourcePending)
	defer func() { a.resourcePending = a.resourcePending[:base] }()
	callee := a.resolved[expression.Children[0]]
	parameterOffset := 0
	if method := a.methodCalls[expression]; method != nil {
		callee = method
		parameterOffset = 1
		if field := expression.Children[0]; field != nil && len(field.Children) == 1 {
			mode := resourceRead
			if len(callee.function.Parameters) > 0 {
				parameter := &callee.function.Parameters[0]
				if value := a.parameter[parameter]; value != nil {
					if len(a.dependentCalls) != 0 {
						if _, mut, ok := hir.BorrowElement(value.typ); ok && mut {
							a.checkDependentWrite(field.Children[0], environment)
						}
					}
					if a.isResource(value.typ) {
						mode = resourceMove
					}
				}
			}
			if !a.resourceExpression(module, field.Children[0], environment, mode) {
				return false
			}
			a.retainResourcePending(a.expressionTypes[field.Children[0]], mode)
		}
	}
	if callee != nil && len(callee.parentSlots) != 0 && !a.dependentCalls[expression] {
		if len(callee.parentPaths) > 0 {
			a.addUnsupported(module.file.Path, expression.Span, "bind the dependent result locally or switch on it directly to preserve ownership on both paths")
		} else {
			a.addUnsupported(module.file.Path, expression.Span, "bind a dependent result directly with let or var and propagate a fallible acquisition with ?")
		}
	}
	if a.observeOwnership && callee != nil {
		a.recordForeignUse(span(module.file.Path, expression.Children[0].Span), callee)
	}
	var ownership []hir.OwnershipMode
	if callee != nil && len(callee.ownership.Slots) > 0 {
		ownership = callee.ownership.Slots
		if a.resourceCaller == nil || a.resourceCaller.forwardedCall != expression {
			a.checkAdoption(module, expression, ownership, callee.underlyingFFI().release)
		}
	}
	for index, argument := range expression.Children[1:] {
		mode := resourceRead
		if index < len(ownership) && ownership[index].Consumes() {
			switch {
			case argument.Kind == syntax.KindPath && rawSlot(a.resolved[argument]):
				mode = resourceConsumePointer
			case argument.Kind == syntax.KindFieldExpr && len(argument.Children) == 1 && a.resourceCleanupExempt != nil && a.resolved[argument.Children[0]] == a.resourceCleanupExempt:
				a.consumedFields[argument.Text]++
			default:
				a.addUnsupported(module.file.Path, argument.Span, "consuming FFI requires a named raw pointer or its owner's cleanup field")
			}
		}
		parameterIndex := index + parameterOffset
		if callee != nil && callee.function != nil && parameterIndex < len(callee.function.Parameters) {
			parameter := &callee.function.Parameters[parameterIndex]
			if value := a.parameter[parameter]; value != nil && a.isResource(value.typ) {
				mode = resourceMove
				if callee.closes && expression == a.directStatement && argument.Kind == syntax.KindPath {
					mode = resourceClose
				}
			}
		} else if isBuiltinVariantPath(expression.Children[0].Text) && a.isResource(a.expressionTypes[argument]) {
			mode = resourceMove
		}
		if !a.resourceExpression(module, argument, environment, mode) {
			return false
		}
		a.retainResourcePending(a.expressionTypes[argument], mode)
	}
	return true
}

func (a *analyzer) resourceMatch(module *moduleScope, expression *ast.Expression, environment resourceEnvironment, mode resourceUse) bool {
	if len(expression.Children) < 2 {
		return true
	}
	scrutinee := expression.Children[0]
	scrutineeMode := resourceRead
	if a.isResource(a.expressionTypes[scrutinee]) {
		scrutineeMode = resourceMove
	}
	var paths []resultOwner
	if module.file.StrictOwnership && scrutinee.Kind == syntax.KindCall && isResultType(a.expressionTypes[scrutinee]) {
		if fn := a.callableForCall(scrutinee); fn != nil && len(fn.parentSlots) > 0 {
			var temporary symbol
			a.bindParentSlots(module, scrutinee, fn, &temporary, environment, true)
			paths = temporary.resultOwners
		}
	}
	if source := a.resolved[scrutinee]; scrutinee.Kind == syntax.KindPath && source != nil && len(source.resultOwners) != 0 {
		paths = source.resultOwners
		scrutineeMode = resourceUnpack
	}
	a.resourceExpression(module, scrutinee, environment, scrutineeMode)
	baseline := cloneResourceEnvironment(environment)
	branches := make([]resourceBranch, 0, len(expression.Children)-1)
	for _, arm := range expression.Children[1:] {
		branch := cloneResourceEnvironment(baseline)
		if arm == nil || arm.Kind != syntax.KindPattern || len(arm.Children) != 2 {
			branches = append(branches, resourceBranch{environment: branch, reachable: true})
			continue
		}
		// Option and Result bind a single payload. Enum patterns can
		// introduce multiple named fields, each with its own consumption state.
		restore := a.inOwnerBranch("case", arm.Span.StartByte)
		var bindings []*symbol
		patternScope := len(a.resourceScopes) - 1
		pattern := arm.Children[0]
		if pattern != nil && pattern.Kind == syntax.KindPattern && len(pattern.Children) > 1 {
			for _, node := range pattern.Children[1:] {
				binding := a.resolved[node]
				if binding == nil || (!rawSlot(binding) && !a.isResource(binding.typ)) {
					continue
				}
				bindings = append(bindings, binding)
				branch[binding] = resourceValueState{state: ResourceLive, declaration: span(binding.source, binding.declaration)}
				if tag, ok := resultVariantPath(pattern.Text); ok && len(paths) > 0 {
					s := branch[binding]
					s.parents = a.payloadParents(paths, tag, binding)
					branch[binding] = s
				}
				a.recordUse(branch[binding].declaration, binding, branch[binding], resourceRead)
				// Loop exits inside this arm leave its payload scope.
				if patternScope >= 0 {
					a.resourceScopes[patternScope][binding] = struct{}{}
				}
			}
		}
		reachable := a.resourceExpression(module, arm.Children[1], branch, mode)
		for _, binding := range bindings {
			if patternScope >= 0 {
				delete(a.resourceScopes[patternScope], binding)
			}
			if reachable && a.isResource(binding.typ) {
				a.checkResourceEnvironmentEffects(branch, span(module.file.Path, arm.Span), map[*symbol]struct{}{binding: {}})
			}
			delete(branch, binding)
		}
		restore()
		branches = append(branches, resourceBranch{environment: branch, reachable: reachable})
	}
	return a.mergeResourceBranches(span(module.file.Path, expression.Span), environment, baseline, branches)
}

func (a *analyzer) resourceRecord(module *moduleScope, expression *ast.Expression, environment resourceEnvironment) bool {
	if len(expression.Children) == 0 {
		return true
	}
	constructor := a.resolved[expression.Children[0]]
	if constructor == nil {
		return true
	}
	info := a.resourceTypes[constructor.typ]
	if info == nil {
		if structure := a.structTypes[constructor.typ]; structure != nil {
			for _, fieldExpression := range expression.Children[1:] {
				if len(fieldExpression.Children) == 1 {
					if !a.resourceExpression(module, fieldExpression.Children[0], environment, resourceRead) {
						return false
					}
				}
			}
		}
		return true
	}
	base := len(a.resourcePending)
	defer func() { a.resourcePending = a.resourcePending[:base] }()
	for _, fieldExpression := range expression.Children[1:] {
		if len(fieldExpression.Children) != 1 {
			continue
		}
		mode := resourceRead
		if field, found := info.fields[fieldExpression.Text]; found && a.isResource(field.typ) {
			mode = resourceMove
		}
		if a.adopted[fieldExpression] {
			mode = resourceConsumePointer
		}
		if !a.resourceExpression(module, fieldExpression.Children[0], environment, mode) {
			return false
		}
		a.retainResourcePending(a.expressionTypes[fieldExpression.Children[0]], mode)
	}
	return true
}

func (a *analyzer) resourceField(module *moduleScope, expression *ast.Expression, environment resourceEnvironment, mode resourceUse) {
	if len(expression.Children) != 1 {
		return
	}
	receiver := expression.Children[0]
	// A grouped or projected receiver has a checked type even when it
	// has no symbol of its own. Only the diagnostic needs a root binding.
	ownerType := a.expressionTypes[receiver]
	if element, _, borrow := hir.BorrowElement(ownerType); borrow {
		ownerType = element
	}
	info := a.resourceTypes[ownerType]
	field, found := resourceField{}, false
	if info != nil {
		field, found = info.fields[expression.Text]
	} else if structure := a.structTypes[ownerType]; structure != nil {
		field, found = structure.fields[expression.Text]
	}
	if found && mode == resourceMove && a.isResource(field.typ) {
		ownerSpan := span(module.file.Path, receiver.Span)
		if owner := a.resolved[borrowPlaceRoot(receiver)]; owner != nil {
			ownerSpan = span(owner.source, owner.declaration)
		}
		a.addDiagnostic("E1103", span(module.file.Path, expression.Span),
			RelatedSpan{Role: "field", Span: field.declaration},
			RelatedSpan{Role: "owner", Span: ownerSpan},
		)
	}
	a.resourceExpression(module, receiver, environment, resourceRead)
}

func (a *analyzer) resourceIf(module *moduleScope, expression *ast.Expression, environment resourceEnvironment, mode resourceUse) bool {
	if len(expression.Children) < 2 {
		return true
	}
	a.resourceExpression(module, expression.Children[0], environment, resourceRead)
	baseline := cloneResourceEnvironment(environment)
	thenEnvironment := cloneResourceEnvironment(baseline)
	restore := a.inOwnerBranch("then", expression.Span.StartByte)
	thenReachable := a.resourceExpression(module, expression.Children[1], thenEnvironment, mode)
	restore()
	elseEnvironment := cloneResourceEnvironment(baseline)
	elseReachable := true
	if len(expression.Children) > 2 {
		restore := a.inOwnerBranch("else", expression.Span.StartByte)
		elseReachable = a.resourceExpression(module, expression.Children[2], elseEnvironment, mode)
		restore()
	}
	return a.mergeResourceBranches(span(module.file.Path, expression.Span), environment, baseline, []resourceBranch{
		{environment: thenEnvironment, reachable: thenReachable},
		{environment: elseEnvironment, reachable: elseReachable},
	})
}

func (a *analyzer) resourceWhile(module *moduleScope, expression *ast.Expression, environment resourceEnvironment) {
	if expression == nil || len(expression.Children) != 2 {
		return
	}
	condition := expression.Children[0]
	header := sourceSpan(module.file.Path, expression.Span.StartByte, condition.Span.EndByte)
	a.recordResourceStates(environment, header, "before")
	a.resourceExpression(module, condition, environment, resourceRead)
	baseline := cloneResourceEnvironment(environment)
	bodyEnvironment := cloneResourceEnvironment(baseline)
	a.resourceLoops = append(a.resourceLoops, resourceLoopFrame{
		header: header, baseline: cloneResourceEnvironment(baseline), scopeDepth: len(a.resourceScopes),
	})
	bodyReachable := a.resourceExpression(module, expression.Children[1], bodyEnvironment, resourceRead)
	frame := a.resourceLoops[len(a.resourceLoops)-1]
	a.resourceLoops = a.resourceLoops[:len(a.resourceLoops)-1]
	if bodyReachable {
		a.validateResourceLoopEdge(span(module.file.Path, expression.Span), frame, bodyEnvironment)
		a.checkResourceLoopCondition(module, condition, frame, bodyEnvironment)
	}
	for _, edge := range frame.edges {
		a.validateResourceLoopEdge(span(module.file.Path, expression.Span), frame, edge.environment)
		if edge.back {
			a.checkResourceLoopCondition(module, condition, frame, edge.environment)
		}
	}
}

func (a *analyzer) captureResourceLoopEdge(environment resourceEnvironment, back bool) {
	if len(a.resourceLoops) == 0 {
		return
	}
	index := len(a.resourceLoops) - 1
	a.resourceLoops[index].edges = append(a.resourceLoops[index].edges, resourceLoopEdge{environment: cloneResourceEnvironment(environment), back: back})
}

// An unchanged post-condition state can still contain a consumed condition
// operand. Check its next evaluation only on re-entry edges, with exited locals
// removed. A mismatched edge already has E1105 and is not a valid re-entry.
func (a *analyzer) checkResourceLoopCondition(module *moduleScope, condition *ast.Expression, frame resourceLoopFrame, actual resourceEnvironment) {
	environment := cloneResourceEnvironment(frame.baseline)
	for value, before := range frame.baseline {
		after, found := actual[value]
		if !found {
			after = before
		}
		if after.state != before.state {
			return
		}
		environment[value] = after
	}
	a.resourceExpression(module, condition, environment, resourceRead)
}

func (a *analyzer) validateResourceLoopEdge(loopSpan hir.Span, frame resourceLoopFrame, actual resourceEnvironment) {
	for value, before := range frame.baseline {
		after, found := actual[value]
		if !found {
			after = before
		}
		if before.state == after.state {
			continue
		}
		related := []RelatedSpan{
			{Role: "declaration", Span: before.declaration},
			{Role: "loop-header", Span: frame.header},
		}
		if after.move != nil {
			related = append(related, RelatedSpan{Role: "move", Span: *after.move})
		}
		a.addDiagnostic("E1105", loopSpan, related...)
	}
}

func (a *analyzer) mergeResourceBranches(at hir.Span, environment, baseline resourceEnvironment, branches []resourceBranch) bool {
	reachable := make([]resourceEnvironment, 0, len(branches))
	for _, branch := range branches {
		if branch.reachable {
			reachable = append(reachable, branch.environment)
		}
	}
	if len(reachable) == 0 {
		return false
	}
	for value, before := range baseline {
		joined, found := reachable[0][value]
		if !found {
			joined = before
		}
		for _, branch := range reachable[1:] {
			actual, found := branch[value]
			if !found {
				actual = before
			}
			joined = joinResourceState(joined, actual)
		}
		environment[value] = joined
		if joined.state != ResourceMaybeLive || before.state == ResourceMaybeLive {
			continue
		}
		related := []RelatedSpan{{Role: "declaration", Span: before.declaration}}
		if joined.move != nil {
			related = append(related, RelatedSpan{Role: "move", Span: *joined.move})
		}
		a.addDiagnostic("E1104", at, related...)
	}
	return true
}

func (a *analyzer) recordResourceStates(environment resourceEnvironment, at hir.Span, observation string) {
	if !a.observeResourceStates {
		return
	}
	for sym, value := range environment {
		if rawSlot(sym) {
			continue
		}
		fact := ResourceStateFact{
			Binding:     value.declaration,
			At:          at,
			Observation: observation,
			State:       value.state,
		}
		switch value.state {
		case ResourceLive:
			count := 1
			fact.CleanupObligations = &count
		case ResourceDead:
			count := 0
			fact.CleanupObligations = &count
		}
		a.resourceStates = append(a.resourceStates, fact)
	}
}

func (a *analyzer) isResource(value hir.Type) bool {
	if _, found := a.resourceTypes[value]; found {
		return true
	}
	if len(a.resourceTypes) == 0 {
		return false
	}
	switch value.Descriptor().Kind {
	case hir.TypeKindOption, hir.TypeKindResult:
		return hir.ContainsTaggedType(value, func(current hir.Type) bool {
			_, found := a.resourceTypes[current]
			return found
		})
	default:
		return false
	}
}

func (a *analyzer) beginResourceEffects(caller, exempt *symbol) {
	a.resourceCaller = caller
	a.adoption = nil
	a.dependentCalls = nil
	a.dependentChildren = nil
	a.adopted = nil
	a.resourceCleanupExempt = exempt
	if exempt != nil {
		a.consumedFields = map[string]int{}
	}
	a.resourceScopes = nil
	a.resourcePending = nil
}

func (a *analyzer) endResourceEffects() {
	a.resourceCaller = nil
	a.resourceCleanupExempt = nil
	a.resourceScopes = nil
	a.resourcePending = nil
}

func (a *analyzer) checkResourceLoopExitEffects(environment resourceEnvironment, at hir.Span) {
	if len(a.resourceLoops) == 0 {
		return
	}
	frame := a.resourceLoops[len(a.resourceLoops)-1]
	values := make(map[*symbol]struct{})
	for index := frame.scopeDepth; index < len(a.resourceScopes); index++ {
		for value := range a.resourceScopes[index] {
			values[value] = struct{}{}
		}
	}
	a.checkResourceCleanupEffects(environment, at, values, frame.scopeDepth+1)
}

func (a *analyzer) checkResourceEnvironmentEffects(environment resourceEnvironment, at hir.Span, only map[*symbol]struct{}) {
	pendingScope := -1
	if only == nil {
		pendingScope = 0
	}
	a.checkResourceCleanupEffects(environment, at, only, pendingScope)
}

func (a *analyzer) checkResourceCleanupEffects(environment resourceEnvironment, at hir.Span, only map[*symbol]struct{}, pendingScope int) {
	// Keep the first declaration per type so cleanup diagnostics retain their order.
	var values []*symbol
	firstByType := make(map[hir.Type]int)
	compareDeclaration := func(left, right *symbol) int {
		return compareSpan(span(left.source, left.declaration), span(right.source, right.declaration))
	}
	collect := func(value *symbol, state ResourceState) {
		if state != ResourceLive || value == a.resourceCleanupExempt || rawSlot(value) {
			return
		}
		if a.observeOwnership && at.EndByte > at.StartByte {
			exit := at
			exit.StartByte = at.EndByte - 1
			a.recordUse(exit, value, environment[value], resourceCleanup)
		}
		if i, found := firstByType[value.typ]; found {
			if compareDeclaration(value, values[i]) < 0 {
				values[i] = value
			}
			return
		}
		firstByType[value.typ] = len(values)
		values = append(values, value)
	}
	if only != nil {
		for value := range only {
			collect(value, environment[value].state)
		}
	} else {
		for value, state := range environment {
			collect(value, state.state)
		}
	}
	slices.SortFunc(values, compareDeclaration)
	seen := make(map[*symbol]struct{})
	checkedTypes := make(map[hir.Type]struct{})
	for _, value := range values {
		a.checkResourceValueEffectsOnce(value, at, seen, checkedTypes)
	}
	a.checkResourcePendingEffects(at, pendingScope, seen, checkedTypes)
}

func (a *analyzer) checkResourceValueEffects(value *symbol, at hir.Span) {
	a.checkResourceValueEffectsOnce(value, at, make(map[*symbol]struct{}), make(map[hir.Type]struct{}))
}

func (a *analyzer) checkResourceValueEffectsOnce(value *symbol, at hir.Span, seen map[*symbol]struct{}, checkedTypes map[hir.Type]struct{}) {
	if value == nil {
		return
	}
	// A cleanup batch has one source span and caller authority. Requirements
	// depend on type, and owner diagnostics are already unique within the batch.
	if _, checked := checkedTypes[value.typ]; checked {
		return
	}
	checkedTypes[value.typ] = struct{}{}
	blockers := a.nonDroppableResourceOwners(value.typ, make(map[hir.Type]struct{}))
	if len(blockers) > 0 {
		for _, owner := range blockers {
			if owner == nil {
				continue
			}
			if _, duplicate := seen[owner]; duplicate {
				continue
			}
			seen[owner] = struct{}{}
			_, declaration := a.resourceAllowsImplicitDrop(owner)
			a.addDiagnostic("E1108", at, RelatedSpan{
				Role: "ability-declaration", Span: span(owner.source, declaration),
			})
		}
		return
	}

	caller := a.resourceCaller
	if caller == nil || !caller.effectsValid {
		return
	}
	for _, requirement := range a.requiredDropEffects(value.typ) {
		owner := requirement.owner
		if owner == nil || !owner.effectsValid || len(missingSourceEffects(caller.effects, requirement.effects, a.executionSources[caller.source])) == 0 {
			continue
		}
		if _, duplicate := seen[owner]; duplicate {
			continue
		}
		seen[owner] = struct{}{}
		related := owner.declaration
		if owner.effectSpan.EndByte > owner.effectSpan.StartByte {
			related = owner.effectSpan
		}
		a.addDiagnostic("E7102", at, RelatedSpan{
			Role: "effect-declaration", Span: span(owner.source, related),
		})
	}
}

func (a *analyzer) requiredDropEffects(value hir.Type) []dropEffectRequirement {
	var result []dropEffectRequirement
	seen := make(map[hir.Type]struct{})
	var visit func(hir.Type)
	visit = func(current hir.Type) {
		if _, duplicate := seen[current]; duplicate {
			return
		}
		seen[current] = struct{}{}
		if info := a.resourceTypes[current]; info != nil && info.symbol != nil {
			result = append(result, dropEffectRequirement{owner: info.symbol, effects: slices.Clone(info.symbol.effects)})
			// Implicit field destruction follows the owner's user cleanup.
			// Moving the complete root transfers both obligations together.
			for _, field := range info.orderedFields {
				visit(field.typ)
			}
			return
		}
		if element, option := hir.OptionElement(current); option {
			visit(element)
			return
		}
		if success, failure, tagged := hir.ResultElements(current); tagged {
			visit(success)
			visit(failure)
		}
	}
	visit(value)
	return result
}

func cloneResourceEnvironment(source resourceEnvironment) resourceEnvironment {
	return maps.Clone(source)
}

func joinResourceState(left, right resourceValueState) resourceValueState {
	if left.state == right.state {
		if left.move == nil {
			left.move = right.move
		}
		return left
	}
	result := left
	result.state = ResourceMaybeLive
	if result.move == nil {
		result.move = right.move
	}
	return result
}

// Unbound expression values still execute cleanup. The must-use companion
// owns linear temporary diagnostics in ordinary functions; cleanup bodies do
// not run that pass, so their linear temporaries are checked here as well.
func (a *analyzer) checkDiscardedResourceCleanup(module *moduleScope, expression *ast.Expression) {
	if expression == nil || resourcePlaceExpression(expression) {
		return
	}
	value := a.expressionTypes[expression]
	if !a.isResource(value) {
		return
	}
	if len(a.nonDroppableResourceOwners(value, make(map[hir.Type]struct{}))) != 0 {
		if a.resourceCleanupExempt != nil {
			a.rejectDiscardedLinearResource(module, expression)
		}
		return
	}
	a.checkResourceValueEffects(&symbol{typ: value}, span(module.file.Path, expression.Span))
}

// Preserve nested branch identities for review without modifying join states.
func (a *analyzer) inOwnerBranch(kind string, offset int) func() {
	if !a.observeOwnership {
		return func() {}
	}
	old := a.ownerBranch
	a.ownerBranch = fmt.Sprintf("%s/%s@%d", old, kind, offset)
	return func() { a.ownerBranch = old }
}
