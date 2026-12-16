package cdriver

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Clang's simple record layout uses bits, including bit-field offsets.
type recordABI struct {
	Size      int   `json:"sizeBits"`
	Alignment int   `json:"alignmentBits"`
	Fields    []int `json:"offsetBits"`
}

var recordDump = regexp.MustCompile(`Type: struct ([a-zA-Z_][a-zA-Z_0-9]*)\s+Layout: <ASTRecordLayout\s+Size:([0-9]+)\s+DataSize:[0-9]+\s+Alignment:([0-9]+)\s+FieldOffsets: \[([0-9, ]*)\]`)

func recordLayouts(ctx context.Context, path, target string) (map[string]recordABI, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	args := []string{"-x", "c", "-std=c11", "-fsyntax-only", "-Xclang", "-fdump-record-layouts-complete", "-Xclang", "-fdump-record-layouts-simple"}
	if target != "" {
		args = append(args, "--target="+target)
	}
	cmd := exec.CommandContext(ctx, "clang", append(args, "--", path)...)
	var out boundedBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("record layout: %w", err)
	}
	result := map[string]recordABI{}
	for _, r := range recordDump.FindAllStringSubmatch(out.String(), -1) {
		var a recordABI
		a.Size, _ = strconv.Atoi(r[2])
		a.Alignment, _ = strconv.Atoi(r[3])
		for _, n := range strings.FieldsFunc(r[4], func(c rune) bool { return c == ',' || c == ' ' }) {
			v, err := strconv.Atoi(n)
			if err != nil {
				return nil, err
			}
			a.Fields = append(a.Fields, v)
		}
		result[r[1]] = a
	}
	return result, nil
}

// Normalize typedefs without erasing pointee identity or qualifiers.
func cSignatures(unit cDecl) map[string]string {
	aliases := map[string]string{"int32_t": "int"}
	for _, d := range unit.Inner {
		if d.Kind == "TypedefDecl" {
			typ := d.Type.DesugaredQualType
			if typ == "" {
				typ = d.Type.QualType
			}
			aliases[d.Name] = typ
		}
	}
	norm := func(s string) string {
		for n := 0; n < 16; n++ {
			base := strings.TrimSpace(strings.TrimRight(s, "*"))
			next := aliases[base]
			if next == "" || base == next {
				break
			}
			s = next + s[len(base):]
		}
		return strings.Join(strings.Fields(s), " ")
	}
	result := map[string]string{}
	for _, d := range unit.Inner {
		if d.Kind != "FunctionDecl" || d.IsImplicit || d.Loc.IncludedFrom != nil || d.Variadic || d.StorageClass == "static" {
			continue
		}
		ret, params, ok := strings.Cut(d.Type.QualType, "(")
		if !ok || params == ")" || !strings.HasSuffix(params, ")") {
			continue
		}
		ret = norm(strings.TrimSpace(ret))
		var args []string
		for _, p := range d.Inner {
			if p.Kind != "ParmVarDecl" {
				ok = false
				break
			}
			args = append(args, norm(p.Type.QualType))
		}
		if !ok {
			continue
		}
		if len(args) == 0 {
			args = []string{"void"}
		}
		if !strings.HasSuffix(ret, "*") {
			ret += " "
		}
		result[d.Name] = ret + "(" + strings.Join(args, ", ") + ")"
	}
	return result
}
