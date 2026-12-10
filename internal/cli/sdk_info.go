package cli

import (
	"encoding/json"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cstdlibcontract"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
)

const sdkInfoSchema = "fairyc.sdk-info/v1"

type sdkInfoReport struct {
	Schema           string          `json:"schema"`
	SDKIdentity      string          `json:"sdkIdentity"`
	Version          string          `json:"version"`
	LanguageRevision string          `json:"languageRevision"`
	RuntimeABI       string          `json:"runtimeAbi"`
	CoreDigest       string          `json:"coreDigest"`
	WithVectorDigest string          `json:"withVectorDigest"`
	Targets          []sdkInfoTarget `json:"targets"`
	Modules          []sdkInfoModule `json:"modules"`
}

type sdkInfoTarget struct {
	ID              target.ID `json:"id"`
	OptIn           bool      `json:"optIn"`
	NativeExecution string    `json:"nativeExecution"`
}

type sdkInfoModule struct {
	Name       string               `json:"name"`
	SourcePath string               `json:"sourcePath"`
	Optional   bool                 `json:"optional"`
	Exports    []sdkInfoExport      `json:"exports"`
	Targets    []sdkModuleAdmission `json:"targets"`
}

type sdkInfoExport struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Signature string   `json:"signature"`
	Effects   []string `json:"effects"`
}

type sdkModuleAdmission struct {
	ID                   target.ID `json:"id"`
	DeclaredForeignNames int       `json:"declaredForeignNames"`
	AdmittedForeignNames int       `json:"admittedForeignNames"`
}

func runSDK(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && isHelp(args[0]) || len(args) == 2 && args[0] == "info" && isHelp(args[1]) {
		return writeHelp(stdout, stderr)
	}
	if !slices.Equal(args, []string{"info", "--json"}) {
		return invocationError(stderr, `expected "fairyc sdk info --json"`)
	}
	core, err := sdkstdlib.Load()
	if err != nil {
		return internalError(stderr)
	}
	withVector, err := sdkstdlib.LoadVector()
	if err != nil {
		return internalError(stderr)
	}
	allModules, err := sdkstdlib.LoadWithModules(sdkstdlib.Version, sdkstdlib.AllOptionalModules)
	if err != nil {
		return internalError(stderr)
	}
	corePaths := make(map[string]bool, len(core.Sources))
	for _, source := range core.Sources {
		corePaths[source.Path] = true
	}
	report := sdkInfoReport{
		Schema: sdkInfoSchema, SDKIdentity: sdkstdlib.SDKIdentity, Version: sdkstdlib.Version,
		LanguageRevision: sdkstdlib.LanguageRevision, RuntimeABI: sdkstdlib.RuntimeABI,
		CoreDigest: core.Digest.String(), WithVectorDigest: withVector.Digest.String(),
	}
	for _, profile := range target.AllNativeSupport() {
		execution := "not-recorded"
		if profile.ID == target.X8664LinuxGNU || profile.ID == target.X8664WindowsMSVC {
			execution = "representative"
		}
		report.Targets = append(report.Targets, sdkInfoTarget{ID: profile.ID, OptIn: profile.OptIn, NativeExecution: execution})
	}
	for _, source := range allModules.Sources {
		module := sdkInfoModule{
			Name: source.Module.Path, SourcePath: source.Path, Optional: !corePaths[source.Path],
			Exports: sdkPublicExports(source),
		}
		names := sdkForeignNames(source.Module)
		for _, profile := range report.Targets {
			admission := sdkModuleAdmission{ID: profile.ID, DeclaredForeignNames: len(names)}
			for symbol := range names {
				if cstdlibcontract.AdmittedForTarget(symbol, profile.ID) || cbackend.AdmitsSDKVectorRuntimeSymbol(symbol, profile.ID) {
					admission.AdmittedForeignNames++
				}
			}
			module.Targets = append(module.Targets, admission)
		}
		report.Modules = append(report.Modules, module)
	}
	slices.SortFunc(report.Modules, func(a, b sdkInfoModule) int { return strings.Compare(a.Name, b.Name) })
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func sdkForeignNames(module *ast.Module) map[string]struct{} {
	names := make(map[string]struct{}, len(module.ForeignFunctions))
	for _, foreign := range module.ForeignFunctions {
		name := foreign.Name
		for _, attr := range foreign.Attributes {
			if attr.Name == "link_name" && len(attr.Arguments) == 1 {
				name = attr.Arguments[0].Cooked
				break
			}
		}
		names[name] = struct{}{}
	}
	return names
}

func sdkPublicExports(source sdkstdlib.Source) []sdkInfoExport {
	module := source.Module
	exports := make([]sdkInfoExport, 0)
	add := func(name, kind, signature string, attributes []ast.Attribute) {
		effects := make([]string, 0)
		for _, attr := range attributes {
			if attr.Name == "effects" {
				for _, arg := range attr.Arguments {
					effects = append(effects, arg.Raw)
				}
			}
		}
		slices.Sort(effects)
		exports = append(exports, sdkInfoExport{name, kind, signature, effects})
	}
	for _, fn := range module.Functions {
		if fn.Public {
			name := fn.Name
			if fn.Owner != "" {
				name = fn.Owner + "::" + name
			}
			prefix := "pub fn "
			if fn.Unsafe {
				prefix = "pub unsafe fn "
			}
			signature := string(source.Bytes[fn.ResultType.Span.StartByte:fn.Body.Span.StartByte])
			add(name, "function", prefix+strings.Join(strings.Fields(signature), " "), fn.Attributes)
		}
	}
	for _, record := range module.Structs {
		if record.Public {
			add(record.Name, "struct", "pub struct "+sdkGenericName(record.Name, record.TypeParameters), record.Attributes)
		}
	}
	for _, resource := range module.Resources {
		if resource.Public {
			add(resource.Name, "resource", "pub resource "+sdkGenericName(resource.Name, resource.TypeParameters), resource.Attributes)
		}
	}
	for _, enum := range module.Enums {
		if enum.Public {
			add(enum.Name, "enum", "pub enum "+enum.Name, enum.Attributes)
		}
	}
	for _, constant := range module.Constants {
		if constant.Public {
			add(constant.Name, "constant", "pub const "+constant.Type.Text+" "+constant.Name, constant.Attributes)
		}
	}
	for _, foreign := range module.ForeignFunctions {
		if foreign.Public {
			signature := string(source.Bytes[foreign.ResultType.Span.StartByte:foreign.Span.EndByte])
			add(foreign.Name, "foreign-function", "pub unsafe extern "+foreign.ABI+" fn "+strings.Join(strings.Fields(signature), " "), foreign.Attributes)
		}
	}
	slices.SortFunc(exports, func(a, b sdkInfoExport) int { return strings.Compare(a.Name, b.Name) })
	return exports
}

func sdkGenericName(name string, parameters []string) string {
	if len(parameters) == 0 {
		return name
	}
	return name + "<" + strings.Join(parameters, ", ") + ">"
}
