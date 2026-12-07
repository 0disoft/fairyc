package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/mir"
)

func cABIByteArrayExports(prefix string) []cbackend.CABIExport {
	return []cbackend.CABIExport{
		{Function: prefix + "replace_kind", Symbol: "fairy_bytes_replace_kind"},
		{Function: prefix + "wrap", Symbol: "fairy_bytes_wrap"},
	}
}

func TestCABIByteArrayRecords(t *testing.T) {
	root := cABICopyExample(t, "c_byte_array_library", "records")
	writeTestSource(t, root, "src/rejections.fy", `module rejections;
@repr(C) struct Words { u32[3] words; }
fn Words other_array(Words value) { return value; }
fn u8[3] bare(u8[3] value) { return value; }
`)
	program, prefix := cABIExampleProgram(t, root, "records")
	for _, profile := range []cbackend.Profile{cbackend.Stage0Profile(), cbackend.Stage0WindowsMSVCProfile()} {
		for _, options := range []cbackend.CABILibraryOptions{{}, {Records: true}, {NestedRecords: true}} {
			if _, err := cbackend.EmitCABILibraryWithOptions(program, cABIByteArrayExports(prefix), profile, options); err == nil {
				t.Fatalf("ABI %s admitted byte array records on %s", options.Version(), profile.Target)
			}
		}
		options := cbackend.CABILibraryOptions{ByteArrays: true}
		library, err := cbackend.EmitCABILibraryWithOptions(program, cABIByteArrayExports(prefix), profile, options)
		if err != nil {
			t.Fatal(err)
		}
		if library.ABI != cbackend.CABIByteArrayRecordABI || !strings.Contains(library.Header, "uint8_t bytes[UINT64_C(32)];") {
			t.Fatalf("wrong ABI or C array member: %s\n%s", library.ABI, library.Header)
		}
		for _, item := range []string{"other_array", "bare"} {
			base := strings.TrimSuffix(prefix, "records::")
			exports := []cbackend.CABIExport{{Function: base + "rejections::" + item, Symbol: "fairy_rejected"}}
			if _, err := cbackend.EmitCABILibraryWithOptions(program, exports, profile, options); err == nil || !strings.Contains(err.Error(), "C ABI v3") {
				t.Fatalf("ABI v3 admitted %s or returned an unrelated error: %v", item, err)
			}
		}
	}
	t.Run("native", func(t *testing.T) { proveCABIByteArrayConsumer(t, root, program, prefix) })
}

func proveCABIByteArrayConsumer(t *testing.T, root string, program mir.Program, prefix string) {
	t.Helper()
	if os.Getenv("FAIRYC_RUN_C_ABI") != "1" {
		t.Skip("set FAIRYC_RUN_C_ABI to run the independent native C consumer")
	}
	id, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skip(err)
	}
	profile, _ := workspaceEmissionProfile(id)
	library, err := cbackend.EmitCABILibraryWithOptions(program, cABIByteArrayExports(prefix), profile, cbackend.CABILibraryOptions{ByteArrays: true})
	if err != nil {
		t.Fatal(err)
	}
	name, archive, err := cdriver.BuildCABIArchive(id, os.Getenv("FAIRYC_C_ABI_CC"), cdriver.OptimizedProfile, library)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []cdriver.ConsumerMode{cdriver.C11ConsumerMode, cdriver.C17ConsumerMode} {
		t.Run(string(mode), func(t *testing.T) {
			proveCABIConsumerMode(t, id, root, library.Header, name, archive, "C ABI byte array consumer passed\n", mode)
		})
	}
}
