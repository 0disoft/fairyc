package languageserver

import (
	"strings"

	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/semantic"
)

// Keep the editor's source-addressed facts separate from compiler-owned HIR.
// A separately checked module can reuse these facts without merging disposable
// HIR symbol IDs from different compiler requests.
type editorSemanticFacts struct {
	verified                  bool
	RequiresGenericProvenance bool
	Resolutions               []semantic.Resolution
	SelectorResolutions       []semantic.Resolution
	ffiPaths                  []semantic.FFIPath
	ownership                 []semantic.OwnershipUse
	Types                     []semantic.TypeFact
	Diagnostics               []semantic.Diagnostic
	Unsupported               []semantic.Unsupported
	members                   []editorMember
}

type editorMember struct {
	source       sourceKey
	module       string
	owner        hir.Type
	name, detail string
	kind         int
	localOnly    bool
}

func projectEditorFacts(compiled compiler.Result) editorSemanticFacts {
	result := compiled.Semantic
	facts := editorSemanticFacts{
		verified:                  compiled.Verified,
		RequiresGenericProvenance: result.RequiresGenericProvenance,
		Resolutions:               result.Resolutions, SelectorResolutions: result.SelectorResolutions,
		ffiPaths: result.FFIPaths, ownership: result.OwnershipUses, Types: result.Types, Diagnostics: result.Diagnostics, Unsupported: result.Unsupported,
	}
	for _, module := range result.HIR.Modules {
		source := sourceKey{module.Package, module.SourcePath}
		for _, structure := range module.Structs {
			for _, field := range structure.Fields {
				facts.members = append(facts.members, editorMember{source, module.Path, structure.Type, field.Name, "field", 5, false})
			}
		}
		for _, resource := range module.Resources {
			for _, field := range resource.Fields {
				facts.members = append(facts.members, editorMember{source, module.Path, resource.Type, field.Name, "field", 5, true})
			}
		}
		for _, fn := range module.Functions {
			if fn.Receiver == "" || fn.Receiver == "invalid" {
				continue
			}
			if _, name, qualified := strings.Cut(fn.Name, "::"); qualified {
				facts.members = append(facts.members, editorMember{source, module.Path, fn.OwnerType, name, "method", 2, !fn.Public})
			}
		}
	}
	return facts
}
