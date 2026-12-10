package cdriver

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/target"
)

func TestAppleSiliconMachOProfile(t *testing.T) {
	for _, test := range []struct {
		name     string
		cpu      macho.Cpu
		kind     macho.Type
		platform uint32
		valid    bool
	}{
		{"macOS ARM64", macho.CpuArm64, macho.TypeExec, 1, true},
		{"iOS ARM64", macho.CpuArm64, macho.TypeExec, 2, false},
		{"macOS AMD64", macho.CpuAmd64, macho.TypeExec, 1, false},
		{"object instead of executable", macho.CpuArm64, macho.TypeObj, 1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			image := machOTestImage(t, test.cpu, test.kind, test.platform, nil, 0)
			_, err := inspectAppleSiliconMachO(image, macho.TypeExec)
			if (err == nil) != test.valid {
				t.Fatalf("inspect image: %v, want valid=%t", err, test.valid)
			}
		})
	}
}

func TestAppleSiliconClangIdentity(t *testing.T) {
	for _, test := range []struct {
		version, machine string
		valid            bool
	}{
		{"Apple clang version 16.0.0 (clang-1600.0.26.6)\nTarget: arm64-apple-darwin", "arm64-apple-darwin24.1.0\n", true},
		{"Apple clang version 15.0.0", "aarch64-apple-darwin", true},
		{"clang version 19.1.7", "arm64-apple-darwin24", false},
		{"Apple clang version 14.0.0", "arm64-apple-darwin24", false},
		{"Apple clang version 16.0.0", "x86_64-apple-darwin24", false},
	} {
		value, err := validateAppleClang(test.version, test.machine)
		if (err == nil) != test.valid || strings.Contains(value, "\n") {
			t.Errorf("validate(%q, %q) = %q, %v", test.version, test.machine, value, err)
		}
	}
}

func TestAppleSiliconArchiveBindsObjectAndIndex(t *testing.T) {
	const magic = "!<arch>\n"
	strtab := []byte("\x00_fairy_scalar\x00")
	var segment macho.Segment64
	segment.Cmd, segment.Len, segment.Nsect = macho.LoadCmdSegment64, 152, 1
	var section macho.Section64
	copy(section.Name[:], "__text")
	copy(section.Seg[:], "__TEXT")
	const symbolTableOffset = 32 + 24 + 152 + 24
	commands := machOTestBytes(t, segment, section, [6]uint32{2, 24, symbolTableOffset, 1, symbolTableOffset + 16, uint32(len(strtab))})
	object := machOTestImage(t, macho.CpuArm64, macho.TypeObj, 1, commands, 2)
	object = append(object, machOTestBytes(t, macho.Nlist64{Name: 1, Type: 0x0f, Sect: 1})...)
	object = append(object, strtab...)
	symbol := []byte("_fairy_scalar\x00")
	index := append(machOTestBytes(t, uint32(8), uint32(0), uint32(0), uint32(len(symbol))), symbol...)
	symbolOffset := len(magic) + len(darwinTestArchiveMember("__.SYMDEF SORTED", index))
	binary.LittleEndian.PutUint32(index[8:], uint32(symbolOffset))
	archive := append([]byte(magic), darwinTestArchiveMember("__.SYMDEF SORTED", index)...)
	archive = append(archive, darwinTestArchiveMember("exports.o", object)...)
	want := []string{"fairy_scalar"}
	if err := VerifyCABILibraryArchive(target.AArch64AppleDarwin, archive, want); err != nil {
		t.Fatal(err)
	}
	wrongIndex := bytes.Clone(archive)
	wrongIndex[len(magic)+60+16+8] = 0
	for name, invalid := range map[string][]byte{
		"wrong index offset":         wrongIndex,
		"truncated object":           archive[:len(archive)-2],
		"unexpected trailing member": append(bytes.Clone(archive), darwinTestArchiveMember("exports.o", object)...),
	} {
		if err := VerifyCABILibraryArchive(target.AArch64AppleDarwin, invalid, want); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if err := VerifyCABILibraryArchive(target.AArch64AppleDarwin, archive, []string{"fairy_different"}); err == nil {
		t.Error("accepted a different symbol contract")
	}
}

func machOTestImage(t *testing.T, cpu macho.Cpu, kind macho.Type, platform uint32, commands []byte, count uint32) []byte {
	t.Helper()
	header := macho.FileHeader{Magic: macho.Magic64, Cpu: cpu, Type: kind, Ncmd: 1 + count, Cmdsz: 24 + uint32(len(commands))}
	return append(machOTestBytes(t, header, uint32(0), [6]uint32{0x32, 24, platform, 14 << 16, 14 << 16, 0}), commands...)
}

func machOTestBytes(t *testing.T, values ...any) []byte {
	t.Helper()
	var data bytes.Buffer
	for _, value := range values {
		if err := binary.Write(&data, binary.LittleEndian, value); err != nil {
			t.Fatal(err)
		}
	}
	return data.Bytes()
}

func darwinTestArchiveMember(name string, data []byte) []byte {
	size := len(name) + len(data)
	member := []byte(fmt.Sprintf("%-16s%-12d%-6d%-6d%-8d%-10d%s", fmt.Sprintf("#1/%d", len(name)), 0, 0, 0, 0, size, "`\n"))
	member = append(member, name...)
	member = append(member, data...)
	if size%2 != 0 {
		member = append(member, '\n')
	}
	return member
}
