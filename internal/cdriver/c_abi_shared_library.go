package cdriver

import (
	"bytes"
	"context"
	"debug/elf"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/target"
)

// CABISharedLoader records the loader metadata of a verified Linux DSO.
type CABISharedLoader struct {
	SONAME string   `json:"soname"`
	Needed []string `json:"needed"`
}

func CABISharedLibraryName(stem string) string { return "lib" + stem + ".so" }

// BuildVerifiedCABISharedLibrary builds a position-independent Linux AMD64
// library and checks its loader metadata and exports before handing it back.
func BuildVerifiedCABISharedLibrary(profile Profile, library cbackend.CABILibrary, assertions string,
	control NativeBuildControl,
) ([]byte, CABISharedLoader, error) {
	var loader CABISharedLoader
	if err := control.validate(); err != nil {
		return nil, loader, err
	}
	if (profile != LowProfile && profile != OptimizedProfile) || assertions == "" || library.ABI != cbackend.CABIStaticLibraryABI {
		return nil, loader, fmt.Errorf("shared C library requires an ABI v1 interface and a native build profile")
	}
	resolved, err := resolveLinuxNative("")
	if err != nil {
		return nil, loader, err
	}
	compiler := resolved.(linuxNativeToolchain).toolchain.Path
	directory, err := os.MkdirTemp("", "fairyc-c-shared-library-")
	if err != nil {
		return nil, loader, err
	}
	defer os.RemoveAll(directory)
	if err := writeCABILibraryInputs(directory, library, assertions); err != nil {
		return nil, loader, err
	}
	var exports strings.Builder
	exports.WriteString("{\n  global:\n")
	if len(library.ExportedSymbols) == 0 {
		return nil, loader, fmt.Errorf("shared C library requires explicit exports")
	}
	for _, symbol := range library.ExportedSymbols {
		if !sharedCExport.MatchString(symbol) {
			return nil, loader, fmt.Errorf("invalid shared C library export %q", symbol)
		}
		fmt.Fprintf(&exports, "    %s;\n", symbol)
	}
	exports.WriteString("  local: *;\n};\n")
	if err := os.WriteFile(filepath.Join(directory, "exports.map"), []byte(exports.String()), 0o600); err != nil {
		return nil, loader, err
	}
	name := CABISharedLibraryName(library.ArchiveStem())
	if err := runSharedLibraryStep(control, "compile", compiler, directory, "exports.c",
		"-std=c11", "-Wall", "-Wextra", "-Werror", profile.optimizationFlag, "-fPIC", "-c", "exports.c", "-o", "exports.o"); err != nil {
		return nil, loader, err
	}
	if err := runSharedLibraryStep(control, "link", compiler, directory, name,
		"-shared", "-Wl,-z,defs,-z,text,--version-script=exports.map,-soname,"+name, "exports.o", "-o", name); err != nil {
		return nil, loader, err
	}
	image, err := readArtifact(filepath.Join(directory, name))
	if err != nil {
		return nil, loader, err
	}
	loader, err = VerifyCABISharedLibrary(image, name, library.ExportedSymbols)
	return image, loader, err
}

func runSharedLibraryStep(control NativeBuildControl, stage, compiler, directory, input string, args ...string) error {
	limit := control.CompileTimeout
	if stage == "link" {
		limit = control.LinkTimeout
	}
	ctx, cancel := context.WithTimeout(control.context(), buildTimeout(limit, commandTimeout))
	defer cancel()
	return buildStep(stage, input, directory, runNativePartitionCommand(ctx, stage, compiler, directory, nil, args...))
}

var sharedCExport = regexp.MustCompile(`^fairy_[A-Za-z0-9_]+$`)
var sharedDependency = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

// VerifyCABISharedLibrary reads the Linux AMD64 ELF without loading it.
func VerifyCABISharedLibrary(data []byte, soname string, expected []string) (CABISharedLoader, error) {
	var loader CABISharedLoader
	file, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return loader, fmt.Errorf("read shared ELF: %w", err)
	}
	defer file.Close()
	if file.Type != elf.ET_DYN || file.Machine != linuxELFMachine(target.X8664LinuxGNU) ||
		file.Class != elf.ELFCLASS64 || file.Data != elf.ELFDATA2LSB || file.Entry != 0 {
		return loader, fmt.Errorf("shared library requires a little-endian Linux AMD64 ELF DSO")
	}
	if err := verifySharedELFTables(file); err != nil {
		return loader, err
	}
	names, err := file.DynString(elf.DT_SONAME)
	if err != nil || len(names) != 1 || names[0] != soname {
		return loader, fmt.Errorf("shared library SONAME differs from %q", soname)
	}
	needed, err := file.ImportedLibraries()
	if err != nil {
		return loader, fmt.Errorf("read shared library dependencies: %w", err)
	}
	if needed == nil {
		needed = []string{}
	}
	seen := make(map[string]bool, len(needed))
	for _, name := range needed {
		if !sharedDependency.MatchString(name) || seen[name] {
			return loader, fmt.Errorf("invalid or duplicate shared library dependency %q", name)
		}
		seen[name] = true
	}
	dynamic, err := file.DynamicSymbols()
	if err != nil {
		return loader, fmt.Errorf("read dynamic exports: %w", err)
	}
	var actual []string
	for _, symbol := range dynamic {
		visibility := elf.ST_VISIBILITY(symbol.Other)
		if symbol.Section == elf.SHN_UNDEF || elf.ST_BIND(symbol.Info) == elf.STB_LOCAL ||
			(visibility != elf.STV_DEFAULT && visibility != elf.STV_PROTECTED) {
			continue
		}
		if elf.ST_BIND(symbol.Info) != elf.STB_GLOBAL || elf.ST_TYPE(symbol.Info) != elf.STT_FUNC ||
			visibility != elf.STV_DEFAULT || !sharedCExport.MatchString(symbol.Name) {
			return loader, fmt.Errorf("unexpected dynamic definition %q", symbol.Name)
		}
		actual = append(actual, symbol.Name)
	}
	slices.Sort(actual)
	if len(expected) == 0 || !slices.Equal(actual, expected) {
		return loader, fmt.Errorf("dynamic exports differ from the declared C interface")
	}
	return CABISharedLoader{SONAME: soname, Needed: needed}, nil
}

func verifySharedELFTables(file *elf.File) error {
	dynamic, symbols, stringsTable := file.Section(".dynamic"), file.Section(".dynsym"), file.Section(".dynstr")
	if dynamic == nil || file.SectionByType(elf.SHT_DYNAMIC) != dynamic || symbols == nil || file.SectionByType(elf.SHT_DYNSYM) != symbols ||
		stringsTable == nil || stringsTable.Type != elf.SHT_STRTAB ||
		int(dynamic.Link) >= len(file.Sections) || file.Sections[dynamic.Link] != stringsTable ||
		int(symbols.Link) >= len(file.Sections) || file.Sections[symbols.Link] != stringsTable ||
		symbols.Entsize != elf.Sym64Size || symbols.Size%elf.Sym64Size != 0 {
		return fmt.Errorf("shared ELF has inconsistent dynamic sections")
	}
	var dynamicSegments int
	executable := false
	for _, segment := range file.Progs {
		switch segment.Type {
		case elf.PT_INTERP:
			return fmt.Errorf("shared ELF has a program interpreter")
		case elf.PT_DYNAMIC:
			dynamicSegments++
			if segment.Vaddr != dynamic.Addr || segment.Off != dynamic.Offset || segment.Filesz != dynamic.Size {
				return fmt.Errorf("shared ELF dynamic section differs from its loader segment")
			}
		case elf.PT_LOAD:
			executable = executable || segment.Flags&elf.PF_X != 0 && segment.Filesz != 0
		}
	}
	if dynamicSegments != 1 || !executable {
		return fmt.Errorf("shared ELF requires one dynamic segment and executable code")
	}
	for _, section := range []*elf.Section{dynamic, symbols, stringsTable} {
		if section.Flags&elf.SHF_ALLOC == 0 || section.Flags&elf.SHF_COMPRESSED != 0 {
			return fmt.Errorf("shared ELF section %s has invalid loader flags", section.Name)
		}
		mapped := false
		for _, segment := range file.Progs {
			if segment.Type == elf.PT_LOAD && section.Addr >= segment.Vaddr && section.Offset >= segment.Off {
				delta := section.Addr - segment.Vaddr
				if delta == section.Offset-segment.Off && delta <= segment.Filesz && section.Size <= segment.Filesz-delta {
					mapped = true
					break
				}
			}
		}
		if !mapped {
			return fmt.Errorf("shared ELF section %s is outside the loaded image", section.Name)
		}
	}
	for _, field := range []struct {
		tag  elf.DynTag
		want uint64
	}{{elf.DT_SYMTAB, symbols.Addr}, {elf.DT_SYMENT, elf.Sym64Size},
		{elf.DT_STRTAB, stringsTable.Addr}, {elf.DT_STRSZ, stringsTable.Size}} {
		got, err := file.DynValue(field.tag)
		if err != nil || len(got) != 1 || got[0] != field.want {
			return fmt.Errorf("shared ELF loader table %s differs from its section", field.tag)
		}
	}
	for _, tag := range []elf.DynTag{elf.DT_RPATH, elf.DT_RUNPATH, elf.DT_TEXTREL} {
		value, err := file.DynValue(tag)
		if err != nil || len(value) != 0 {
			return fmt.Errorf("shared ELF must omit %s", tag)
		}
	}
	flags, err := file.DynValue(elf.DT_FLAGS)
	if err != nil || len(flags) > 1 || len(flags) == 1 && flags[0]&uint64(elf.DF_TEXTREL) != 0 {
		return fmt.Errorf("shared ELF contains invalid flags or text relocations")
	}
	flags, err = file.DynValue(elf.DT_FLAGS_1)
	if err != nil || len(flags) > 1 || len(flags) == 1 && flags[0]&uint64(elf.DF_1_PIE) != 0 {
		return fmt.Errorf("shared ELF has invalid flags or is a position-independent executable")
	}
	return nil
}
