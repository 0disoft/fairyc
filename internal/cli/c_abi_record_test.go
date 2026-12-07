package cli

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
)

const cABIRejectedRecordSource = `module rejected;
struct Plain { i32 number; }
@repr(C) struct Inner { i32 number; }
@repr(C) struct Nested { Inner inside; }
@repr(C) struct ArrayField { u8[4] items; }
@repr(C) struct Machine { usize count; }
@repr(C) struct Floating { f32 ratio; }
fn Plain plain(Plain x) { return x; }
fn Nested nested(Nested x) { return x; }
fn ArrayField array_field(ArrayField x) { return x; }
fn Machine machine(Machine x) { return x; }
fn Floating floating(Floating x) { return x; }
`

func cABIRecordExports(prefix string) []cbackend.CABIExport {
	return []cbackend.CABIExport{
		{Function: prefix + "swap", Symbol: "fairy_record_swap"},
		{Function: prefix + "words", Symbol: "fairy_record_words"},
		{Function: prefix + "update", Symbol: "fairy_record_update"},
		{Function: prefix + "signed_value", Symbol: "fairy_record_signed_value"},
		{Function: prefix + "identity", Symbol: "fairy_record_identity"},
	}
}

func TestCABIRecordSubset(t *testing.T) {
	root := cABICopyExample(t, "c_record_library", "records")
	writeTestSource(t, root, "src/rejected.fy", cABIRejectedRecordSource)
	program, prefix := cABIExampleProgram(t, root, "records")
	for _, profile := range []cbackend.Profile{cbackend.Stage0Profile(), cbackend.Stage0WindowsMSVCProfile()} {
		t.Run(string(profile.Target), func(t *testing.T) {
			options := cbackend.CABILibraryOptions{Records: true}
			exports := cABIRecordExports(prefix)
			library, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				"struct FairyPair {", "uint32_t first;", "sizeof(struct FairyPair) == UINT64_C(8)",
				"_Alignof(struct FairyWordPair) == UINT64_C(8)", "offsetof(struct FairyPacket, delta) == UINT64_C(16)",
				"struct FairyPacket fairy_record_update(struct FairyPacket arg0, struct FairyWordPair arg1, uint8_t arg2);",
			} {
				if !strings.Contains(library.Header, want) {
					t.Fatalf("header missing %q:\n%s", want, library.Header)
				}
			}
			if strings.Contains(library.Source, "struct FairyPair {") || strings.Contains(library.Header, "fy_fn_") {
				t.Fatal("public record definition is duplicated or an internal function appeared in the header")
			}
			slices.Reverse(exports)
			reordered, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options)
			if err != nil || !reflect.DeepEqual(reordered, library) {
				t.Fatalf("export order changed record artifacts: %v", err)
			}
			if got, err := cbackend.EmitCABILibrary(program, exports, profile); err == nil || !reflect.DeepEqual(got, cbackend.CABILibrary{}) {
				t.Fatalf("legacy ABI accepted a record: %v", err)
			}
			rejectedPrefix := strings.TrimSuffix(prefix, "records::") + "rejected::"
			for _, name := range []string{"plain", "nested", "array_field", "machine", "floating"} {
				export := []cbackend.CABIExport{{Function: rejectedPrefix + name, Symbol: "fairy_rejected"}}
				if got, err := cbackend.EmitCABILibraryWithOptions(program, export, profile, options); err == nil || !reflect.DeepEqual(got, cbackend.CABILibrary{}) {
					t.Errorf("unsupported record %s produced output: %v", name, err)
				}
			}
		})
	}
}

func cABINestedExports(prefix string) []cbackend.CABIExport {
	return []cbackend.CABIExport{
		{Function: prefix + "replace_words", Symbol: "fairy_nested_replace_words"},
		{Function: prefix + "wrap", Symbol: "fairy_nested_wrap"},
	}
}

func TestCABINestedRecordSubset(t *testing.T) {
	root := cABICopyExample(t, "c_nested_record_library", "records")
	var source strings.Builder
	source.WriteString("module rejected;\n@repr(C) struct Level1 { u32 value; }\n")
	for depth := 2; depth <= 9; depth++ {
		fmt.Fprintf(&source, "@repr(C) struct Level%d { Level%d value; }\n", depth, depth-1)
	}
	source.WriteString(`fn Level8 within_limit(Level8 x) { return x; }
fn Level9 too_deep(Level9 x) { return x; }
@repr(C) struct ArrayLeaf { u8[4] values; }
@repr(C) struct ArrayParent { ArrayLeaf leaf; }
fn ArrayParent bad_leaf(ArrayParent x) { return x; }
`)
	writeTestSource(t, root, "src/rejected.fy", source.String())
	program, prefix := cABIExampleProgram(t, root, "records")
	for _, profile := range []cbackend.Profile{cbackend.Stage0Profile(), cbackend.Stage0WindowsMSVCProfile()} {
		t.Run(string(profile.Target), func(t *testing.T) {
			options := cbackend.CABILibraryOptions{NestedRecords: true}
			exports := cABINestedExports(prefix)[1:]
			library, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options)
			if err != nil {
				t.Fatal(err)
			}
			if library.ABI != cbackend.CABINestedRecordABI {
				t.Fatalf("nested ABI: %q", library.ABI)
			}
			previous := -1
			for _, name := range []string{"FairyWords", "FairySmall", "FairyEnvelope"} {
				definition := "struct " + name + " {"
				next := strings.Index(library.Header, definition)
				if next <= previous || strings.Contains(library.Source, definition) {
					t.Fatalf("invalid public definition of %s", name)
				}
				previous = next
			}
			if _, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, cbackend.CABILibraryOptions{Records: true}); err == nil {
				t.Fatal("ABI v1 accepted nested records")
			}
			rejectedPrefix := strings.TrimSuffix(prefix, "records::") + "rejected::"
			for _, name := range []string{"within_limit", "too_deep", "bad_leaf"} {
				export := []cbackend.CABIExport{{Function: rejectedPrefix + name, Symbol: "fairy_" + name}}
				_, err := cbackend.EmitCABILibraryWithOptions(program, export, profile, options)
				if (err == nil) != (name == "within_limit") {
					t.Errorf("%s: %v", name, err)
				}
			}
		})
	}
}

func TestCABIRecordIndependentConsumer(t *testing.T) {
	testCABIRecordIndependentConsumer(t, "c_record_library", cABIRecordExports, cbackend.CABILibraryOptions{Records: true}, "C ABI record consumer passed\n")
}

func TestCABINestedRecordIndependentConsumer(t *testing.T) {
	testCABIRecordIndependentConsumer(t, "c_nested_record_library", cABINestedExports, cbackend.CABILibraryOptions{NestedRecords: true}, "C ABI nested record consumer passed\n")
}

func testCABIRecordIndependentConsumer(t *testing.T, example string, exports func(string) []cbackend.CABIExport, options cbackend.CABILibraryOptions, expected string) {
	t.Helper()
	if os.Getenv("FAIRYC_RUN_C_ABI") == "" {
		t.Skip("set FAIRYC_RUN_C_ABI to run the independent native C consumer")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Fatal(err)
	}
	profile, _ := workspaceEmissionProfile(id)
	root := cABICopyExample(t, example, "records")
	program, prefix := cABIExampleProgram(t, root, "records")
	library, err := cbackend.EmitCABILibraryWithOptions(program, exports(prefix), profile, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, build := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
		t.Run(build.Name, func(t *testing.T) {
			name, data, err := cdriver.BuildCABIArchive(id, os.Getenv("FAIRYC_C_ABI_CC"), build, library)
			if err != nil {
				t.Fatal(err)
			}
			proveCABIConsumer(t, id, root, library.Header, name, data, expected)
		})
	}
}
