package cdriver

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/pecoff"
)

// The driver writes a GNU-format index and one short-named ELF member. Keep
// verification scoped to that format and bind the final member to the object
// whose native target was checked before archiving.
func verifyLinuxCABIArchive(archive, object []byte, expected []string) error {
	if len(archive) > maxArtifactBytes || !bytes.HasPrefix(archive, []byte("!<arch>\n")) {
		return fmt.Errorf("invalid Linux C library archive")
	}
	index, objectOffset, err := cABIArchiveMember(archive, len("!<arch>\n"), "/")
	if err != nil {
		return err
	}
	member, end, err := cABIArchiveMember(archive, objectOffset, "exports.o/")
	if err != nil {
		return err
	}
	if end != len(archive) || !bytes.Equal(member, object) {
		return fmt.Errorf("Linux C library archive does not contain exactly the compiled object")
	}
	if len(index) < 4 {
		return fmt.Errorf("truncated Linux C library symbol index")
	}
	count := uint64(binary.BigEndian.Uint32(index[:4]))
	if count > uint64((len(index)-4)/5) {
		return fmt.Errorf("invalid Linux C library symbol count")
	}
	offsets := index[4 : 4+4*int(count)]
	names := index[4+len(offsets):]
	var indexed []string
	for len(offsets) != 0 {
		if binary.BigEndian.Uint32(offsets[:4]) != uint32(objectOffset) {
			return fmt.Errorf("Linux C library symbol points outside its object")
		}
		offsets = offsets[4:]
		name, rest, found := bytes.Cut(names, []byte{0})
		if !found || len(name) == 0 {
			return fmt.Errorf("invalid Linux C library symbol index name")
		}
		names = rest
		if bytes.HasPrefix(name, []byte("fairy_")) {
			indexed = append(indexed, string(name))
		}
	}
	if len(names) != 0 && !bytes.Equal(names, []byte{0}) {
		return fmt.Errorf("trailing data in Linux C library symbol index")
	}
	if err := matchCABIArchiveSymbols(indexed, expected); err != nil {
		return err
	}
	file, err := elf.NewFile(bytes.NewReader(member))
	if err != nil {
		return fmt.Errorf("inspect Linux C library object: %w", err)
	}
	defer file.Close()
	symbols, err := file.Symbols()
	if err != nil {
		return fmt.Errorf("inspect Linux C library object symbols: %w", err)
	}
	var defined []string
	for _, symbol := range symbols {
		if elf.ST_BIND(symbol.Info) == elf.STB_GLOBAL && elf.ST_TYPE(symbol.Info) == elf.STT_FUNC &&
			symbol.Section != elf.SHN_UNDEF && strings.HasPrefix(symbol.Name, "fairy_") {
			defined = append(defined, symbol.Name)
		}
	}
	return matchCABIArchiveSymbols(defined, expected)
}

func cABIArchiveMember(archive []byte, start int, want string) ([]byte, int, error) {
	const headerBytes = 60
	if start > len(archive)-headerBytes {
		return nil, 0, fmt.Errorf("missing Linux C library archive member %q", want)
	}
	header := archive[start : start+headerBytes]
	if strings.TrimSpace(string(header[:16])) != want || string(header[58:]) != "`\n" {
		return nil, 0, fmt.Errorf("invalid Linux C library archive member %q", want)
	}
	start += headerBytes
	size, err := strconv.ParseUint(strings.TrimSpace(string(header[48:58])), 10, 32)
	if err != nil || size > uint64(len(archive)-start) {
		return nil, 0, fmt.Errorf("invalid Linux C library archive member size")
	}
	end := start + int(size)
	next := end
	if size%2 != 0 {
		if end == len(archive) || archive[end] != '\n' {
			return nil, 0, fmt.Errorf("invalid Linux C library archive padding")
		}
		next++
	}
	return archive[start:end], next, nil
}

func verifyWindowsCABIArchive(archive, object []byte, report pecoff.ArchiveReport, expected []string) error {
	if len(report.Members) != 1 {
		return fmt.Errorf("Windows C library archive requires exactly one compiled object")
	}
	member := report.Members[0]
	end := int(member.DataOffset) + int(member.Size)
	if !bytes.Equal(archive[int(member.DataOffset):end], object) {
		return fmt.Errorf("Windows C library archive member differs from the compiled object")
	}
	var indexed, defined []string
	for _, symbol := range report.Symbols {
		if strings.HasPrefix(symbol.Name, "fairy_") {
			indexed = append(indexed, symbol.Name)
		}
	}
	for _, symbol := range member.Object.SymbolRecords {
		if symbol.StorageClass == 2 && symbol.SectionNumber > 0 && symbol.Type&0x30 == 0x20 &&
			strings.HasPrefix(symbol.Name, "fairy_") {
			defined = append(defined, symbol.Name)
		}
	}
	if err := matchCABIArchiveSymbols(indexed, expected); err != nil {
		return err
	}
	return matchCABIArchiveSymbols(defined, expected)
}

func matchCABIArchiveSymbols(actual, expected []string) error {
	slices.Sort(actual)
	if !slices.Equal(actual, expected) {
		return fmt.Errorf("C library public symbols %q do not match requested exports %q", actual, expected)
	}
	return nil
}
