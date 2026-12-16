package cdriver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
)

type cDecl struct {
	TagUsed                          string
	Kind, Name, StorageClass         string
	Variadic, IsImplicit, IsBitfield bool
	Type                             struct{ QualType, DesugaredQualType string }
	Loc                              struct{ IncludedFrom *struct{} }
	Inner                            []cDecl
}

// HeaderBindings emits a conservative LP64 subset. Never infer a pointer's
// ownership or emit a partial record with silently omitted fields.
func readHeader(ctx context.Context, path string) (cDecl, error) {
	return readHeaderTarget(ctx, path, "")
}
func readHeaderTarget(ctx context.Context, path, target string) (cDecl, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "clang", "-x", "c", "-std=c11", "-fsyntax-only", "-Xclang", "-ast-dump=json", "--", path)
	if target != "" {
		switch target {
		case "aarch64-linux-gnu", "riscv64-linux-gnu", "x86_64-linux-gnu":
			cmd.Args = append([]string{cmd.Args[0], "--target=" + target}, cmd.Args[1:]...)
		default:
			return cDecl{}, fmt.Errorf("unsupported C review target %q", target)
		}
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return cDecl{}, err
	}
	var diag boundedBuffer
	cmd.Stderr = &diag
	if err = cmd.Start(); err != nil {
		return cDecl{}, err
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(pipe, limit+1))
	if err != nil || len(data) > limit {
		cancel()
	}
	wait := cmd.Wait()
	if err != nil {
		return cDecl{}, err
	}
	if len(data) > limit {
		return cDecl{}, fmt.Errorf("header AST exceeds 32 MiB")
	}
	if wait != nil {
		return cDecl{}, fmt.Errorf("clang header analysis: %w %s", wait, diag.String())
	}
	var unit cDecl
	if err = json.Unmarshal(data, &unit); err != nil {
		return cDecl{}, err
	}
	return unit, nil
}

func HeaderBindings(ctx context.Context, path string) (string, []string, error) {
	unit, err := readHeader(ctx, path)
	if err != nil {
		return "", nil, err
	}
	types := map[string]string{"signed char": "i8", "unsigned char": "u8", "short": "i16", "unsigned short": "u16", "int": "i32", "unsigned int": "u32", "long": "i64", "unsigned long": "u64", "long long": "i64", "unsigned long long": "u64", "float": "f32", "double": "f64", "int32_t": "i32", "uint32_t": "u32", "int64_t": "i64", "uint64_t": "u64"}
	resolve := func(d cDecl) string {
		if t := types[d.Type.DesugaredQualType]; t != "" {
			return t
		}
		return types[d.Type.QualType]
	}
	valid := regexp.MustCompile("^[A-Za-z_][A-Za-z_0-9]*$").MatchString
	var out strings.Builder
	var review []string
	seen := map[string]bool{}
	for _, d := range unit.Inner {
		if d.IsImplicit || d.Loc.IncludedFrom != nil || !valid(d.Name) {
			continue
		}
		if d.Kind == "TypedefDecl" {
			if t := resolve(d); t != "" {
				types[d.Name] = t
			}
			continue
		}
		if d.Kind != "FunctionDecl" || seen[d.Name] {
			continue
		}
		ret, params, ok := strings.Cut(d.Type.QualType, " (")
		ok = ok && !d.Variadic && d.StorageClass != "static" && (ret == "void" || types[ret] != "") && params != ")" && strings.HasSuffix(params, ")")
		var args []string
		for i, p := range d.Inner {
			if p.Kind != "ParmVarDecl" || resolve(p) == "" {
				ok = false
				break
			}
			args = append(args, fmt.Sprintf("arg%d: %s", i, resolve(p)))
		}
		if !ok {
			review = append(review, d.Name)
			continue
		}
		seen[d.Name] = true
		fmt.Fprintf(&out, "extern C %s(%s)", d.Name, strings.Join(args, ", "))
		if ret != "void" {
			fmt.Fprintf(&out, " -> %s", types[ret])
		}
		out.WriteByte('\n')
	}
	return out.String(), review, nil
}
