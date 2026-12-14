package sdkstdlib

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/source"
)

func TestNameFirstSources(t *testing.T) {
	b, err := findBundle(NameFirstVersion)
	if err != nil {
		t.Fatal(err)
	}
	files, err := b.sourceFiles(AllOptionalModules)
	if err != nil || len(files) != 10 {
		t.Fatal(err, len(files))
	}
	for _, f := range files {
		a, e := frontend.AnalyzeSyntax(source.NewFile(f.Path, f.Bytes), source.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		if a.AST == nil || !a.AST.V2 {
			for _, d := range a.Tree.Diagnostics[:min(3, len(a.Tree.Diagnostics))] {
				t.Errorf("%s:%d %v", f.Path, strings.Count(string(f.Bytes[:d.Span.StartByte]), "\n")+1, d)
			}
			t.Errorf("invalid %s", f.Path)
		}
	}
}

// Compare structural declarations, including unsafe, effects, borrow origins,
// variant payloads, cleanup ownership and raw C contracts, independent of spelling.
func TestNameFirstContracts(t *testing.T) {
	load := func(version string) map[string]string {
		sdk, err := LoadWithModules(version, AllOptionalModules)
		if err != nil {
			t.Fatal(err)
		}
		contracts := map[string]string{}
		for _, file := range sdk.Sources {
			m := file.Module
			for _, group := range []any{m.Functions, m.Resources, m.Structs, m.Enums, m.ForeignFunctions, m.Constants} {
				items := reflect.ValueOf(group)
				for i := 0; i < items.Len(); i++ {
					item := items.Index(i)
					if _, foreign := group.([]ast.ForeignFunction); !foreign && !item.FieldByName("Public").Bool() {
						continue
					}
					key := file.Path + "/" + item.Type().Name() + "/" + item.FieldByName("Name").String()
					data, err := json.Marshal(item.Interface())
					if err != nil {
						t.Fatal(err)
					}
					var fields map[string]any
					if err := json.Unmarshal(data, &fields); err != nil {
						t.Fatal(err)
					}
					delete(fields, "Body")
					if fields["Cleanup"] != nil {
						fields["Cleanup"] = true
					}
					stripLocations(fields)
					data, err = json.Marshal(fields)
					if err != nil {
						t.Fatal(err)
					}
					contracts[key] = string(data)
				}
			}
		}
		return contracts
	}
	baseline := load(Version)
	for _, v := range []string{PreviousNameFirstVersion, NameFirstVersion} {
		current := load(v)
		if len(current) != len(baseline) {
			t.Fatal(len(current), len(baseline))
		}
		for k, want := range baseline {
			if current[k] != want {
				t.Errorf("%s %s changed\n%s\n%s", v, k, current[k], want)
			}
		}
	}
}

func stripLocations(node any) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			stripLocations(item)
		}
	case map[string]any:
		for k, item := range value {
			if strings.HasSuffix(k, "Span") || k == "Text" && value["Kind"] != nil && value["Path"] != nil {
				delete(value, k)
				continue
			}
			stripLocations(item)
		}
	}
}
