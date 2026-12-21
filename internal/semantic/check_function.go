package semantic

import (
	"github.com/0disoft/fairyc/internal/hardware"
	"github.com/0disoft/fairyc/internal/hir"
	"slices"
)

func (c *typeChecker) checkFunction() hir.Function {
	functionSymbol := c.analyzer.functions[c.function]
	inlineRequested := false
	cpu := ""
	for _, attribute := range c.function.Attributes {
		if attribute.Name == "returns_borrow" || attribute.Name == "depends_on" || attribute.Name == "depends_on_path" || attribute.Name == "closes" {
			continue
		}
		if attribute.Name == "cpu" && c.module.file.Module.V2 {
			if cpu != "" || c.function.Unsafe || c.function.Owner != "" || c.function.Public || c.function.Name == "main" || len(c.function.Attributes) != 1 || len(c.function.TypeParameters) != 0 || len(attribute.Arguments) != 1 || !hardware.Specializable(attribute.Arguments[0].Raw) {
				c.analyzer.addUnsupported(c.module.file.Path, attribute.Span, "@cpu requires one private, non-generic implementation with a supported CPU feature")
			}
			if len(attribute.Arguments) == 1 {
				cpu = attribute.Arguments[0].Raw
			}
			continue
		}
		if attribute.Name == "inline" {
			if inlineRequested || len(attribute.Arguments) != 0 || len(c.function.TypeParameters) != 0 {
				c.analyzer.addUnsupported(c.module.file.Path, attribute.Span, "@inline must occur once without arguments on a nongeneric function")
			}
			inlineRequested = true
			continue
		}
		if attribute.Name == testAttribute && c.module.file.Test {
			continue
		}
		if attribute.Name == effectsAttribute || attribute.Name == mustUseAttribute || attribute.Name == constEvalAttribute {
			continue
		}
		c.analyzer.addUnsupported(c.module.file.Path, attribute.Span, "function attribute @"+attribute.Name)
	}
	execution := ""
	if c.module.file.ExecutionContracts {
		execution = "private"
		if c.function.Public || c.analyzer.dropOwners[c.function] != nil {
			execution = "public"
		}
		if entries := c.module.file.Entries; entries != nil {
			if profile := (*entries)[c.module.file.Module.Path+"::"+c.function.Name]; profile != "" {
				execution = profile
			}
		}
	}
	resultType := hir.TypeVoid
	if c.analyzer.dropOwners[c.function] == nil {
		resultType = c.canonicalType(c.function.ResultType)
	}
	c.resultType = resultType
	c.checkClosureMonomorphic(resultType, c.function.ResultType.Span)
	functionSymbol.typ = resultType
	if resultType == hir.TypeRegion {
		c.analyzer.addDiagnostic("E3103", span(c.module.file.Path, c.function.ResultType.Span))
	}
	if _, _, borrowLeaves := safeBorrowLeaf(resultType); borrowLeaves > 1 {
		c.analyzer.addUnsupported(c.module.file.Path, c.function.ResultType.Span, "function result with more than one safe-borrow leaf")
	}
	functionSymbol.mustUse = c.analyzer.finalizeMustUse(c.module.file.Path, c.function.ResultType.Span, functionSymbol, resultType)
	if errorSpan, ok := resultFailureSpan(c.function.ResultType); ok {
		functionSymbol.resultError = errorSpan
	}
	result := hir.Function{CPU: cpu, Execution: execution,
		Symbol:            functionSymbol.id,
		Name:              functionSymbol.name,
		Public:            c.function.Public,
		Unsafe:            c.function.Unsafe,
		Span:              span(c.module.file.Path, c.function.Span),
		DocumentationSpan: optionalSpan(c.module.file.Path, c.function.DocumentationSpan),
		Effects:           slices.Clone(functionSymbol.effects),
		MustUse:           functionSymbol.mustUse,
		ResultType:        resultType,
	}
	c.checkClosureTarget(&result)
	if c.function.Owner != "" {
		if owner := c.analyzer.ownerSymbol(c.module, c.function.Owner); owner != nil {
			result.OwnerType = owner.typ
			result.Receiver = c.checkOwnerReceiver(owner)
		}
	}
	c.hir = &result
	for index := range c.function.Parameters {
		parameter := &c.function.Parameters[index]
		symbol := c.analyzer.parameter[parameter]
		if symbol == nil {
			continue
		}
		symbol.typ = c.canonicalType(parameter.Type)
		c.checkClosureMonomorphic(symbol.typ, parameter.Span)
		if parameter.Mutable && c.analyzer.closureBearing(symbol.typ) {
			c.analyzer.addUnsupported(c.module.file.Path, parameter.Span, "mutable closure-bearing parameter")
		}
		if errorSpan, ok := resultFailureSpan(parameter.Type); ok {
			symbol.resultError = errorSpan
		}
		parameterSpan := span(c.module.file.Path, parameter.NameSpan)
		result.Parameters = append(result.Parameters, hir.Parameter{
			Symbol:  symbol.id,
			Name:    parameter.Name,
			Type:    symbol.typ,
			Mutable: parameter.Mutable,
			Span:    parameterSpan,
		})
		c.addType(parameterSpan, symbol.typ)
	}
	c.dependentResult(&result, functionSymbol)
	if c.function.Body == nil {
		c.analyzer.addUnsupported(c.module.file.Path, c.function.Span, "function without a body")
		return result
	}
	if c.function.Unsafe {
		c.unsafeScopes = append(c.unsafeScopes, span(c.module.file.Path, c.function.Span))
	}
	body, bodyType, _ := c.checkBlock(c.function.Body, resultType)
	if c.function.Unsafe {
		c.unsafeScopes = c.unsafeScopes[:len(c.unsafeScopes)-1]
	}
	result.Body = body
	if c.function.Body.Tail != nil {
		c.requireType(
			"E1009",
			span(c.module.file.Path, c.function.Body.Tail.Span),
			bodyType,
			resultType,
			span(c.module.file.Path, c.function.ResultType.Span),
		)
	} else if resultType != hir.TypeVoid && !blockAlwaysTerminates(c.function.Body) {
		c.analyzer.addUnsupported(c.module.file.Path, c.function.Body.Span, "non-void function without a checked return value")
	}
	if inlineRequested && len(c.function.TypeParameters) == 0 {
		// Finalize identities only after all same-module bodies are typed, so
		// forward calls and whole-graph admission use the same resolved symbols.
		result.InlineBody = "pending"
	}
	return result
}
