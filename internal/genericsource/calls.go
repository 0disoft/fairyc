package genericsource

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/genericplan"
	"github.com/0disoft/fairyc/internal/syntax"
)

func pointerSelectorName(name string) bool {
	switch name {
	case "volatile_read", "volatile_write", "ptr_cast", "ptr_from_addr", "read_unaligned", "write_unaligned", "byte_swap":
		return true
	}
	return false
}

// User templates retain normal specialization even when named like intrinsics.
func (x *expander) addressSelector(e *ast.Expression) bool {
	if e.Kind != syntax.KindSpecialize || len(e.Children) != 1 || e.Children[0] == nil || e.Children[0].Kind != syntax.KindPath || !pointerSelectorName(e.Children[0].Text) {
		return false
	}
	_, found := x.lookup(e.Children[0].Text)
	return !found
}

func (x *expander) registerFunctionCall(e *ast.Expression, parameters []string, declaration *genericplan.Declaration, dependencies *sourceDependencies, requests *[]genericplan.Request) error {
	if e.Kind != syntax.KindSpecialize || x.addressSelector(e) {
		return nil
	}
	if len(e.Children) == 1 && x.storageSelector(e.Children[0].Text) != "" {
		if (x.storageSelector(e.Children[0].Text) == "borrow" || x.storageSelector(e.Children[0].Text) == "borrow-mut") && len(e.TypeArguments) == 1 && isStorageViewType(&e.TypeArguments[0]) {
			return nil
		}
		if len(e.TypeArguments) != 1 || e.TypeArguments[0].Kind != ast.TypeKindNamed || len(e.TypeArguments[0].Arguments) != 0 {
			return fmt.Errorf("private storage query requires one direct type argument")
		}
		name := e.TypeArguments[0].Path
		if _, found := x.concreteType(name); !found && !slices.Contains(parameters, name) {
			return fmt.Errorf("unknown storage query type %q", name)
		}
		return nil
	}
	target, err := x.target(e)
	if err != nil {
		return err
	}
	if len(e.TypeArguments) != len(target.module.templates[target.name].TypeParameters) {
		return &genericplan.Error{Code: genericplan.CodeTypeArgumentArity, Message: "generic type argument count does not match the declaration"}
	}
	dependency := genericplan.Dependency{Declaration: target.id()}
	request := genericplan.Request{Declaration: target.id()}
	for _, argument := range e.TypeArguments {
		if argument.Kind != ast.TypeKindNamed || len(argument.Arguments) != 0 {
			return fmt.Errorf("generic argument must be a scalar or direct type parameter")
		}
		if slices.Contains(parameters, argument.Path) {
			dependency.Arguments = append(dependency.Arguments, genericplan.ParameterType(argument.Path))
		} else {
			typeID, found := x.concreteType(argument.Path)
			if !found {
				return fmt.Errorf("unsupported concrete generic type %q", argument.Path)
			}
			dependency.Arguments = append(dependency.Arguments, genericplan.ConcreteType(typeID))
			request.Arguments = append(request.Arguments, typeID)
		}
	}
	if len(parameters) != 0 {
		return dependencies.add(declaration, dependency)
	} else {
		*requests = append(*requests, request)
		if x.requests == nil {
			x.requests = map[string]diagnostic.Span{}
		}
		key := requestKey(request.Declaration, request.Arguments)
		if previous, found := x.requests[key]; !found || e.Span.StartByte < previous.StartByte {
			x.requests[key] = e.Span
		}
	}
	return nil
}

func (x *expander) rewriteSpecialization(e *ast.Expression, names map[string]string) error {
	if x.allowStorage || x.allowStorageTransfers {
		if handled, err := x.rewriteStorageQuery(e); handled || err != nil {
			return err
		}
	}
	if e.Kind == syntax.KindRecord && len(e.TypeArguments) != 0 {
		return x.rewriteAggregateRecord(e, names)
	}
	if e.Kind != syntax.KindSpecialize || x.addressSelector(e) {
		return nil
	}
	target, err := x.target(e)
	if err != nil {
		return err
	}
	arguments := make([]genericplan.TypeID, len(e.TypeArguments))
	for i, argument := range e.TypeArguments {
		var found bool
		arguments[i], found = x.concreteReference(argument)
		if !found {
			return fmt.Errorf("unregistered concrete generic type %q", argument.Path)
		}
	}
	generated, ok := names[requestKey(target.id(), arguments)]
	if !ok {
		return fmt.Errorf("specialization missing from verified plan")
	}
	*e = ast.Expression{Kind: syntax.KindPath, Span: e.Span, Text: target.prefix + generated}
	return nil
}
