package interfacereview

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
)

// Compare declarations, including unused templates. Concrete instantiation
// requests are client choices and must never appear as public API changes.
type templateContract struct{ signature, origin string }

func projectTemplate(fn ast.Function) (templateContract, error) {
	var result templateContract
	binders := map[string]string{}
	for i, name := range fn.TypeParameters {
		binders[name] = "$" + strconv.Itoa(i)
	}
	var typ func(ast.TypeReference) string
	typ = func(t ast.TypeReference) string {
		mut := ""
		if t.Mutable {
			mut = "mut "
		}
		switch t.Kind {
		case ast.TypeKindNamed:
			name := t.Path
			if b, ok := binders[name]; ok {
				name = b
			}
			if len(t.Arguments) > 0 {
				args := make([]string, len(t.Arguments))
				for i, a := range t.Arguments {
					args[i] = typ(a)
				}
				name += "<" + strings.Join(args, ",") + ">"
			}
			return name
		case ast.TypeKindGrouped:
			return typ(*t.Element)
		case ast.TypeKindReference:
			return "ref " + mut + typ(*t.Element)
		case ast.TypeKindRawPointer:
			return "ptr " + mut + typ(*t.Element)
		case ast.TypeKindSlice:
			return "[]" + typ(*t.Element)
		case ast.TypeKindArray:
			return "[" + t.Length.Text + "]" + typ(*t.Element)
		case ast.TypeKindForeignFunction, ast.TypeKindClosureFunction:
			params := make([]string, len(t.Parameters))
			for i, p := range t.Parameters {
				params[i] = typ(p)
			}
			return string(t.Kind) + t.ABI + "(" + strings.Join(params, ",") + ")->" + typ(*t.Result)
		}
		return t.Text
	}
	params := make([]string, len(fn.Parameters))
	slots := map[string]string{}
	for i, p := range fn.Parameters {
		params[i] = typ(p.Type)
		if p.Mutable {
			params[i] = "var " + params[i]
		}
		slots[p.Name] = fmt.Sprintf("Param(%d)", i)
	}
	result.signature = fmt.Sprintf("<%d>(%s)->%s", len(binders), strings.Join(params, ","), typ(fn.ResultType))
	if fn.Unsafe {
		result.signature = "unsafe " + result.signature
	}
	for _, attr := range fn.Attributes {
		if attr.Name != "returns_borrow" {
			continue
		}
		if result.origin != "" || len(attr.Arguments) == 0 {
			return result, fmt.Errorf("invalid @returns_borrow")
		}
		var parts []string
		for _, arg := range attr.Arguments {
			name := slots[arg.Raw]
			if arg.Raw == "Static" {
				name = "Static"
			}
			if name == "" {
				return result, fmt.Errorf("unknown @returns_borrow parameter")
			}
			parts = append(parts, name)
		}
		result.origin = strings.Join(parts, "|")
	}
	return result, nil
}
