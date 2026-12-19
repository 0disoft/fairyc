package cdriver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/lexer"
)

type cDecl struct {
	Value                            json.RawMessage
	ID                               string
	OwnedTagDecl                     *struct{ ID string }
	TagUsed                          string
	Kind, Name, StorageClass         string
	Variadic, IsImplicit, IsBitfield bool
	Type                             struct{ QualType, DesugaredQualType string }
	Loc                              struct{ IncludedFrom, ExpansionLoc *struct{} }
	Range                            struct {
		Begin, End struct {
			Offset       int
			ExpansionLoc *struct{}
		}
	}
	Inner []cDecl
}

var bindingName = regexp.MustCompile("^[A-Za-z_][A-Za-z_0-9]*$").MatchString

var bindingKeywords, _ = lexer.EditorVocabulary()

// C-only names (such as opaque pointee tags) need not be Fairy identifiers.
func fairyBindingName(name string) bool {
	_, reserved := slices.BinarySearch(bindingKeywords, name)
	return !reserved && bindingName(name)
}

func (d cDecl) macro() bool {
	return d.Loc.ExpansionLoc != nil || d.Range.Begin.ExpansionLoc != nil || d.Range.End.ExpansionLoc != nil
}
func (d cDecl) unsupportedFunction() bool {
	if d.macro() || d.Variadic || d.StorageClass == "static" || strings.Contains(d.Type.QualType, "__attribute__") {
		return true
	}
	for _, p := range d.Inner {
		if p.Kind != "ParmVarDecl" || p.macro() || len(p.Inner) != 0 {
			return true
		}
	}
	return false
}

func clangHeader(ctx context.Context, path, triple string, flags ...string) (*exec.Cmd, error) {
	a, err := headerABI(triple, cDecl{})
	if err != nil {
		return nil, err
	}
	args := []string{"-x", "c", "-std=c11", "-fsyntax-only", "-Werror=ignored-attributes"}
	if triple != "" || runtime.GOOS == "windows" {
		args = append(args, "--target="+string(a.id))
	}
	args = append(args, flags...)
	cmd := exec.CommandContext(ctx, "clang", append(args, "--", path)...)
	if runtime.GOOS == "windows" && triple == "" {
		tc, err := ResolveWindowsHostMSVC()
		if err != nil {
			return nil, err
		}
		cmd.Env = tc.Environment
	}
	return cmd, nil
}
func readHeader(ctx context.Context, path string) (cDecl, error) {
	return readHeaderTarget(ctx, path, "")
}
func readHeaderTarget(ctx context.Context, path, target string) (cDecl, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd, err := clangHeader(ctx, path, target, "-Xclang", "-ast-dump=json")
	if err != nil {
		return cDecl{}, err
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
	abi, err := headerABI("", unit)
	if err != nil {
		return "", nil, err
	}
	types := abi.types
	records := map[string]bool{}
	layouts, err := recordLayouts(ctx, path, "")
	if err != nil {
		return "", nil, err
	}
	var order, review []string
	declarations := map[string]string{}
	// C tags and functions occupy separate namespaces. Only decide conflicts
	// once both declarations have passed their individual eligibility checks.
	add := func(name, src string) {
		if _, ok := declarations[name]; ok {
			review = append(review, name)
			declarations[name] = ""
			return
		}
		order = append(order, name)
		declarations[name] = src
	}
	seen := map[string]bool{}
	for _, d := range unit.Inner {
		if d.IsImplicit || d.Loc.IncludedFrom != nil || !bindingName(d.Name) {
			continue
		}
		if d.Kind == "RecordDecl" && len(d.Inner) > 0 {
			layout, ok := abi.record(d)
			actual := layouts[d.Name]
			src := abi.reviewCandidate(d)
			if !ok || src == "" || layout.Size != actual.Size || layout.Alignment != actual.Alignment || !slices.Equal(layout.Fields, actual.Fields) {
				review = append(review, d.Name)
				continue
			}
			records[d.Name] = true
			add(d.Name, src)
			continue
		}
		if d.Kind != "FunctionDecl" || seen[d.Name] {
			continue
		}
		ret, params, ok := strings.Cut(d.Type.QualType, " (")
		ok = ok && fairyBindingName(d.Name) && !d.unsupportedFunction() && (ret == "void" || types[ret] != "") && params != ")" && strings.HasSuffix(params, ")")
		var args []string
		for i, p := range d.Inner {
			if p.Kind != "ParmVarDecl" || abi.resolve(p) == "" {
				ok = false
				break
			}
			args = append(args, fmt.Sprintf("arg%d: %s", i, abi.resolve(p)))
		}
		if !ok {
			review = append(review, d.Name)
			continue
		}
		seen[d.Name] = true
		src := fmt.Sprintf("extern C %s(%s)", d.Name, strings.Join(args, ", "))
		if ret != "void" {
			src += " -> " + types[ret]
		}
		add(d.Name, src)
	}
	var out strings.Builder
	for _, name := range order {
		if declarations[name] == "" {
			delete(seen, name)
			delete(records, name)
			continue
		}
		out.WriteString(declarations[name])
		out.WriteByte('\n')
	}
	if out.Len() != 0 {
		if err := abi.verify(ctx, path, unit, seen, records); err != nil {
			return "", nil, err
		}
	}
	return out.String(), review, nil
}
