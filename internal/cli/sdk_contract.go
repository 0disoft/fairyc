package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
)

type sdkContractReport struct {
	Schema           string                `json:"schema"`
	Version          string                `json:"version"`
	SDKIdentity      string                `json:"sdkIdentity"`
	LanguageRevision string                `json:"languageRevision"`
	RuntimeABI       string                `json:"runtimeAbi"`
	Bundles          []sdkContractBundle   `json:"bundles"`
	Modules          []sdkContractModule   `json:"modules"`
	Behavior         []sdkContractBehavior `json:"behavior"`
}

type sdkContractBundle struct {
	OptionalModules []string `json:"optionalModules"`
	SourceDigest    string   `json:"sourceDigest"`
}

type sdkContractModule struct {
	Name     string              `json:"name"`
	Optional bool                `json:"optional"`
	Exports  []sdkContractExport `json:"exports"`
}

type sdkContractExport struct {
	sdkInfoExport
	DependsOn     string               `json:"dependsOn,omitempty"`
	ReturnsBorrow string               `json:"returnsBorrow,omitempty"`
	Fields        []sdkContractField   `json:"fields,omitempty"`
	Variants      []sdkContractVariant `json:"variants,omitempty"`
}

type sdkContractField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type sdkContractVariant struct {
	Name   string             `json:"name"`
	Fields []sdkContractField `json:"fields"`
}

type sdkContractBehavior struct {
	Function   string   `json:"function"`
	Allocation string   `json:"allocation"`
	Guarantees []string `json:"guarantees"`
}

// Behavior is an explicit subset of the documented SDK promises. It cannot
// be inferred from public syntax, returned error types, or declared effects.
var sdkContractBehaviors = []sdkContractBehavior{
	{"std::bytes::append_lower_hex", "may-grow", []string{"checks odd length, limit and invalid digits before growth", "on error preserves buffer prefix, length and capacity"}},
	{"std::bytes::decode_lower_hex", "none", []string{"checks odd length, output capacity and invalid digits in that order", "reports the first invalid digit at a zero-based source offset", "preserves the entire output on error and the unused suffix on success"}},
	{"std::fs::read_record", "unspecified", []string{"returns completed bytes on partial read failure", "after partial progress the next call skips the damaged record tail"}},
	{"std::fs::save_file_utf8", "unspecified", []string{"preserves destination before publication", "preserves first failing stage and a secondary close error", "after successful staging creation, attempts close once even if write or sync fails"}},
	{"std::json::decode_string", "none", []string{"validates and sizes the whole quoted token before writing", "preserves the entire output on error", "error offsets are relative to the quoted slice"}},
	{"std::json::next", "none", []string{"failure does not advance the cursor", "draining to EOF validates one complete value"}},
	{"std::num::format_i64_decimal", "none", []string{"reports the exact required byte count on short output", "preserves the entire output on error and the unused suffix on success"}},
	{"std::text::validate_utf8_detailed", "none", []string{"success borrows the input", "failure reports the valid byte prefix and whether the final sequence is truncated"}},
	{"std::vec::push_within_capacity", "none", []string{"full vector remains unchanged and the original element is returned"}},
}

func sdkContractVersion(version string) bool {
	return version == sdkstdlib.PreviousVersion || version == sdkstdlib.Version || version == sdkstdlib.ContractBaselineVersion || version == sdkstdlib.CandidateVersion
}

func sdkContractVersionUsage(command string) string {
	return fmt.Sprintf("%s requires SDK version %s, %s, 1.0.0 or %s", command, sdkstdlib.ContractBaselineVersion, sdkstdlib.CandidateVersion, sdkstdlib.Version)
}

func runSDKContract(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || !sdkContractVersion(args[0]) {
		return invocationError(stderr, sdkContractVersionUsage("sdk-contract"))
	}
	report, err := makeSDKContractReport(args[0])
	if err != nil {
		return internalError(stderr)
	}
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func makeSDKContractReport(version string) (sdkContractReport, error) {
	report := sdkContractReport{
		Schema: "fairyc.sdk-contract/v1", Version: version, SDKIdentity: sdkstdlib.SDKIdentity,
		LanguageRevision: sdkstdlib.LanguageRevision, RuntimeABI: sdkstdlib.RuntimeABI, Behavior: sdkContractBehaviors,
	}
	if version != sdkstdlib.Version {
		report.LanguageRevision = "fairyc-language/20"
	}
	type bundleShape struct {
		flags sdkstdlib.OptionalModules
		names []string
	}
	shapes := []bundleShape{
		{0, []string{}},
		{sdkstdlib.JSONModule, []string{"std::json"}},
		{sdkstdlib.VectorModule, []string{"std::vec"}},
		{sdkstdlib.JSONModule | sdkstdlib.VectorModule, []string{"std::json", "std::vec"}},
	}
	if version == sdkstdlib.Version {
		for _, b := range shapes {
			shapes = append(shapes, bundleShape{b.flags | sdkstdlib.AllocatorModule, append([]string{"std::allocator"}, b.names...)})
		}
	}
	for _, bundle := range shapes {
		definition, err := sdkstdlib.LoadWithModules(version, bundle.flags)
		if err != nil {
			return sdkContractReport{}, err
		}
		report.Bundles = append(report.Bundles, sdkContractBundle{bundle.names, definition.Digest.String()})
		if bundle.flags == shapes[len(shapes)-1].flags {
			for _, source := range definition.Sources {
				name := source.Module.Path
				report.Modules = append(report.Modules, sdkContractModule{
					Name: name, Optional: sdkstdlib.OptionalModuleForImport(name) != 0, Exports: sdkContractExports(source),
				})
			}
		}
	}
	slices.SortFunc(report.Modules, func(a, b sdkContractModule) int { return cmp.Compare(a.Name, b.Name) })
	return report, nil
}

func sdkContractExports(source sdkstdlib.Source) []sdkContractExport {
	public := sdkPublicExports(source)
	exports := make([]sdkContractExport, len(public))
	indexes := make(map[string]int, len(public))
	for i, item := range public {
		exports[i].sdkInfoExport = item
		indexes[item.Name] = i
	}
	for _, fn := range source.Module.Functions {
		if !fn.Public {
			continue
		}
		for _, attr := range fn.Attributes {
			index, ok := indexes[fn.Name]
			if !ok || len(attr.Arguments) == 0 || len(attr.Arguments) != 1 && attr.Name != "depends_on" {
				continue
			}
			switch attr.Name {
			case "returns_borrow":
				exports[index].ReturnsBorrow = attr.Arguments[0].Raw
			case "depends_on":
				for i, arg := range attr.Arguments {
					if i > 0 {
						exports[index].DependsOn += ","
					}
					exports[index].DependsOn += arg.Raw
				}
			}
		}
	}
	for _, record := range source.Module.Structs {
		if record.Public {
			exports[indexes[record.Name]].Fields = sdkContractFields(record.Fields)
		}
	}
	for _, enum := range source.Module.Enums {
		if enum.Public {
			variants := make([]sdkContractVariant, 0, len(enum.Variants))
			for _, variant := range enum.Variants {
				variants = append(variants, sdkContractVariant{variant.Name, sdkContractFields(variant.Fields)})
			}
			exports[indexes[enum.Name]].Variants = variants
		}
	}
	return exports
}

func sdkContractFields(fields []ast.FieldDeclaration) []sdkContractField {
	result := make([]sdkContractField, len(fields))
	for i, field := range fields {
		result[i] = sdkContractField{field.Name, strings.Join(strings.Fields(field.Type.Text), " ")}
	}
	return result
}
