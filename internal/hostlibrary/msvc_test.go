package hostlibrary

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestHostMSVCPlan(t *testing.T) {
	p := Project{profile: "cabi", sources: []string{"a.c"}, symbols: []string{"fairy_answer"}, StrictABI: true, files: map[string][]byte{"engine.c": nil, "a.c": nil}}
	plan, files := p.buildPlanFor(windowsTarget, false)
	release, _ := p.buildPlanFor(windowsTarget, true)
	if string(files["exports.def"]) != "LIBRARY fairyc_exports\nEXPORTS\n  fairy_answer\n" || files["exports.map"] != nil || plan.Target != windowsTarget || !slices.Contains(plan.Link, "/Brepro") || !slices.Contains(plan.Link, "/MACHINE:X64") || !slices.Contains(plan.Link, "/DEF:exports.def") || !slices.Contains(plan.Units[1].Compile, "/FI"+importHeader) || slices.Contains(plan.Units[0].Compile, "/FI"+importHeader) {
		t.Fatal(plan)
	}
	for i, u := range plan.Units {
		if !slices.Contains(u.Compile, "/Od") || !slices.Contains(release.Units[i].Compile, "/O2") {
			t.Fatal(u)
		}
	}
	again, _ := p.buildPlanFor(windowsTarget, false)
	if !reflect.DeepEqual(plan, again) {
		t.Fatal("unstable MSVC plan")
	}
}

func TestHostMSVCDLL(t *testing.T) {
	// One export name in a minimal in-memory PE32+ section.
	var b bytes.Buffer
	le := binary.LittleEndian
	write := func(v any) {
		if err := binary.Write(&b, le, v); err != nil {
			t.Fatal(err)
		}
	}
	dos := make([]byte, 128)
	copy(dos, "MZ")
	le.PutUint32(dos[60:], 128)
	b.Write(dos)
	b.WriteString("PE\x00\x00")
	h := pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16}
	h.DataDirectory[0] = pe.DataDirectory{VirtualAddress: 4096, Size: 96}
	write(pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, NumberOfSections: 1, SizeOfOptionalHeader: uint16(binary.Size(h)), Characteristics: pe.IMAGE_FILE_DLL})
	write(h)
	write(pe.SectionHeader32{VirtualAddress: 4096, VirtualSize: 128, Characteristics: pe.IMAGE_SCN_MEM_EXECUTE, SizeOfRawData: 128, PointerToRawData: 512})
	b.Write(make([]byte, 640-b.Len()))
	section := b.Bytes()[512:]
	le.PutUint32(section[20:], 1)
	le.PutUint32(section[24:], 1)
	le.PutUint32(section[32:], 4096+40)
	le.PutUint32(section[40:], 4096+48)
	le.PutUint32(section[28:], 4096+64)
	le.PutUint32(section[36:], 4096+68)
	le.PutUint32(section[64:], 4096+100)
	copy(section[48:], "fairy_answer")
	names := []string{"fairy_answer"}
	if err := verifyDLL(b.Bytes(), names); err != nil {
		t.Fatal(err)
	}
	if verifyDLL(b.Bytes(), []string{"unexpected"}) == nil {
		t.Fatal("accepted wrong symbol")
	}
	le.PutUint16(section[68:], 1)
	if verifyDLL(b.Bytes(), names) == nil {
		t.Fatal("accepted invalid ordinal")
	}
	le.PutUint16(section[68:], 0)
	for _, bad := range []uint32{0, 4096 + 48, 4096 + 128} {
		le.PutUint32(section[64:], bad)
		if verifyDLL(b.Bytes(), names) == nil {
			t.Fatal("accepted invalid export", bad)
		}
	}
	le.PutUint32(section[64:], 4096+100)
	le.PutUint32(section[20:], 2)
	if verifyDLL(b.Bytes(), names) == nil {
		t.Fatal("accepted ordinal leak")
	}
	le.PutUint32(section[20:], 1)
	le.PutUint16(b.Bytes()[132:], pe.IMAGE_FILE_MACHINE_ARM64)
	if verifyDLL(b.Bytes(), names) == nil {
		t.Fatal("accepted ARM64 DLL")
	}
}

func TestHostMSVCStagingCollision(t *testing.T) {
	p := Project{profile: "cabi", sources: []string{"Engine.c"}, files: map[string][]byte{"Engine.c": []byte("host"), "engine.c": []byte("generated")}}
	if _, _, err := p.buildMSVC(t.Context(), t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "duplicate Windows staging name") {
		t.Fatal(err)
	}
}
