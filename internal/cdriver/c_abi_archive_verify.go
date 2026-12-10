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
	"github.com/0disoft/fairyc/internal/target"
)

const MaxCABILibraryArchiveBytes = maxArtifactBytes

// VerifyCABILibraryArchive checks the format, object target and public symbol
// evidence in a received archive. It is independent of the host toolchain.
func VerifyCABILibraryArchive(id target.ID, archive []byte, expected []string) error {
	switch id {
	case target.X8664LinuxGNU, target.AArch64LinuxGNU:
		return verifyLinuxCABIArchive(id, archive, nil, expected)
	case target.AArch64AppleDarwin:
		return verifyAppleSiliconArchive(archive, nil, expected)
	case target.X8664WindowsMSVC:
		report, err := pecoff.InspectArchive(archive)
		if err != nil {
			return err
		}
		return verifyWindowsCABIArchive(archive, nil, report, expected)
	default:
		return fmt.Errorf("unsupported C library archive target %q", id)
	}
}

// The driver writes a GNU-format index and one short-named ELF member. Keep
// verification scoped to that format and bind the final member to the object
// checked before archiving when the producer provides it.
func verifyLinuxCABIArchive(id target.ID, archive, object []byte, expected []string) error {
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
	if end != len(archive) {
		return fmt.Errorf("Linux C library archive requires exactly one object")
	}
	if object != nil && !bytes.Equal(member, object) {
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
	indexed := make([]string, 0, len(expected))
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
			if len(indexed) == len(expected) {
				return fmt.Errorf("C library symbol index has too many public symbols")
			}
			indexed = append(indexed, string(name))
		}
	}
	if len(names) != 0 && !bytes.Equal(names, []byte{0}) {
		return fmt.Errorf("trailing data in Linux C library symbol index")
	}
	if err := matchCABIArchiveSymbols(indexed, expected); err != nil {
		return err
	}
	return verifyLinuxCABIObjectSymbols(id, member, expected)
}

// Follow only the ordinary ELF64 symbol and linked string tables emitted by
// the native library build. No other sections need decoding or decompression.
func verifyLinuxCABIObjectSymbols(id target.ID, object []byte, expected []string) error {
	const headerBytes, sectionBytes, symbolBytes = 64, 64, 24
	order := binary.LittleEndian
	if len(object) < headerBytes || !bytes.HasPrefix(object, []byte(elf.ELFMAG)) ||
		object[elf.EI_CLASS] != byte(elf.ELFCLASS64) || object[elf.EI_DATA] != byte(elf.ELFDATA2LSB) ||
		object[elf.EI_VERSION] != byte(elf.EV_CURRENT) || order.Uint32(object[20:]) != uint32(elf.EV_CURRENT) ||
		order.Uint16(object[16:]) != uint16(elf.ET_REL) || order.Uint16(object[18:]) != uint16(linuxELFMachine(id)) ||
		order.Uint16(object[52:]) != headerBytes || order.Uint16(object[58:]) != sectionBytes {
		return fmt.Errorf("Linux C library requires a little-endian ELF64 relocatable object for %s", id)
	}
	sectionCount := uint64(order.Uint16(object[60:]))
	sectionOffset := order.Uint64(object[40:])
	sections, ok := cABIELFRange(object, sectionOffset, sectionCount*sectionBytes)
	if !ok || sectionOffset < headerBytes || sectionCount == 0 {
		return fmt.Errorf("invalid Linux C library ELF section table")
	}
	var symtab []byte
	for i := sectionBytes; i < len(sections); i += sectionBytes {
		section := sections[i : i+sectionBytes]
		if order.Uint32(section[4:]) != uint32(elf.SHT_SYMTAB) {
			continue
		}
		if symtab != nil {
			return fmt.Errorf("Linux C library ELF has multiple symbol tables")
		}
		symtab = section
	}
	if symtab == nil || order.Uint64(symtab[56:]) != symbolBytes {
		return fmt.Errorf("invalid Linux C library ELF symbol table")
	}
	link := uint64(order.Uint32(symtab[40:]))
	if link == 0 || link >= sectionCount {
		return fmt.Errorf("invalid Linux C library ELF symbol string table link")
	}
	stringsHeader := sections[link*sectionBytes : (link+1)*sectionBytes]
	if order.Uint32(stringsHeader[4:]) != uint32(elf.SHT_STRTAB) {
		return fmt.Errorf("invalid Linux C library ELF symbol string table")
	}
	symbols, err := cABIELFSectionData(object, symtab)
	if err != nil || len(symbols) < symbolBytes || len(symbols)%symbolBytes != 0 {
		return fmt.Errorf("invalid Linux C library ELF symbol table size or storage")
	}
	names, err := cABIELFSectionData(object, stringsHeader)
	if err != nil || len(names) == 0 || names[0] != 0 || names[len(names)-1] != 0 {
		return fmt.Errorf("invalid Linux C library ELF symbol string table data")
	}
	defined := make([]string, 0, len(expected))
	nameBudget := MaxCABILibraryArchiveBytes
	for offset := symbolBytes; offset < len(symbols); offset += symbolBytes {
		symbol := symbols[offset : offset+symbolBytes]
		section := order.Uint16(symbol[6:])
		if elf.ST_BIND(symbol[4]) != elf.STB_GLOBAL || elf.ST_TYPE(symbol[4]) != elf.STT_FUNC || section == uint16(elf.SHN_UNDEF) {
			continue
		}
		start := uint64(order.Uint32(symbol))
		if start >= uint64(len(names)) {
			return fmt.Errorf("invalid Linux C library ELF symbol name offset")
		}
		if !bytes.HasPrefix(names[start:], []byte("fairy_")) {
			continue
		}
		if uint64(section) >= sectionCount || section >= uint16(elf.SHN_LORESERVE) {
			return fmt.Errorf("invalid Linux C library ELF public symbol section")
		}
		end := bytes.IndexByte(names[start:start+uint64(min(nameBudget, len(names)-int(start)))], 0)
		if end < 0 || len(defined) == len(expected) {
			return fmt.Errorf("invalid Linux C library ELF public symbol name or count")
		}
		nameBudget -= end + 1
		defined = append(defined, string(names[start:start+uint64(end)]))
	}
	return matchCABIArchiveSymbols(defined, expected)
}

func cABIELFSectionData(object, header []byte) ([]byte, error) {
	order := binary.LittleEndian
	if order.Uint64(header[8:])&uint64(elf.SHF_COMPRESSED) != 0 {
		return nil, fmt.Errorf("compressed ELF symbol section")
	}
	data, ok := cABIELFRange(object, order.Uint64(header[24:]), order.Uint64(header[32:]))
	if !ok {
		return nil, fmt.Errorf("ELF section extends beyond the object")
	}
	return data, nil
}

func cABIELFRange(object []byte, start, size uint64) ([]byte, bool) {
	if start > uint64(len(object)) || size > uint64(len(object))-start {
		return nil, false
	}
	return object[start : start+size], true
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
	if object != nil && !bytes.Equal(archive[int(member.DataOffset):end], object) {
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
		return fmt.Errorf("C library public symbols do not match requested exports")
	}
	return nil
}
