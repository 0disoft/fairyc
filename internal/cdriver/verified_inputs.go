package cdriver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/nativeinput"
)

type verifiedNativeInputs struct {
	local     string
	workspace string
	system    []string
	header    string
}

func stageVerifiedNativeInputs(directory, workspace, header string, closure *nativeinput.Closure, system []string) (*verifiedNativeInputs, error) {
	inputs := &verifiedNativeInputs{local: filepath.Join(directory, "verified-inputs")}
	var err error
	inputs.workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return nil, err
	}
	if err := os.Mkdir(inputs.local, 0o700); err != nil {
		return nil, err
	}
	for _, file := range closure.Files {
		name := filepath.Join(inputs.local, filepath.FromSlash(file.Name))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(name, file.Data, 0o600); err != nil {
			return nil, err
		}
	}
	inputs.local, err = filepath.EvalSymlinks(inputs.local)
	if err != nil {
		return nil, err
	}
	inputs.header, err = filepath.EvalSymlinks(filepath.Join(directory, header))
	if err != nil {
		return nil, err
	}
	for _, dir := range system {
		if !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("verified native build requires absolute toolchain include directories")
		}
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, err
		}
		if withinNativeRoot(inputs.workspace, dir) {
			return nil, fmt.Errorf("toolchain include directory %q is inside the project", dir)
		}
		inputs.system = append(inputs.system, dir)
	}
	return inputs, nil
}

func withinNativeRoot(root, name string) bool {
	relative, err := filepath.Rel(root, name)
	return err == nil && filepath.IsLocal(relative)
}

func (inputs *verifiedNativeInputs) checkHeaders(directory string, includes []string) error {
	for _, name := range includes {
		resolved := name
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(directory, name)
		}
		resolved, err := filepath.EvalSymlinks(resolved)
		if err != nil {
			return fmt.Errorf("resolve reported header %q: %w", name, err)
		}
		relative, _ := filepath.Rel(inputs.header, resolved)
		if withinNativeRoot(inputs.local, resolved) || relative == "." {
			continue
		}
		if withinNativeRoot(inputs.workspace, resolved) || !slices.ContainsFunc(inputs.system, func(root string) bool {
			return withinNativeRoot(root, resolved)
		}) {
			return fmt.Errorf("undeclared native header %q", name)
		}
	}
	return nil
}

func nativeDependencyReport(file string) ([]byte, error) {
	const maxReport = 1 << 20
	report, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("read verified native dependency report: %w", err)
	}
	defer report.Close()
	data, err := io.ReadAll(io.LimitReader(report, maxReport+1))
	if err != nil || len(data) == 0 || len(data) > maxReport {
		return nil, fmt.Errorf("invalid or oversized native dependency report %q", filepath.Base(file))
	}
	return data, nil
}

func readMSVCReport(report, source string) ([]string, error) {
	data, err := nativeDependencyReport(report)
	if err != nil {
		return nil, err
	}
	var document struct {
		Version string
		Data    struct {
			Source                               string
			Includes                             []string
			ImportedModules, ImportedHeaderUnits []json.RawMessage
		}
	}
	err = json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &document)
	var reason string
	switch {
	case err != nil:
		reason = "malformed JSON"
	case document.Version == "":
		reason = "missing version"
	case document.Data.Includes == nil:
		reason = "missing include list"
	case !strings.EqualFold(filepath.Clean(document.Data.Source), source):
		reason = "source path mismatch"
	case len(document.Data.ImportedModules)+len(document.Data.ImportedHeaderUnits) != 0:
		reason = "unexpected imported modules or header units"
	default:
		return document.Data.Includes, nil
	}
	return nil, fmt.Errorf("invalid MSVC native dependency report for %q: %s", filepath.Base(source), reason)
}

func (inputs *verifiedNativeInputs) checkGNUReport(report, directory, source string) error {
	data, err := nativeDependencyReport(report)
	if err != nil {
		return err
	}
	target, found := strings.CutPrefix(string(data), "fairy:")
	if !found {
		return fmt.Errorf("invalid GNU native dependency report target")
	}
	var names []string
	var token strings.Builder
	flush := func() {
		if token.Len() != 0 {
			names = append(names, token.String())
			token.Reset()
		}
	}
	for len(target) != 0 {
		char := target[0]
		target = target[1:]
		switch {
		case char == '\\' && len(target) != 0:
			if target[0] != '\n' {
				token.WriteByte(target[0])
			} else {
				flush()
			}
			target = target[1:]
		case char == '$' && strings.HasPrefix(target, "$"):
			token.WriteByte(char)
			target = target[1:]
		case char == ' ' || char == '\t' || char == '\n':
			flush()
		default:
			token.WriteByte(char)
		}
	}
	flush()
	if len(names) == 0 || names[0] != source {
		return fmt.Errorf("invalid GNU native dependency report for %q", source)
	}
	return inputs.checkHeaders(directory, names[1:])
}

func verifiedGNUEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "OBJC_INCLUDE_PATH", "DEPENDENCIES_OUTPUT", "SUNPRO_DEPENDENCIES", "GCC_EXEC_PREFIX", "COMPILER_PATH":
			return true
		}
		return false
	})
}

func verifiedGNUHeaderRoots(ctx context.Context, compiler, directory string, environment []string) ([]string, error) {
	cmd := exec.CommandContext(ctx, compiler, "-E", "-x", "c", "-", "-v")
	configureToolCancellation(cmd)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = directory
	cmd.Env = append(slices.Clone(environment), "LC_ALL=C", "LANG=C")
	cmd.Stdin = strings.NewReader("")
	var stderr boundedBuffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if runErr != nil {
		return nil, fmt.Errorf("cannot identify compiler system include paths: %w", runErr)
	}
	if stderr.truncated {
		return nil, fmt.Errorf("compiler system include paths exceeded %d output bytes", maxProcessOutput)
	}
	_, tail, ok := strings.Cut(stderr.String(), "#include <...> search starts here:\n")
	list, _, closed := strings.Cut(tail, "End of search list.")
	if !ok || !closed || strings.TrimSpace(list) == "" {
		return nil, fmt.Errorf("cannot identify compiler system include paths")
	}
	paths := strings.Split(strings.TrimSpace(list), "\n")
	for index := range paths {
		paths[index] = strings.TrimSpace(paths[index])
	}
	return paths, nil
}
