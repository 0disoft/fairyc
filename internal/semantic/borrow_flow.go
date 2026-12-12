package semantic

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/syntax"
)

// borrowValueState is the proof carried by one safe-borrow value at a source program point.
// Origins answer whether the value may escape; loans answer which local place remains protected.
// Pending loans are materialized only when the borrow is retained in a local, so call-bounded
// direct borrows do not accidentally become function-long facts.
type borrowValueState struct {
	known   bool
	origins []flowOrigin
	loans   []int
	pending []pendingBorrowLoan
}

type pendingBorrowLoan struct {
	subview bool
	owner   *symbol
	borrow  hir.Span
	kind    string
	origin  flowOrigin
}

type borrowLoanRecord struct {
	subview bool
	owner   *symbol
	binding *symbol
	fact    BorrowFact
}

type borrowLoanKey struct {
	subview     bool
	owner       *symbol
	binding     *symbol
	borrow      hir.Span
	kind        string
	originName  string
	originPlace hir.Span
}

// Values stored in environments are immutable. Evaluation and materialization
// clone values before modifying their evidence, and joins build new evidence.
// Forks and replacements therefore copy map entries while sharing the slices.
type borrowEnvironment map[*symbol]borrowValueState

// Liveness traversal shares immutable maps with snapshots and sibling branches.
// Clone before adding, advancing, or removing a fact; readers may retain a map.
type borrowLiveMap map[*symbol]hir.Span

type borrowLiveContext struct {
	breakLive    borrowLiveMap
	continueLive borrowLiveMap
}

type borrowLoopEdge struct {
	kind        syntax.Kind
	environment borrowEnvironment
}

type borrowLoopFrame struct {
	edges []borrowLoopEdge
}

type borrowReturnSourceKind uint8

const (
	borrowReturnInvalid borrowReturnSourceKind = iota
	borrowReturnParameter
	borrowReturnRegionParameter
	borrowReturnStatic
)

type borrowReturnSource struct {
	kind      borrowReturnSourceKind
	parameter int
	origin    flowOrigin
}

type borrowReturnSummary struct {
	subview bool
	known   bool
	sources []borrowReturnSource
}

type borrowReturnTarget struct {
	module   *moduleScope
	function *ast.Function
	symbol   *symbol
}

type borrowFlowAnalyzer struct {
	// Temporary call stacks must clear retired evidence with slices.Delete.
	// Selecting a storage place does not read the named root's value. Other
	// expressions inside its selectors remain ordinary reads.
	ownerReadPlace      *ast.Expression
	analyzer            *analyzer
	module              *moduleScope
	function            *ast.Function
	loans               []borrowLoanRecord
	liveAfter           map[*ast.Statement]borrowLiveMap
	liveAfterExpression map[*ast.Expression]borrowLiveMap
	callBorrows         []borrowValueState
	callAccesses        []borrowCallAccess
	assignmentBorrow    *borrowValueState
	assignmentLastUse   hir.Span
	loanByKey           map[borrowLoanKey]int
	ownerBindings       borrowOwnerBindingIndex
	loops               []borrowLoopFrame
	probeDepth          int
	neutralScalars      map[*ast.Expression]bool

	summarizing   bool
	returnSeen    bool
	returnKnown   bool
	returnSubview bool
	returnSources []borrowReturnSource
}

func (a *analyzer) inferBorrowReturnSummaries() {
	var targets []*borrowReturnTarget
	targetBySymbol := make(map[*symbol]*borrowReturnTarget)
	for _, module := range a.moduleOrder {
		for index := range module.file.Module.Functions {
			function := &module.file.Module.Functions[index]
			value := a.functions[function]
			if value == nil {
				continue
			}
			if !containsSafeBorrow(value.typ) {
				continue
			}
			a.borrowReturns[value] = borrowReturnSummary{}
			target := &borrowReturnTarget{module: module, function: function, symbol: value}
			targets = append(targets, target)
			targetBySymbol[value] = target
		}
	}
	if len(targets) == 0 {
		return
	}

	callers := make(map[*symbol][]*borrowReturnTarget)
	for _, caller := range targets {
		for _, callee := range a.borrowReturnDependencies(caller.function, targetBySymbol) {
			callers[callee] = append(callers[callee], caller)
		}
	}

	queue := append([]*borrowReturnTarget(nil), targets...)
	queued := make(map[*symbol]bool, len(targets))
	for _, target := range targets {
		queued[target.symbol] = true
	}
	for len(queue) > 0 {
		if a.canceled() {
			return
		}
		target := queue[0]
		queue = queue[1:]
		queued[target.symbol] = false
		next := a.inferBorrowReturnSummary(target.module, target.function)
		if sameBorrowReturnSummary(a.borrowReturns[target.symbol], next) {
			continue
		}
		a.borrowReturns[target.symbol] = next
		for _, caller := range callers[target.symbol] {
			if queued[caller.symbol] {
				continue
			}
			queue = append(queue, caller)
			queued[caller.symbol] = true
		}
	}
}

func (a *analyzer) borrowReturnDependencies(function *ast.Function, targets map[*symbol]*borrowReturnTarget) []*symbol {
	if function == nil || function.Body == nil {
		return nil
	}
	inventory := flowInventory{}
	inventory.collectFunction(function.Body)
	seen := make(map[*symbol]bool)
	var result []*symbol
	for _, expression := range inventory.expressions {
		if expression == nil || expression.Kind != syntax.KindCall || len(expression.Children) == 0 {
			continue
		}
		callee := a.callableForCall(expression)
		if targets[callee] == nil || seen[callee] {
			continue
		}
		seen[callee] = true
		result = append(result, callee)
	}
	return result
}

func (a *analyzer) inferBorrowReturnSummary(module *moduleScope, function *ast.Function) borrowReturnSummary {
	if function == nil || function.Body == nil {
		return borrowReturnSummary{}
	}
	flow := &borrowFlowAnalyzer{
		analyzer: a, module: module, function: function,
		liveAfter:   make(map[*ast.Statement]borrowLiveMap),
		loanByKey:   make(map[borrowLoanKey]int),
		summarizing: true, returnKnown: true,
	}
	environment := flow.parameterEnvironment()
	flow.evaluateBlock(function.Body, environment, true)
	if a.borrowWorkExhausted(function) || !flow.returnSeen || !flow.returnKnown {
		return borrowReturnSummary{}
	}
	return borrowReturnSummary{
		subview: flow.returnSubview,
		known:   true,
		sources: compactBorrowReturnSources(flow.returnSources),
	}
}

func (a *analyzer) borrowFlowFunction(module *moduleScope, function *ast.Function) {
	if function == nil || function.Body == nil {
		return
	}
	flow := &borrowFlowAnalyzer{
		analyzer: a, module: module, function: function,
		liveAfter:           make(map[*ast.Statement]borrowLiveMap),
		liveAfterExpression: make(map[*ast.Expression]borrowLiveMap),
		loanByKey:           make(map[borrowLoanKey]int),
	}
	flow.liveBlock(function.Body, make(borrowLiveMap), borrowLiveContext{})
	environment := flow.parameterEnvironment()
	flow.evaluateBlock(function.Body, environment, true)
	for index := range flow.loans {
		flow.loans[index].fact.Function = a.functions[function].id
		a.borrows = append(a.borrows, flow.loans[index].fact)
	}
}

func (f *borrowFlowAnalyzer) parameterEnvironment() borrowEnvironment {
	environment := make(borrowEnvironment)
	for index := range f.function.Parameters {
		parameter := &f.function.Parameters[index]
		value := f.analyzer.parameter[parameter]
		if !isSafeBorrowSymbol(value) {
			continue
		}
		environment[value] = borrowValueState{
			known: true,
			origins: []flowOrigin{{
				name:        fmt.Sprintf("Param(%d)", index),
				declaration: span(f.module.file.Path, parameter.NameSpan),
			}},
		}
	}
	return environment
}

func (f *borrowFlowAnalyzer) evaluateBlock(block *ast.Block, environment borrowEnvironment, tailReturns bool) (borrowValueState, bool) {
	if f.analyzer.canceled() {
		return borrowValueState{}, false
	}
	if block == nil {
		return borrowValueState{}, true
	}
	if !f.consumeBorrowWork(block.Span, 1+len(environment)) {
		return borrowValueState{}, false
	}
	outer := make(map[*symbol]struct{}, len(environment))
	for value := range environment {
		outer[value] = struct{}{}
	}
	reachable := true
	for index := range block.Statements {
		if !reachable {
			break
		}
		reachable = f.evaluateStatement(&block.Statements[index], environment)
	}
	result := borrowValueState{}
	if reachable && block.Tail != nil {
		result, reachable = f.evaluateExpression(block.Tail, environment)
		if tailReturns {
			f.checkReturn(block.Tail, result)
			reachable = false
		}
	}
	for value := range environment {
		if _, retained := outer[value]; !retained {
			delete(environment, value)
		}
	}
	return result, reachable
}

func (f *borrowFlowAnalyzer) evaluateStatement(statement *ast.Statement, environment borrowEnvironment) bool {
	if statement == nil {
		return true
	}
	if statement.ByteFor != nil {
		return f.evaluateViewFor(statement, environment)
	}
	if statement.Binding != nil {
		f.checkDirectOwnerMove(statement, statement.Binding.Expression, environment)
		f.checkCallOwnerMoves(statement, statement.Binding.Expression, environment)
		value, reachable := f.evaluateExpression(statement.Binding.Expression, environment)
		binding := f.analyzer.bindingSymbols[statement.Binding]
		if reachable && isSafeBorrowSymbol(binding) {
			if !value.known {
				if !f.summarizing && !f.probing() {
					f.analyzer.addUnsupported(f.module.file.Path, statement.Binding.Expression.Span, "safe-borrow binding with unknown origin")
				}
				delete(environment, binding)
			} else {
				environment[binding] = f.materialize(value, binding)
			}
		}
		return reachable
	}
	if statement.For != nil {
		return f.evaluateFor(statement.For, environment)
	}

	switch statement.Kind {
	case syntax.KindReturn:
		f.checkDirectOwnerMove(statement, statement.Expression, environment)
		f.checkCallOwnerMoves(statement, statement.Expression, environment)
		value, _ := f.evaluateExpression(statement.Expression, environment)
		f.checkReturn(statement.Expression, value)
		return false
	case syntax.KindAssignment:
		f.checkReferenceStore(statement.Target, environment)
		if derefAssignmentTarget(statement.Target) {
			previous := f.liveAfter[statement]
			receiver := assignmentRootPath(statement.Target.Children[0])
			if binding := f.analyzer.resolved[receiver]; isSafeBorrowSymbol(binding) {
				retained, ok := f.cloneBorrowLive(statement.Target.Span, previous)
				if !ok {
					return false
				}
				if retained == nil {
					retained = make(borrowLiveMap)
				}
				retained[binding] = span(f.module.file.Path, statement.Target.Span)
				f.liveAfter[statement] = retained
			}
			f.checkDirectOwnerMove(statement, statement.Expression, environment)
			f.checkCallOwnerMoves(statement, statement.Expression, environment)
			f.liveAfter[statement] = previous
			held, reachable := f.evaluateExpression(statement.Target, environment)
			if !reachable {
				return false
			}
			base := len(f.callBorrows)
			f.callBorrows = append(f.callBorrows, held)
			priorBorrow, priorLastUse := f.assignmentBorrow, f.assignmentLastUse
			f.assignmentBorrow = &held
			f.assignmentLastUse = span(f.module.file.Path, statement.Target.Span)
			_, reachable = f.evaluateExpression(statement.Expression, environment)
			f.assignmentBorrow, f.assignmentLastUse = priorBorrow, priorLastUse
			f.callBorrows = slices.Delete(f.callBorrows, base, len(f.callBorrows))
			return reachable
		}
		f.checkDirectOwnerMove(statement, statement.Expression, environment)
		f.checkCallOwnerMoves(statement, statement.Expression, environment)
		if statement.Target != nil && statement.Target.Kind == syntax.KindFieldExpr && len(statement.Target.Children) == 1 {
			return f.evaluateFieldAssignment(statement, environment)
		}
		if indexedAssignmentTarget(statement.Target) {
			return f.evaluateSubviewIndexStore(statement, environment)
		}
		value, reachable := f.evaluateExpression(statement.Expression, environment)
		if !reachable {
			return false
		}
		target := f.analyzer.resolved[statement.Target]
		if isSafeBorrowSymbol(target) {
			if !value.known {
				if !f.summarizing && !f.probing() {
					f.analyzer.addUnsupported(f.module.file.Path, statement.Expression.Span, "safe-borrow assignment with unknown origin")
				}
				delete(environment, target)
			} else {
				environment[target] = f.materialize(value, target)
			}
			return true
		}
		f.checkOwnerAssignment(statement, target, environment)
		return true
	case syntax.KindBreak, syntax.KindContinue:
		f.captureLoopEdge(statement.Kind, environment)
		return false
	default:
		f.checkCallOwnerMoves(statement, statement.Expression, environment)
		_, reachable := f.evaluateExpression(statement.Expression, environment)
		// Match and block joins must exclude an always-trapping assertion,
		// just as the type checker excludes its noncontinuing path.
		return reachable && !(statement.Kind == syntax.KindAssert && statement.Expression != nil &&
			statement.Expression.Kind == syntax.KindLiteral && statement.Expression.Text == "false")
	}
}

func (f *borrowFlowAnalyzer) evaluateFor(loop *ast.ForLoop, environment borrowEnvironment) bool {
	if loop == nil {
		return true
	}
	outer := make(map[*symbol]struct{}, len(environment))
	for value := range environment {
		outer[value] = struct{}{}
	}
	if loop.Initializer != nil && !f.evaluateStatement(loop.Initializer, environment) {
		return false
	}
	_, reachable := f.evaluateWhile(forAsWhile(loop), environment)
	for value := range environment {
		if _, retained := outer[value]; !retained {
			delete(environment, value)
		}
	}
	return reachable
}

func (f *borrowFlowAnalyzer) evaluateExpression(expression *ast.Expression, environment borrowEnvironment) (borrowValueState, bool) {
	if f.analyzer.canceled() {
		return borrowValueState{}, false
	}
	if expression == nil {
		return borrowValueState{}, true
	}
	if f.analyzer.rawAccesses != nil {
		f.checkRawAccess(expression, environment)
	}
	if !f.consumeBorrowWork(expression.Span, 1) {
		return borrowValueState{}, false
	}
	switch expression.Kind {
	case ast.PrivateSharedReborrow:
		value, reachable := f.evaluateExpression(expression.Children[0], environment)
		return f.sharedReborrowValue(expression, value), reachable
	case ast.PrivateStorageBorrow:
		if len(expression.Children) != 2 && len(expression.Children) != 3 {
			return borrowValueState{known: false}, true
		}
		owner, reachable := f.evaluateExpression(expression.Children[0], environment)
		if !reachable {
			return borrowValueState{}, false
		}
		base := len(f.callBorrows)
		f.callBorrows = append(f.callBorrows, owner)
		defer func() { f.callBorrows = slices.Delete(f.callBorrows, base, len(f.callBorrows)) }()
		for _, argument := range expression.Children[1:] {
			if _, reachable := f.evaluateConstructorMetadata(argument, expression.Children[0], environment); !reachable {
				return borrowValueState{}, false
			}
		}
		value := cloneBorrowValue(owner)
		// A mutable storage view is a child of the owner reference, even
		// when that reference is a parameter with no local root loan.
		// Carry its generation through return summaries and tagged payloads.
		if expression.Text == "borrow-mut" && hir.MutableIndexedView(f.analyzer.expressionTypes[expression]) {
			for _, origin := range value.origins {
				value.pending = append(value.pending, pendingBorrowLoan{
					subview: true, owner: f.analyzer.resolved[assignmentRootPath(expression.Children[0])],
					borrow: span(f.module.file.Path, expression.Span), kind: "mutable", origin: origin,
				})
			}
		}
		return value, true
	case syntax.KindLiteral:
		if isStaticBorrowExpression(expression) && f.expressionReturnsBorrow(expression) {
			origin := flowOrigin{name: "Static", declaration: span(f.module.file.Path, expression.Span)}
			return borrowValueState{
				known: true, origins: []flowOrigin{origin},
				pending: []pendingBorrowLoan{{borrow: span(f.module.file.Path, expression.Span), kind: "shared", origin: origin}},
			}, true
		}
		return borrowValueState{}, true
	case syntax.KindFieldExpr:
		// Fixed-array length is type metadata, including while an exclusive
		// element borrow evaluates its index. It does not read array storage.
		if expression.Text == "len" && len(expression.Children) == 1 {
			if _, _, array := hir.FixedArrayParts(f.analyzer.expressionTypes[expression.Children[0]]); array {
				return f.evaluateOwnerPlace(expression.Children[0], environment)
			}
		}
		if expression.Text == "len" && len(expression.Children) == 1 {
			if _, indexed := hir.IndexedViewElement(f.analyzer.expressionTypes[expression.Children[0]]); indexed {
				return f.evaluateChildren(expression.Children, environment)
			}
		}
		return f.evaluateReferentRead(expression, environment)
	case syntax.KindPath:
		if variant, ok := optionVariantPath(expression.Text); ok && variant == optionVariantNone {
			if _, option := hir.OptionElement(f.analyzer.expressionTypes[expression]); option {
				return borrowValueState{known: true}, true
			}
		}
		value := f.analyzer.resolved[expression]
		f.checkAssignmentOwnerRead(expression, value)
		f.checkSubviewPathAccess(expression, value, environment)
		if !isSafeBorrowSymbol(value) {
			return borrowValueState{}, true
		}
		state, found := environment[value]
		if !found {
			return borrowValueState{known: false}, true
		}
		f.markUse(state, span(f.module.file.Path, expression.Span))
		return cloneBorrowValue(state), true
	case syntax.KindPrefix:
		if isBorrowExpression(expression) {
			if selected := arraySubviewSelection(expression.Children[0]); selected != nil {
				if _, _, array := hir.FixedArrayParts(f.analyzer.expressionTypes[selected.Children[0]]); array {
					return f.evaluateArrayPlace(expression, selected, expression.Text == "&mut", environment)
				}
			}
			if index := indexedPlace(expression.Children[0]); index != nil {
				if _, _, array := hir.FixedArrayParts(f.analyzer.expressionTypes[index.Children[0]]); array {
					return f.evaluateArrayElementBorrow(expression, index, environment)
				}
				return f.evaluateIndexedPlace(index, expression.Text == "&mut", true, environment)
			}
			root := borrowPlaceRoot(expression.Children[0])
			if root != expression.Children[0] {
				if _, _, borrowed := hir.BorrowElement(f.analyzer.expressionTypes[root]); borrowed {
					return f.evaluateFieldBorrowRoot(expression, root, environment)
				}
			}
			f.checkBorrowCreation(expression, environment)
			owner := f.analyzer.resolved[root]
			if owner == nil {
				return borrowValueState{known: false}, true
			}
			origin := f.analyzer.originForSymbol(owner)
			return borrowValueState{
				known: true, origins: []flowOrigin{origin},
				pending: []pendingBorrowLoan{{
					subview: expression.Text == "&mut" && root != expression.Children[0],
					owner:   owner, borrow: span(f.module.file.Path, expression.Span),
					kind: borrowKind(expression.Text), origin: origin,
				}},
			}, true
		}
		if expression.Text == "*" {
			return f.evaluateReferentRead(expression, environment)
		}
		return f.evaluateChildren(expression.Children, environment)
	case syntax.KindGroup, syntax.KindUnsafe:
		if len(expression.Children) == 1 {
			return f.evaluateExpression(expression.Children[0], environment)
		}
		return f.evaluateChildren(expression.Children, environment)
	case syntax.KindCast:
		value, reachable := f.evaluateChildren(expression.Children, environment)
		if !f.expressionReturnsBorrow(expression) {
			// Taking the address still checks safe borrow creation, but a raw
			// pointer result is not a retained safe reference or call loan.
			return borrowValueState{}, reachable
		}
		return value, reachable
	case syntax.KindSlice:
		return f.evaluateSubview(expression, environment)
	case syntax.KindIndex:
		if len(expression.Children) == 2 {
			if arrayFieldRoot(expression.Children[0]) != nil && f.analyzer.inlineArrayField(f.analyzer.expressionTypes[expression.Children[0]]) {
				return f.evaluateArrayFieldPlace(arrayFieldRoot(expression.Children[0]), expression, false, environment)
			}
			if _, indexed := hir.IndexedViewElement(f.analyzer.expressionTypes[expression.Children[0]]); indexed {
				return f.evaluateBorrowedIndex(expression, environment)
			}
		}
		return f.evaluateChildren(expression.Children, environment)
	case syntax.KindBlock:
		return f.evaluateBlock(expression.Block, environment, false)
	case syntax.KindIf:
		return f.evaluateIf(expression, environment)
	case syntax.KindSwitch:
		return f.evaluateMatch(expression, environment)
	case syntax.KindWhile:
		return f.evaluateWhile(expression, environment)
	case syntax.KindPropagate:
		return f.evaluatePropagate(expression, environment)
	case syntax.KindCall:
		base := len(f.callBorrows)
		accessBase := len(f.callAccesses)
		defer func() {
			f.callBorrows = slices.Delete(f.callBorrows, base, len(f.callBorrows))
			f.callAccesses = slices.Delete(f.callAccesses, accessBase, len(f.callAccesses))
		}()
		if isStaticBorrowExpression(expression) && f.expressionReturnsBorrow(expression) {
			origin := flowOrigin{name: "Static", declaration: span(f.module.file.Path, expression.Span)}
			return borrowValueState{
				known: true, origins: []flowOrigin{origin},
				pending: []pendingBorrowLoan{{borrow: span(f.module.file.Path, expression.Span), kind: "shared", origin: origin}},
			}, true
		}
		if isBorrowedViewConstructorCall(expression) {
			if len(expression.Children) != 4 {
				return borrowValueState{known: false}, true
			}
			argumentValues := make([]borrowValueState, 0, 3)
			for index, argument := range expression.Children[1:] {
				var value borrowValueState
				var reachable bool
				if index == 0 {
					value, reachable = f.evaluateExpression(argument, environment)
				} else {
					value, reachable = f.evaluateConstructorMetadata(argument, expression.Children[1], environment)
				}
				if !reachable {
					return borrowValueState{}, false
				}
				argumentValues = append(argumentValues, value)
				f.callBorrows = append(f.callBorrows, value)
			}
			return cloneBorrowValue(argumentValues[0]), true
		}
		if f.analyzer.isRegionAllocationCall(expression) {
			for index := range expression.Children {
				if _, reachable := f.evaluateExpression(expression.Children[index], environment); !reachable {
					return borrowValueState{}, false
				}
			}
			return f.regionBorrowValue(expression), true
		}
		if payload, payloadType, tagged := f.taggedConstructorPayload(expression); tagged {
			value, reachable := f.evaluateExpression(payload, environment)
			if !reachable {
				return borrowValueState{}, false
			}
			if containsSafeBorrow(payloadType) {
				return value, true
			}
			return borrowValueState{known: true}, true
		}
		if len(expression.Children) == 0 {
			return borrowValueState{known: false}, true
		}
		calleeValue, reachable := f.evaluateExpression(expression.Children[0], environment)
		if !reachable {
			return borrowValueState{}, false
		}
		f.callBorrows = append(f.callBorrows, calleeValue)
		offset := 0
		if f.analyzer.methodCalls[expression] != nil {
			offset = 1
			f.checkCallReferenceArgument(expression, 0, expression.Children[0].Children[0], calleeValue, environment)
		}
		arguments := expression.Children[1:]
		argumentValues := make([]borrowValueState, 0, len(arguments))
		for index, argument := range arguments {
			value, reachable := f.evaluateExpression(argument, environment)
			if !reachable {
				return borrowValueState{}, false
			}
			argumentValues = append(argumentValues, value)
			f.checkCallReferenceArgument(expression, index+offset, argument, value, environment)
			f.callBorrows = append(f.callBorrows, value)
		}
		if f.analyzer.methodCalls[expression] != nil {
			callee := expression.Children[0]
			if callee != nil && len(callee.Children) == 1 {
				arguments = append([]*ast.Expression{callee.Children[0]}, arguments...)
				argumentValues = append([]borrowValueState{calleeValue}, argumentValues...)
			}
		}
		if f.expressionReturnsBorrow(expression) {
			return f.callBorrowValue(expression, arguments, argumentValues), true
		}
		return borrowValueState{}, true
	default:
		return f.evaluateChildren(expression.Children, environment)
	}
}

func (f *borrowFlowAnalyzer) evaluateChildren(children []*ast.Expression, environment borrowEnvironment) (borrowValueState, bool) {
	result := borrowValueState{}
	for _, child := range children {
		value, reachable := f.evaluateExpression(child, environment)
		if !reachable {
			return value, false
		}
		result = value
	}
	return result, true
}

func (f *borrowFlowAnalyzer) callBorrowValue(call *ast.Expression, arguments []*ast.Expression, values []borrowValueState) borrowValueState {
	if call == nil || len(call.Children) == 0 {
		return borrowValueState{known: false}
	}
	callee := f.analyzer.callableForCall(call)
	summary, found := f.analyzer.borrowReturns[callee]
	if !found || !summary.known {
		return borrowValueState{known: false}
	}
	if len(summary.sources) == 0 {
		return borrowValueState{known: true}
	}

	selected := make([]borrowValueState, 0, len(summary.sources))
	for _, source := range summary.sources {
		switch source.kind {
		case borrowReturnParameter:
			if source.parameter < 0 || source.parameter >= len(arguments) || source.parameter >= len(values) ||
				!f.expressionReturnsBorrow(arguments[source.parameter]) {
				return borrowValueState{known: false}
			}
			value := cloneBorrowValue(values[source.parameter])
			if summary.subview {
				for _, origin := range value.origins {
					value.pending = append(value.pending, pendingBorrowLoan{subview: true,
						owner:  f.analyzer.resolved[assignmentRootPath(arguments[source.parameter])],
						borrow: span(f.module.file.Path, call.Span), kind: "mutable", origin: origin})
				}
			}
			selected = append(selected, value)
		case borrowReturnRegionParameter:
			if source.parameter < 0 || source.parameter >= len(arguments) {
				return borrowValueState{known: false}
			}
			value := f.regionArgumentBorrowValue(arguments[source.parameter], source.origin)
			if !value.known {
				return borrowValueState{known: false}
			}
			selected = append(selected, value)
		case borrowReturnStatic:
			selected = append(selected, borrowValueState{known: true, origins: []flowOrigin{source.origin}})
		default:
			return borrowValueState{known: false}
		}
	}
	return mergeBorrowValues(selected)
}

func (f *borrowFlowAnalyzer) regionArgumentBorrowValue(expression *ast.Expression, source flowOrigin) borrowValueState {
	for expression != nil && (expression.Kind == syntax.KindGroup || expression.Kind == syntax.KindUnsafe) && len(expression.Children) == 1 {
		expression = expression.Children[0]
	}
	if expression == nil || expression.Kind != syntax.KindPath {
		return borrowValueState{known: false}
	}
	value := f.analyzer.resolved[expression]
	allocation := source.allocation
	switch {
	case value != nil && value.kind == "parameter" && value.typ == hir.TypeRegion:
		return borrowValueState{known: true, origins: []flowOrigin{{
			name:        fmt.Sprintf("RegionParam(%d)", f.analyzer.parameterIndex[value]),
			declaration: span(value.source, value.declaration),
			allocation:  allocation,
		}}}
	case value != nil && value.kind == "region":
		return borrowValueState{known: true, origins: []flowOrigin{{
			name:        "LocalRegion(" + value.name + ")",
			declaration: span(value.source, value.declaration),
			allocation:  allocation,
		}}}
	default:
		return borrowValueState{known: false}
	}
}

func (f *borrowFlowAnalyzer) evaluateIf(expression *ast.Expression, environment borrowEnvironment) (borrowValueState, bool) {
	if len(expression.Children) < 2 {
		return borrowValueState{known: false}, true
	}
	if _, reachable := f.evaluateExpression(expression.Children[0], environment); !reachable {
		return borrowValueState{}, false
	}
	base := cloneBorrowEnvironment(environment)
	var branchValues []borrowValueState
	var branchEnvironments []borrowEnvironment
	for _, branch := range expression.Children[1:] {
		branchEnvironment := cloneBorrowEnvironment(base)
		value, reachable := f.evaluateExpression(branch, branchEnvironment)
		if reachable {
			branchValues = append(branchValues, value)
			branchEnvironments = append(branchEnvironments, branchEnvironment)
		}
	}
	if len(expression.Children) == 2 {
		branchEnvironments = append(branchEnvironments, base)
	}
	if len(branchEnvironments) == 0 {
		return borrowValueState{}, false
	}
	replaceBorrowEnvironment(environment, mergeBorrowEnvironments(base, branchEnvironments))
	if !f.expressionReturnsBorrow(expression) {
		return borrowValueState{}, true
	}
	return mergeBorrowValues(branchValues), true
}

func (f *borrowFlowAnalyzer) evaluateMatch(expression *ast.Expression, environment borrowEnvironment) (borrowValueState, bool) {
	if len(expression.Children) < 2 {
		return borrowValueState{known: false}, true
	}
	scrutinee := expression.Children[0]
	scrutineeValue, reachable := f.evaluateExpression(scrutinee, environment)
	if !reachable {
		return borrowValueState{}, false
	}
	scrutineeType := f.analyzer.expressionTypes[scrutinee]
	base := cloneBorrowEnvironment(environment)
	var branchValues []borrowValueState
	var branchEnvironments []borrowEnvironment
	for _, arm := range expression.Children[1:] {
		if arm == nil || len(arm.Children) < 2 {
			continue
		}
		branchEnvironment := cloneBorrowEnvironment(base)
		binding, bindingType := f.matchPayloadBinding(arm, scrutineeType)
		if binding != nil && containsSafeBorrow(bindingType) {
			if !scrutineeValue.known {
				if !f.summarizing && !f.probing() {
					f.analyzer.addUnsupported(f.module.file.Path, arm.Children[0].Span, "safe-borrow match binding with unknown origin")
				}
			} else {
				branchEnvironment[binding] = f.materialize(scrutineeValue, binding)
			}
		}
		value, reachable := f.evaluateExpression(arm.Children[len(arm.Children)-1], branchEnvironment)
		if binding != nil {
			delete(branchEnvironment, binding)
		}
		if reachable {
			branchValues = append(branchValues, value)
			branchEnvironments = append(branchEnvironments, branchEnvironment)
		}
	}
	if len(branchEnvironments) == 0 {
		return borrowValueState{}, false
	}
	replaceBorrowEnvironment(environment, mergeBorrowEnvironments(base, branchEnvironments))
	if !f.expressionReturnsBorrow(expression) {
		return borrowValueState{}, true
	}
	return mergeBorrowValues(branchValues), true
}

func (f *borrowFlowAnalyzer) taggedConstructorPayload(expression *ast.Expression) (*ast.Expression, hir.Type, bool) {
	if expression == nil || expression.Kind != syntax.KindCall || len(expression.Children) != 2 {
		return nil, hir.TypeInvalid, false
	}
	callee := expression.Children[0]
	if callee == nil {
		return nil, hir.TypeInvalid, false
	}
	resultType := f.analyzer.expressionTypes[expression]
	if variant, ok := resultVariantPath(callee.Text); ok {
		success, failure, result := hir.ResultElements(resultType)
		if !result {
			return nil, hir.TypeInvalid, false
		}
		if variant == resultVariantErr {
			return expression.Children[1], failure, true
		}
		return expression.Children[1], success, true
	}
	if variant, ok := optionVariantPath(callee.Text); ok && variant == optionVariantSome {
		payload, option := hir.OptionElement(resultType)
		if option {
			return expression.Children[1], payload, true
		}
	}
	return nil, hir.TypeInvalid, false
}

func (f *borrowFlowAnalyzer) matchPayloadBinding(arm *ast.Expression, scrutineeType hir.Type) (*symbol, hir.Type) {
	if arm == nil || arm.Kind != syntax.KindPattern || len(arm.Children) != 2 {
		return nil, hir.TypeInvalid
	}
	pattern := arm.Children[0]
	if pattern == nil || pattern.Kind != syntax.KindPattern {
		return nil, hir.TypeInvalid
	}
	if success, failure, ok := hir.ResultElements(scrutineeType); ok {
		if len(pattern.Children) != 2 {
			return nil, hir.TypeInvalid
		}
		variant, valid := resultVariantPath(pattern.Text)
		if !valid {
			return nil, hir.TypeInvalid
		}
		payloadType := success
		if variant == resultVariantErr {
			payloadType = failure
		}
		return f.analyzer.resolved[pattern.Children[1]], payloadType
	}
	if payloadType, ok := hir.OptionElement(scrutineeType); ok {
		variant, valid := optionVariantPath(pattern.Text)
		if !valid || variant != optionVariantSome || len(pattern.Children) != 2 {
			return nil, hir.TypeInvalid
		}
		return f.analyzer.resolved[pattern.Children[1]], payloadType
	}
	return nil, hir.TypeInvalid
}

func (f *borrowFlowAnalyzer) evaluatePropagate(expression *ast.Expression, environment borrowEnvironment) (borrowValueState, bool) {
	if expression == nil || len(expression.Children) != 1 {
		return borrowValueState{known: false}, true
	}
	operand := expression.Children[0]
	value, reachable := f.evaluateExpression(operand, environment)
	if !reachable {
		return value, false
	}
	success, failure, ok := hir.ResultElements(f.analyzer.expressionTypes[operand])
	if !ok {
		return borrowValueState{known: false}, true
	}
	if containsSafeBorrow(failure) {
		f.checkReturn(expression, value)
	}
	if containsSafeBorrow(success) {
		return value, true
	}
	return borrowValueState{known: true}, true
}

func (f *borrowFlowAnalyzer) evaluateWhile(expression *ast.Expression, environment borrowEnvironment) (borrowValueState, bool) {
	if len(expression.Children) != 2 {
		return f.evaluateChildren(expression.Children, environment)
	}
	condition := expression.Children[0]
	bodyExpression := expression.Children[1]
	// Entry and headers are read-only until the final join replaces environment.
	// Each evaluation owns one clone; joins read their inputs and build new maps.
	entry := environment
	header := entry

	// Every join can only add one of the function's finite source origins or
	// canonical loan-site IDs. Probe iterations suppress diagnostics and return
	// facts; the converged header is evaluated once with observable effects.
	limit := len(f.analyzer.expressionTypes) + 1
	if f.canSkipScalarLoopProbe(expression, environment) {
		limit = 0
	}
	for iteration := 0; iteration < limit; iteration++ {
		f.probeDepth++
		conditionEnvironment := cloneBorrowEnvironment(header)
		_, conditionReachable := f.evaluateExpression(condition, conditionEnvironment)
		if !conditionReachable {
			f.probeDepth--
			break
		}
		// The condition's private map has no remaining readers. Transfer it to
		// the body instead of cloning the entire incoming binding catalog again.
		bodyEnvironment := conditionEnvironment
		f.loops = append(f.loops, borrowLoopFrame{})
		_, bodyReachable := f.evaluateExpression(bodyExpression, bodyEnvironment)
		frame := f.loops[len(f.loops)-1]
		f.loops = f.loops[:len(f.loops)-1]
		f.probeDepth--

		branches := []borrowEnvironment{entry}
		if bodyReachable {
			branches = append(branches, bodyEnvironment)
		}
		for _, edge := range frame.edges {
			if edge.kind == syntax.KindContinue {
				branches = append(branches, edge.environment)
			}
		}
		next := mergeBorrowEnvironments(entry, branches)
		if sameBorrowEnvironment(header, next) {
			header = next
			break
		}
		header = next
	}

	conditionEnvironment := cloneBorrowEnvironment(header)
	if _, reachable := f.evaluateExpression(condition, conditionEnvironment); !reachable {
		return borrowValueState{}, false
	}
	bodyEnvironment := conditionEnvironment
	f.loops = append(f.loops, borrowLoopFrame{})
	_, _ = f.evaluateExpression(bodyExpression, bodyEnvironment)
	frame := f.loops[len(f.loops)-1]
	f.loops = f.loops[:len(f.loops)-1]
	exits := []borrowEnvironment{header}
	for _, edge := range frame.edges {
		if edge.kind == syntax.KindBreak {
			exits = append(exits, edge.environment)
		}
	}
	// Complete the join before replacing the caller-owned entry map.
	replaceBorrowEnvironment(environment, mergeBorrowEnvironments(entry, exits))
	return borrowValueState{}, true
}

func (f *borrowFlowAnalyzer) captureLoopEdge(kind syntax.Kind, environment borrowEnvironment) {
	if len(f.loops) == 0 {
		return
	}
	index := len(f.loops) - 1
	f.loops[index].edges = append(f.loops[index].edges, borrowLoopEdge{
		kind: kind, environment: cloneBorrowEnvironment(environment),
	})
}

func (f *borrowFlowAnalyzer) probing() bool {
	return f.probeDepth > 0
}

func (f *borrowFlowAnalyzer) regionBorrowValue(expression *ast.Expression) borrowValueState {
	if !f.analyzer.isRegionAllocationCall(expression) {
		return borrowValueState{known: false}
	}
	receiver := expression.Children[0].Children[0]
	value := f.analyzer.resolved[receiver]
	allocation := span(f.module.file.Path, expression.Span)
	switch {
	case value != nil && value.kind == "parameter" && value.typ == hir.TypeRegion:
		return borrowValueState{known: true, origins: []flowOrigin{{
			name:        fmt.Sprintf("RegionParam(%d)", f.analyzer.parameterIndex[value]),
			declaration: span(value.source, value.declaration), allocation: &allocation,
		}}}
	case value != nil && value.kind == "region":
		return borrowValueState{known: true, origins: []flowOrigin{{
			name: "LocalRegion(" + value.name + ")", declaration: span(value.source, value.declaration), allocation: &allocation,
		}}}
	default:
		return borrowValueState{known: false}
	}
}

func (f *borrowFlowAnalyzer) materialize(value borrowValueState, binding *symbol) borrowValueState {
	value = cloneBorrowValue(value)
	f.ownerBindings.addValue(value, binding, f.loans)
	for _, pending := range value.pending {
		key := borrowLoanKey{
			subview: pending.subview,
			owner:   pending.owner, binding: binding, borrow: pending.borrow, kind: pending.kind,
			originName: pending.origin.name, originPlace: pending.origin.declaration,
		}
		loanID, found := f.loanByKey[key]
		if !found {
			loanID = len(f.loans)
			f.loanByKey[key] = loanID
			f.loans = append(f.loans, borrowLoanRecord{
				subview: pending.subview,
				owner:   pending.owner, binding: binding,
				fact: BorrowFact{Borrow: pending.borrow, Kind: pending.kind, Origin: pending.origin.name},
			})
		}
		value.loans = append(value.loans, loanID)
	}
	value.pending = nil
	value.loans = uniqueInts(value.loans)
	value.origins = compactOrigins(value.origins)
	return value
}

func (f *borrowFlowAnalyzer) markUse(value borrowValueState, use hir.Span) {
	for _, loanID := range value.loans {
		if loanID < 0 || loanID >= len(f.loans) {
			continue
		}
		last := f.loans[loanID].fact.LastUse
		if last == nil || use.EndByte > last.EndByte {
			copy := use
			f.loans[loanID].fact.LastUse = &copy
		}
	}
}

func (f *borrowFlowAnalyzer) checkOwnerAssignment(statement *ast.Statement, owner *symbol, environment borrowEnvironment) {
	if f.summarizing || f.probing() || statement == nil || owner == nil || statement.Target == nil {
		return
	}
	live := f.liveAfter[statement]
	f.checkHeldOwnerWrite(statement, owner)
	seen := make(map[int]struct{})
	f.visitLiveOwnerBindings(owner, live, environment, func(value borrowValueState, lastUse hir.Span) {
		for _, loanID := range value.loans {
			if loanID < 0 || loanID >= len(f.loans) || f.loans[loanID].owner != owner {
				continue
			}
			if _, duplicate := seen[loanID]; duplicate {
				continue
			}
			seen[loanID] = struct{}{}
			f.reportOwnerWrite(statement, f.loans[loanID].fact.Borrow, lastUse)
		}
	})
}

func (f *borrowFlowAnalyzer) checkCallOwnerMoves(statement *ast.Statement, expression *ast.Expression, environment borrowEnvironment) {
	if f.summarizing || f.probing() || statement == nil || expression == nil {
		return
	}
	if expression.Kind == ast.PrivateStoragePut && len(expression.Children) == 2 {
		value := expression.Children[1]
		f.checkOwnerMove(statement, movedResourceOwner(f.analyzer, value), value, environment)
	}
	if expression.Kind == syntax.KindCall && len(expression.Children) > 0 {
		callee := f.analyzer.callableForCall(expression)
		for index, argument := range f.analyzer.callArguments(expression) {
			movesResource := false
			if callee != nil && callee.function != nil && index < len(callee.function.Parameters) {
				parameter := &callee.function.Parameters[index]
				value := f.analyzer.parameter[parameter]
				movesResource = value != nil && f.analyzer.isResource(value.typ)
			} else if f.analyzer.methodCalls[expression] == nil && isBuiltinVariantPath(expression.Children[0].Text) {
				movesResource = f.analyzer.isResource(f.analyzer.expressionTypes[argument])
			}
			if movesResource {
				f.checkOwnerMove(statement, movedResourceOwner(f.analyzer, argument), argument, environment)
			}
			f.checkCallOwnerMoves(statement, argument, environment)
		}
		return
	}
	if expression.Block != nil {
		return
	}
	for _, child := range expression.Children {
		f.checkCallOwnerMoves(statement, child, environment)
	}
}

func (f *borrowFlowAnalyzer) checkDirectOwnerMove(statement *ast.Statement, expression *ast.Expression, environment borrowEnvironment) {
	if f.summarizing || f.probing() {
		return
	}
	f.checkOwnerMove(statement, movedResourceOwner(f.analyzer, expression), expression, environment)
}

func movedResourceOwner(analyzer *analyzer, expression *ast.Expression) *symbol {
	for expression != nil && expression.Kind == syntax.KindGroup && len(expression.Children) == 1 {
		expression = expression.Children[0]
	}
	if analyzer == nil || expression == nil || expression.Kind != syntax.KindPath {
		return nil
	}
	owner := analyzer.resolved[expression]
	if owner == nil || !analyzer.isResource(owner.typ) {
		return nil
	}
	return owner
}

func (f *borrowFlowAnalyzer) checkOwnerMove(statement *ast.Statement, owner *symbol, expression *ast.Expression, environment borrowEnvironment) {
	if owner == nil || expression == nil {
		return
	}
	live := f.liveAfter[statement]
	seen := make(map[hir.Span]bool)
	report := func(loan, lastUse hir.Span) {
		if seen[loan] {
			return
		}
		seen[loan] = true
		f.analyzer.addDiagnostic("E2105", span(f.module.file.Path, expression.Span),
			RelatedSpan{Role: "owner", Span: span(owner.source, owner.declaration)},
			RelatedSpan{Role: "loan", Span: loan},
			RelatedSpan{Role: "last-use", Span: lastUse},
		)
	}
	check := func(value borrowValueState, lastUse hir.Span) {
		for _, loanID := range value.loans {
			if loanID < 0 || loanID >= len(f.loans) || f.loans[loanID].owner != owner {
				continue
			}
			report(f.loans[loanID].fact.Borrow, lastUse)
		}
		for _, pending := range value.pending {
			if pending.owner == owner {
				report(pending.borrow, lastUse)
			}
		}
	}
	f.visitLiveOwnerBindings(owner, live, environment, check)
	// Loop-held and call-bounded loans survive paths with no later lexical use,
	// such as consuming the owner just before return or error propagation.
	for _, held := range f.callBorrows {
		check(held, span(f.module.file.Path, expression.Span))
	}
}

func (f *borrowFlowAnalyzer) checkReturn(expression *ast.Expression, value borrowValueState) {
	if expression == nil {
		return
	}
	returnType := f.analyzer.functions[f.function].typ
	if !containsSafeBorrow(returnType) {
		return
	}
	if f.probing() {
		return
	}
	if f.summarizing {
		f.recordSummaryReturn(value)
		return
	}
	returnSpan := span(f.module.file.Path, expression.Span)
	candidates := compactOrigins(value.origins)
	_, _, directBorrow := hir.BorrowElement(returnType)
	if !value.known || (directBorrow && len(candidates) == 0) {
		f.analyzer.addUnsupported(f.module.file.Path, expression.Span, "safe-borrow return with unknown origin")
		return
	}
	if len(candidates) == 0 {
		return
	}
	if len(candidates) > 1 {
		related := make([]RelatedSpan, 0, len(candidates))
		for _, candidate := range candidates {
			related = append(related, RelatedSpan{Role: "candidate-origin", Span: candidate.declaration})
		}
		f.analyzer.addDiagnostic("E2103", returnSpan, related...)
		return
	}
	origin := candidates[0]
	if strings.HasPrefix(origin.name, "Local(") {
		f.analyzer.addDiagnostic("E2102", returnSpan, RelatedSpan{Role: "origin", Span: origin.declaration})
		return
	}
	if strings.HasPrefix(origin.name, "LocalRegion(") {
		var related []RelatedSpan
		if origin.allocation != nil {
			related = append(related, RelatedSpan{Role: "allocation", Span: *origin.allocation})
		}
		f.analyzer.addDiagnostic("E3101", returnSpan, related...)
		return
	}

	marked := false
	for _, loanID := range value.loans {
		if loanID < 0 || loanID >= len(f.loans) {
			continue
		}
		copy := returnSpan
		f.loans[loanID].fact.LastUse = &copy
		f.loans[loanID].fact.Escapes = true
		marked = true
	}
	for _, pending := range value.pending {
		copy := returnSpan
		f.loans = append(f.loans, borrowLoanRecord{owner: pending.owner, fact: BorrowFact{
			Borrow: pending.borrow, Kind: pending.kind, Origin: pending.origin.name, LastUse: &copy, Escapes: true,
		}})
		marked = true
	}
	if !marked {
		kind := "shared"
		if _, mutable, _ := safeBorrowLeaf(returnType); mutable {
			kind = "mutable"
		}
		copy := returnSpan
		f.loans = append(f.loans, borrowLoanRecord{fact: BorrowFact{
			Borrow: returnSpan, Kind: kind, Origin: origin.name, LastUse: &copy, Escapes: true,
		}})
	}
}

func (f *borrowFlowAnalyzer) recordSummaryReturn(value borrowValueState) {
	f.returnSeen = true
	for _, id := range value.loans {
		if id >= 0 && id < len(f.loans) && f.loans[id].subview {
			f.returnSubview = true
		}
	}
	for _, pending := range value.pending {
		f.returnSubview = f.returnSubview || pending.subview
	}
	if !value.known {
		f.returnKnown = false
		return
	}
	if len(value.origins) == 0 {
		if _, _, directBorrow := hir.BorrowElement(f.analyzer.functions[f.function].typ); directBorrow {
			f.returnKnown = false
		}
		return
	}
	for _, origin := range compactOrigins(value.origins) {
		source, valid := borrowReturnSourceFromOrigin(origin)
		if !valid {
			f.returnKnown = false
			continue
		}
		f.returnSources = append(f.returnSources, source)
	}
}

func borrowReturnSourceFromOrigin(origin flowOrigin) (borrowReturnSource, bool) {
	switch origin.name {
	case "Static":
		return borrowReturnSource{kind: borrowReturnStatic, parameter: -1, origin: origin}, true
	}
	if parameter, ok := indexedBorrowOrigin(origin.name, "Param("); ok {
		return borrowReturnSource{kind: borrowReturnParameter, parameter: parameter, origin: origin}, true
	}
	if parameter, ok := indexedBorrowOrigin(origin.name, "RegionParam("); ok {
		return borrowReturnSource{kind: borrowReturnRegionParameter, parameter: parameter, origin: origin}, true
	}
	return borrowReturnSource{kind: borrowReturnInvalid, parameter: -1, origin: origin}, false
}

func indexedBorrowOrigin(value, prefix string) (int, bool) {
	if !strings.HasPrefix(value, prefix) || !strings.HasSuffix(value, ")") {
		return 0, false
	}
	index, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(value, prefix), ")"))
	return index, err == nil && index >= 0
}

func compactBorrowReturnSources(values []borrowReturnSource) []borrowReturnSource {
	values = slices.Clone(values)
	slices.SortFunc(values, compareBorrowReturnSource)
	return slices.CompactFunc(values, func(left, right borrowReturnSource) bool {
		return compareBorrowReturnSource(left, right) == 0
	})
}

func compareBorrowReturnSource(left, right borrowReturnSource) int {
	if left.kind < right.kind {
		return -1
	}
	if left.kind > right.kind {
		return 1
	}
	if left.parameter < right.parameter {
		return -1
	}
	if left.parameter > right.parameter {
		return 1
	}
	if value := strings.Compare(left.origin.name, right.origin.name); value != 0 {
		return value
	}
	return compareSpan(left.origin.declaration, right.origin.declaration)
}

func sameBorrowReturnSummary(left, right borrowReturnSummary) bool {
	return left.subview == right.subview && left.known == right.known && slices.EqualFunc(left.sources, right.sources, func(left, right borrowReturnSource) bool {
		return compareBorrowReturnSource(left, right) == 0
	})
}

func (f *borrowFlowAnalyzer) expressionReturnsBorrow(expression *ast.Expression) bool {
	if expression == nil {
		return false
	}
	return containsSafeBorrow(f.analyzer.expressionTypes[expression])
}

func isSafeBorrowSymbol(value *symbol) bool {
	if value == nil {
		return false
	}
	return containsSafeBorrow(value.typ)
}

func cloneBorrowValue(value borrowValueState) borrowValueState {
	value.origins = slices.Clone(value.origins)
	value.loans = slices.Clone(value.loans)
	value.pending = slices.Clone(value.pending)
	return value
}

func cloneBorrowEnvironment(value borrowEnvironment) borrowEnvironment {
	result := make(borrowEnvironment, len(value))
	for symbol, state := range value {
		result[symbol] = state
	}
	return result
}

func replaceBorrowEnvironment(target, source borrowEnvironment) {
	clear(target)
	for symbol, state := range source {
		target[symbol] = state
	}
}

func sameBorrowEnvironment(left, right borrowEnvironment) bool {
	if len(left) != len(right) {
		return false
	}
	for value, state := range left {
		other, found := right[value]
		if !found || !sameBorrowValue(state, other) {
			return false
		}
	}
	return true
}

func sameBorrowValue(left, right borrowValueState) bool {
	return left.known == right.known &&
		slices.EqualFunc(left.origins, right.origins, sameFlowOrigin) &&
		slices.Equal(left.loans, right.loans) &&
		slices.EqualFunc(left.pending, right.pending, func(left, right pendingBorrowLoan) bool {
			return left.subview == right.subview && left.owner == right.owner && compareSpan(left.borrow, right.borrow) == 0 &&
				left.kind == right.kind && sameFlowOrigin(left.origin, right.origin)
		})
}

func mergeBorrowEnvironments(base borrowEnvironment, branches []borrowEnvironment) borrowEnvironment {
	result := make(borrowEnvironment)
	for symbol := range base {
		values := make([]borrowValueState, 0, len(branches))
		for _, branch := range branches {
			if value, found := branch[symbol]; found {
				values = append(values, value)
			} else {
				values = append(values, borrowValueState{known: false})
			}
		}
		result[symbol] = mergeBorrowValues(values)
	}
	return result
}

func mergeBorrowValues(values []borrowValueState) borrowValueState {
	if len(values) == 0 {
		return borrowValueState{known: false}
	}
	if result, ok := cloneUnchangedBorrowJoin(values); ok {
		return result
	}
	result := borrowValueState{known: true}
	for _, value := range values {
		result.known = result.known && value.known
		result.origins = append(result.origins, value.origins...)
		result.loans = append(result.loans, value.loans...)
		result.pending = append(result.pending, value.pending...)
	}
	result.origins = compactOrigins(result.origins)
	result.loans = uniqueInts(result.loans)
	slices.SortFunc(result.pending, func(left, right pendingBorrowLoan) int {
		if value := compareSpan(left.borrow, right.borrow); value != 0 {
			return value
		}
		return strings.Compare(left.origin.name, right.origin.name)
	})
	result.pending = slices.CompactFunc(result.pending, func(left, right pendingBorrowLoan) bool {
		return left.subview == right.subview && left.owner == right.owner && compareSpan(left.borrow, right.borrow) == 0 && left.kind == right.kind && sameFlowOrigin(left.origin, right.origin)
	})
	return result
}

func uniqueInts(values []int) []int {
	slices.Sort(values)
	return slices.Compact(values)
}

func cloneBorrowLive(value borrowLiveMap) borrowLiveMap {
	// Empty snapshots are read-only until a live borrow is added. Keep them nil
	// so scalar expressions and statement snapshots do not each allocate a map.
	if len(value) == 0 {
		return nil
	}
	result := make(borrowLiveMap, len(value))
	for symbol, use := range value {
		result[symbol] = use
	}
	return result
}

func mergeBorrowLive(values ...borrowLiveMap) borrowLiveMap {
	result := make(borrowLiveMap)
	for _, value := range values {
		for symbol, use := range value {
			if previous, found := result[symbol]; !found || use.EndByte > previous.EndByte {
				result[symbol] = use
			}
		}
	}
	return result
}

func sameBorrowLive(left, right borrowLiveMap) bool {
	if len(left) != len(right) {
		return false
	}
	for symbol, use := range left {
		other, found := right[symbol]
		if !found || compareSpan(use, other) != 0 {
			return false
		}
	}
	return true
}

func (f *borrowFlowAnalyzer) liveBlock(block *ast.Block, liveOut borrowLiveMap, context borrowLiveContext) borrowLiveMap {
	if f.analyzer.canceled() {
		return liveOut
	}
	live := liveOut
	if block == nil {
		return live
	}
	if !f.consumeBorrowWork(block.Span, 1+len(liveOut)) {
		return liveOut
	}
	if block.Tail != nil {
		live = f.liveExpression(block.Tail, live, context)
	}
	for index := len(block.Statements) - 1; index >= 0; index-- {
		if f.analyzer.borrowWorkExhausted(f.function) || f.analyzer.canceled() {
			return live
		}
		statement := &block.Statements[index]
		f.liveAfter[statement] = live
		switch {
		case statement.Binding != nil:
			if binding := f.analyzer.bindingSymbols[statement.Binding]; isSafeBorrowSymbol(binding) {
				live = f.withoutBorrowLive(statement.Span, live, binding)
			}
			live = f.liveExpression(statement.Binding.Expression, live, context)
		case statement.Kind == syntax.KindReturn:
			live = f.liveExpression(statement.Expression, make(borrowLiveMap), context)
		case statement.Kind == syntax.KindBreak:
			live = context.breakLive
		case statement.Kind == syntax.KindContinue:
			live = context.continueLive
		case statement.Kind == syntax.KindAssignment:
			if target := f.analyzer.resolved[statement.Target]; isSafeBorrowSymbol(target) {
				live = f.withoutBorrowLive(statement.Span, live, target)
			}
			live = f.liveExpression(statement.Expression, live, context)
			if indexedAssignmentTarget(statement.Target) || derefAssignmentTarget(statement.Target) || statement.Target != nil && statement.Target.Kind == syntax.KindFieldExpr {
				live = f.liveExpression(statement.Target, live, context)
			}
		case statement.Kind == syntax.KindFor:
			live = f.liveFor(statement.For, live, context)
		default:
			live = f.liveExpression(statement.Expression, live, context)
		}
	}
	return live
}

func (f *borrowFlowAnalyzer) liveFor(loop *ast.ForLoop, liveOut borrowLiveMap, context borrowLiveContext) borrowLiveMap {
	if loop == nil {
		return liveOut
	}
	live := f.liveWhile(forAsWhile(loop), liveOut, context)
	if initializer := loop.Initializer; initializer != nil {
		if initializer.Binding != nil {
			if binding := f.analyzer.bindingSymbols[initializer.Binding]; isSafeBorrowSymbol(binding) {
				live = f.withoutBorrowLive(initializer.Span, live, binding)
			}
			live = f.liveExpression(initializer.Binding.Expression, live, context)
		} else {
			live = f.liveExpression(initializer.Expression, live, context)
		}
	}
	return live
}

func indexedAssignmentTarget(expression *ast.Expression) bool {
	return expression != nil && expression.Kind == syntax.KindIndex
}

func indexedArrayOwner(analyzer *analyzer, target *ast.Expression) *symbol {
	if analyzer == nil || !indexedAssignmentTarget(target) || len(target.Children) != 2 {
		return nil
	}
	receiver := assignmentRootPath(target.Children[0])
	if receiver == nil {
		return nil
	}
	owner := analyzer.resolved[receiver]
	if owner == nil {
		return nil
	}
	if _, _, fixedArray := hir.FixedArrayParts(owner.typ); !fixedArray {
		return nil
	}
	return owner
}

func (f *borrowFlowAnalyzer) liveExpression(expression *ast.Expression, liveOut borrowLiveMap, context borrowLiveContext) borrowLiveMap {
	if expression == nil {
		return liveOut
	}
	if !f.consumeBorrowWork(expression.Span, 1) {
		return liveOut
	}
	if f.liveAfterExpression != nil && (f.analyzer.rawAccesses[expression].owner != nil || isBorrowExpression(expression) || expression.Kind == syntax.KindPath || expression.Kind == ast.PrivateSharedReborrow) {
		f.liveAfterExpression[expression] = liveOut
	}
	switch expression.Kind {
	case syntax.KindPath:
		live := liveOut
		value := f.analyzer.resolved[expression]
		if isSafeBorrowSymbol(value) {
			use := span(f.module.file.Path, expression.Span)
			if previous, found := live[value]; !found || use.EndByte > previous.EndByte {
				var ok bool
				live, ok = f.cloneBorrowLive(expression.Span, live)
				if !ok {
					return liveOut
				}
				if live == nil {
					live = make(borrowLiveMap)
				}
				live[value] = use
			}
		}
		return live
	case syntax.KindBlock:
		return f.liveBlock(expression.Block, liveOut, context)
	case syntax.KindIf:
		if len(expression.Children) < 2 {
			return f.liveChildren(expression.Children, liveOut, context)
		}
		var branchLive []borrowLiveMap
		for _, branch := range expression.Children[1:] {
			branchLive = append(branchLive, f.liveExpression(branch, liveOut, context))
		}
		if len(expression.Children) == 2 {
			branchLive = append(branchLive, liveOut)
		}
		return f.liveExpression(expression.Children[0], f.mergeBorrowLive(expression.Span, branchLive...), context)
	case syntax.KindSwitch:
		if len(expression.Children) < 2 {
			return f.liveChildren(expression.Children, liveOut, context)
		}
		var branchLive []borrowLiveMap
		for _, arm := range expression.Children[1:] {
			if arm != nil && len(arm.Children) > 1 {
				live := f.liveExpression(arm.Children[len(arm.Children)-1], liveOut, context)
				pattern := arm.Children[0]
				if pattern != nil {
					for _, bindingExpression := range pattern.Children[1:] {
						if binding := f.analyzer.resolved[bindingExpression]; isSafeBorrowSymbol(binding) {
							live = f.withoutBorrowLive(bindingExpression.Span, live, binding)
						}
					}
				}
				branchLive = append(branchLive, live)
			}
		}
		return f.liveExpression(expression.Children[0], f.mergeBorrowLive(expression.Span, branchLive...), context)
	case syntax.KindWhile:
		return f.liveWhile(expression, liveOut, context)
	default:
		live := f.liveChildren(expression.Children, liveOut, context)
		if expression.Block != nil {
			live = f.liveBlock(expression.Block, live, context)
		}
		return live
	}
}

func (f *borrowFlowAnalyzer) liveChildren(children []*ast.Expression, liveOut borrowLiveMap, context borrowLiveContext) borrowLiveMap {
	live := liveOut
	for index := len(children) - 1; index >= 0; index-- {
		live = f.liveExpression(children[index], live, context)
	}
	return live
}

func (f *borrowFlowAnalyzer) liveWhile(expression *ast.Expression, liveOut borrowLiveMap, outer borrowLiveContext) borrowLiveMap {
	if len(expression.Children) != 2 {
		return f.liveChildren(expression.Children, liveOut, outer)
	}
	header := liveOut
	// Each iteration can only add or advance a fact to one of the function's
	// finitely many typed source expressions. This bound follows that lattice
	// instead of using a magic retry count.
	limit := len(f.analyzer.expressionTypes) + 1
	for iteration := 0; iteration < limit; iteration++ {
		loopContext := borrowLiveContext{breakLive: liveOut, continueLive: header}
		body := f.liveExpression(expression.Children[1], header, loopContext)
		conditionOut := f.mergeBorrowLive(expression.Span, liveOut, body)
		next := f.liveExpression(expression.Children[0], conditionOut, outer)
		if sameBorrowLive(header, next) {
			return next
		}
		header = f.mergeBorrowLive(expression.Span, header, next)
	}
	return header
}
