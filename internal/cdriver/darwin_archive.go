package cdriver

import (
	"bytes"
	"context"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
)

func (tc appleSiliconToolchain) archive(profile Profile, library cbackend.CABILibrary, directory, name string) ([]byte, error) {
	ar, err := findMacOSTool("ar")
	if err != nil {
		return nil, err
	}
	if err := tc.compile(NativeBuildControl{}, profile, directory, "exports.c", "exports.o"); err != nil {
		return nil, err
	}
	object, err := readArtifact(filepath.Join(directory, "exports.o"))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	if err := runNativePartitionCommand(ctx, "archive", ar, directory, append(os.Environ(), "ZERO_AR_DATE=1"), "rcs", name, "exports.o"); err != nil {
		return nil, buildStep("archive", name, directory, err)
	}
	archive, err := readArtifact(filepath.Join(directory, name))
	if err != nil {
		return nil, err
	}
	if err := verifyAppleSiliconArchive(archive, object, library.ExportedSymbols); err != nil {
		return nil, err
	}
	return archive, nil
}

// The static bundle has one BSD archive index and one Clang object. Verify
// both independent symbol tables and bind the index to that exact member.
func verifyAppleSiliconArchive(archive, compiledObject []byte, expected []string) error {
	const magic = "!<arch>\n"
	if len(archive) > maxArtifactBytes || !bytes.HasPrefix(archive, []byte(magic)) {
		return fmt.Errorf("invalid Apple Silicon archive")
	}
	name, index, offset, err := readDarwinArchiveMember(archive, len(magic))
	if err != nil || (name != "__.SYMDEF" && name != "__.SYMDEF SORTED") {
		return fmt.Errorf("Apple Silicon archive is missing its BSD symbol index")
	}
	name, object, end, err := readDarwinArchiveMember(archive, offset)
	if err != nil || name != "exports.o" || end != len(archive) {
		return fmt.Errorf("Apple Silicon archive requires exactly one exports.o member")
	}
	if compiledObject != nil && !bytes.Equal(compiledObject, object) {
		return fmt.Errorf("Apple Silicon archive object differs from the compiled object")
	}
	file, err := inspectAppleSiliconMachO(object, macho.TypeObj)
	if err != nil {
		return err
	}
	if file.Symtab == nil {
		return fmt.Errorf("Apple Silicon archive object lacks a symbol table")
	}
	var exports []string
	for _, symbol := range file.Symtab.Syms {
		// Ignore STAB records, undefined/local symbols and private externals.
		const sectionExternal = 0x0f
		if symbol.Type == sectionExternal {
			name, found := strings.CutPrefix(symbol.Name, "_")
			if !found || symbol.Sect == 0 || int(symbol.Sect) > len(file.Sections) || file.Sections[symbol.Sect-1].Name != "__text" {
				return fmt.Errorf("unexpected Apple Silicon object export %q", symbol.Name)
			}
			exports = append(exports, name)
		}
	}
	if err := matchCABIArchiveSymbols(exports, expected); err != nil {
		return err
	}
	return verifyDarwinArchiveIndex(index, uint32(offset), expected)
}

func readDarwinArchiveMember(data []byte, offset int) (string, []byte, int, error) {
	const headerSize = 60
	if offset < 0 || offset > len(data)-headerSize {
		return "", nil, 0, fmt.Errorf("missing BSD archive member")
	}
	header := data[offset : offset+headerSize]
	start := offset + headerSize
	size, err := strconv.ParseUint(strings.TrimSpace(string(header[48:58])), 10, 32)
	if err != nil || size > uint64(len(data)-start) || string(header[58:]) != "`\n" {
		return "", nil, 0, fmt.Errorf("invalid BSD archive member")
	}
	end := start + int(size)
	next := end
	if size%2 != 0 {
		if end == len(data) || data[end] != '\n' {
			return "", nil, 0, fmt.Errorf("invalid BSD archive padding")
		}
		next++
	}
	name := strings.TrimSpace(string(header[:16]))
	if length, extended := strings.CutPrefix(name, "#1/"); extended {
		count, err := strconv.ParseUint(length, 10, 32)
		if err != nil || count == 0 || count > 64 || count > size {
			return "", nil, 0, fmt.Errorf("invalid BSD archive member name")
		}
		name = strings.TrimRight(string(data[start:start+int(count)]), "\x00")
		start += int(count)
	}
	return name, data[start:end], next, nil
}

func verifyDarwinArchiveIndex(index []byte, objectOffset uint32, expected []string) error {
	if len(index) < 8 {
		return fmt.Errorf("truncated BSD archive symbol index")
	}
	order := binary.LittleEndian
	tableSize := uint64(order.Uint32(index))
	if tableSize != uint64(len(expected))*8 || tableSize > uint64(len(index)-8) {
		return fmt.Errorf("invalid BSD archive symbol index size")
	}
	entries := index[4 : 4+int(tableSize)]
	stringsSize := uint64(order.Uint32(index[4+int(tableSize):]))
	symbolStrings := index[8+int(tableSize):]
	if stringsSize > uint64(len(symbolStrings)) {
		return fmt.Errorf("invalid BSD archive symbol strings size")
	}
	symbolStrings = symbolStrings[:stringsSize]
	names := make([]string, 0, len(expected))
	for len(entries) != 0 {
		start := order.Uint32(entries)
		member := order.Uint32(entries[4:])
		if uint64(start) >= stringsSize || member != objectOffset {
			return fmt.Errorf("BSD archive symbol index does not point to exports.o")
		}
		nul := bytes.IndexByte(symbolStrings[start:], 0)
		if nul < 2 || symbolStrings[start] != '_' {
			return fmt.Errorf("invalid BSD archive symbol name")
		}
		names = append(names, string(symbolStrings[start+1:start+uint32(nul)]))
		entries = entries[8:]
	}
	return matchCABIArchiveSymbols(names, expected)
}
