package cabi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

const (
	LibraryInterfaceSchema   = "fairyc.c-library-interface/v1"
	MaxLibraryInterfaceBytes = 4 << 20
	StaticLibraryABI1        = "fairyc.c-static-library-abi/v1"
	StaticLibraryABI2        = "fairyc.c-static-library-abi/v2"
	StaticLibraryABI3        = "fairyc.c-static-library-abi/v3"
	StaticLibraryABI4        = "fairyc.c-static-library-abi/v4"
)

type LibraryInterface struct {
	Schema    string            `json:"schema"`
	Target    target.ID         `json:"target"`
	ABI       string            `json:"abi"`
	Functions []LibraryFunction `json:"functions"`
	Records   []LibraryRecord   `json:"records"`
}

type LibraryFunction struct {
	Symbol     string        `json:"symbol"`
	Result     LibraryType   `json:"result"`
	Parameters []LibraryType `json:"parameters"`
}

type LibraryType struct {
	C           string `json:"c"`
	ArrayLength uint64 `json:"arrayLength,omitempty"`
}

func (typ LibraryType) String() string {
	if typ.ArrayLength != 0 {
		return fmt.Sprintf("%s[%d]", typ.C, typ.ArrayLength)
	}
	return typ.C
}

type LibraryRecord struct {
	Tag            string         `json:"tag"`
	SizeBytes      uint64         `json:"sizeBytes"`
	AlignmentBytes uint64         `json:"alignmentBytes"`
	Fields         []LibraryField `json:"fields"`
}

type LibraryField struct {
	Name        string      `json:"name"`
	Type        LibraryType `json:"type"`
	OffsetBytes uint64      `json:"offsetBytes"`
}

var libraryIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func ReadLibraryInterface(r io.Reader) (LibraryInterface, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxLibraryInterfaceBytes+1))
	if err != nil {
		return LibraryInterface{}, err
	}
	if len(data) > MaxLibraryInterfaceBytes {
		return LibraryInterface{}, fmt.Errorf("C library interface exceeds %d bytes", MaxLibraryInterfaceBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var report LibraryInterface
	if err := decoder.Decode(&report); err != nil {
		return LibraryInterface{}, fmt.Errorf("decode C library interface: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return LibraryInterface{}, fmt.Errorf("unexpected data after C library interface")
	}
	if err := report.validate(); err != nil {
		return LibraryInterface{}, err
	}
	return report, nil
}

func (report LibraryInterface) validate() error {
	if report.Schema != LibraryInterfaceSchema {
		return fmt.Errorf("unsupported C library interface schema %q", report.Schema)
	}
	arm64 := report.Target == target.AArch64LinuxGNU || report.Target == target.AArch64AppleDarwin
	if report.Target != target.X8664LinuxGNU && report.Target != target.X8664WindowsMSVC && !arm64 {
		return fmt.Errorf("unsupported C library interface target %q", report.Target)
	}
	if arm64 && report.ABI != StaticLibraryABI1 {
		return fmt.Errorf("ARM64 C library requires ABI v1")
	}
	switch report.ABI {
	case StaticLibraryABI1, StaticLibraryABI2, StaticLibraryABI3, StaticLibraryABI4:
	default:
		return fmt.Errorf("unsupported C static library ABI %q", report.ABI)
	}
	if report.Records == nil || len(report.Functions) == 0 {
		return fmt.Errorf("C library interface requires records and at least one function")
	}
	tags := make(map[string]bool, len(report.Records))
	for _, record := range report.Records {
		if arm64 && record.SizeBytes > 16 {
			return fmt.Errorf("ARM64 C ABI requires flat integer records of at most 16 bytes")
		}
		if !libraryIdentifier.MatchString(record.Tag) || tags[record.Tag] || len(record.Fields) == 0 ||
			record.SizeBytes == 0 || record.AlignmentBytes == 0 || record.AlignmentBytes > 8 ||
			record.AlignmentBytes&(record.AlignmentBytes-1) != 0 || record.SizeBytes%record.AlignmentBytes != 0 {
			return fmt.Errorf("invalid or duplicate C record %q", record.Tag)
		}
		tags[record.Tag] = true
	}
	for _, record := range report.Records {
		fields := make(map[string]bool, len(record.Fields))
		for index, field := range record.Fields {
			if !libraryIdentifier.MatchString(field.Name) || fields[field.Name] || field.OffsetBytes >= record.SizeBytes ||
				(index == 0 && field.OffsetBytes != 0) ||
				(index != 0 && record.Fields[index-1].OffsetBytes >= field.OffsetBytes) ||
				!validLibraryType(field.Type, tags, report.ABI) {
				return fmt.Errorf("invalid or duplicate C field %q in record %q", field.Name, record.Tag)
			}
			if arm64 && (field.Type.ArrayLength != 0 || strings.HasPrefix(field.Type.C, "struct ")) {
				return fmt.Errorf("ARM64 C record %q field %q must be a fixed-width integer", record.Tag, field.Name)
			}
			fields[field.Name] = true
		}
	}
	symbols := make(map[string]bool, len(report.Functions))
	for _, function := range report.Functions {
		suffix, exported := strings.CutPrefix(function.Symbol, "fairy_")
		if !exported || suffix == "" || !libraryIdentifier.MatchString(function.Symbol) ||
			symbols[function.Symbol] || function.Parameters == nil || !validLibraryType(function.Result, tags, "") {
			return fmt.Errorf("invalid or duplicate C export %q", function.Symbol)
		}
		for _, typ := range function.Parameters {
			if !validLibraryType(typ, tags, "") {
				return fmt.Errorf("invalid parameter type for C export %q", function.Symbol)
			}
		}
		symbols[function.Symbol] = true
	}
	return nil
}

// ValidStaticLibraryArrayField is shared by C header emission and the ABI
// report reader. Arrays are only admitted as fields of public records.
func ValidStaticLibraryArrayField(abi, element string, length uint64) bool {
	if length == 0 || length > 4096 {
		return false
	}
	switch abi {
	case StaticLibraryABI3:
		return element == "uint8_t"
	case StaticLibraryABI4:
		return element == "uint8_t" || element == "uint16_t" || element == "int32_t"
	default:
		return false
	}
}

func validLibraryType(typ LibraryType, tags map[string]bool, arrayABI string) bool {
	if typ.ArrayLength != 0 {
		return ValidStaticLibraryArrayField(arrayABI, typ.C, typ.ArrayLength)
	}
	switch typ.C {
	case "int8_t", "uint8_t", "int16_t", "uint16_t", "int32_t", "uint32_t", "int64_t", "uint64_t":
		return true
	default:
		tag, found := strings.CutPrefix(typ.C, "struct ")
		return found && tags[tag]
	}
}

type LibraryChange struct {
	Description string
	Breaking    bool
}

// CompareLibraryInterfaces compares a validated pair in baseline-to-candidate
// order. Record names and field order are part of the public C interface.
func CompareLibraryInterfaces(before, after LibraryInterface) ([]LibraryChange, error) {
	if before.Target != after.Target {
		return nil, fmt.Errorf("C library interface targets differ (%s and %s)", before.Target, after.Target)
	}
	var changes []LibraryChange
	add := func(breaking bool, format string, args ...any) {
		changes = append(changes, LibraryChange{Description: fmt.Sprintf(format, args...), Breaking: breaking})
	}
	if before.ABI != after.ABI {
		add(true, "changed ABI %s -> %s", before.ABI, after.ABI)
	}
	functions := make(map[string]LibraryFunction, len(after.Functions))
	for _, function := range after.Functions {
		functions[function.Symbol] = function
	}
	for _, old := range before.Functions {
		current, found := functions[old.Symbol]
		if !found {
			add(true, "removed function %s", old.Symbol)
		} else if old.Result != current.Result || !slices.Equal(old.Parameters, current.Parameters) {
			add(true, "changed function %s signature %s -> %s", old.Symbol, old.signature(), current.signature())
		}
		delete(functions, old.Symbol)
	}
	for symbol := range functions {
		add(false, "added function %s", symbol)
	}
	records := make(map[string]LibraryRecord, len(after.Records))
	for _, record := range after.Records {
		records[record.Tag] = record
	}
	for _, old := range before.Records {
		current, found := records[old.Tag]
		if !found {
			add(true, "removed record %s", old.Tag)
		} else {
			if old.SizeBytes != current.SizeBytes || old.AlignmentBytes != current.AlignmentBytes {
				add(true, "changed record %s size/alignment %d/%d -> %d/%d", old.Tag,
					old.SizeBytes, old.AlignmentBytes, current.SizeBytes, current.AlignmentBytes)
			}
			commonFields := min(len(old.Fields), len(current.Fields))
			for index := range commonFields {
				left, right := old.Fields[index], current.Fields[index]
				if left != right {
					add(true, "changed record %s field %d %s -> %s", old.Tag, index+1, left, right)
				}
			}
			for _, field := range old.Fields[commonFields:] {
				add(true, "removed record %s field %s", old.Tag, field)
			}
			for _, field := range current.Fields[commonFields:] {
				add(true, "added record %s field %s", old.Tag, field)
			}
		}
		delete(records, old.Tag)
	}
	for tag := range records {
		add(false, "added record %s", tag)
	}
	slices.SortFunc(changes, func(a, b LibraryChange) int { return strings.Compare(a.Description, b.Description) })
	return changes, nil
}

func (function LibraryFunction) signature() string {
	if len(function.Parameters) == 0 {
		return fmt.Sprintf("%s (void)", function.Result)
	}
	parameters := make([]string, len(function.Parameters))
	for index, typ := range function.Parameters {
		parameters[index] = typ.String()
	}
	return fmt.Sprintf("%s (%s)", function.Result, strings.Join(parameters, ", "))
}

func (field LibraryField) String() string {
	return fmt.Sprintf("%s %s @%d", field.Type, field.Name, field.OffsetBytes)
}
