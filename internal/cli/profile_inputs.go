package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/linuxbuild"
)

func trainingInputs(ctx context.Context, root, exe, plan string) (map[string]any, error) {
	data, e := os.ReadFile(plan)
	if e != nil {
		return nil, e
	}
	var spec struct{ Dependencies []string }
	if e = json.Unmarshal(data, &spec); e != nil {
		return nil, e
	}
	clang, e := exec.LookPath("clang")
	if e != nil {
		return nil, e
	}
	var version bytes.Buffer
	runVersion(&version, io.Discard)
	out := map[string]any{"target": "x86_64-linux-gnu", "compiler": version.String()}
	for key, path := range map[string]string{"clang": clang, "compilerSHA256": exe, "planSHA256": plan} {
		sum, e := trainingHash(path)
		if e != nil {
			return nil, e
		}
		out[key] = sum
	}
	cpu, e := os.ReadFile("/proc/cpuinfo")
	if e != nil {
		return nil, e
	}
	lines := []string{}
	for _, l := range strings.Split(string(cpu), "\n") {
		if strings.HasPrefix(l, "model name") || strings.HasPrefix(l, "flags") || strings.HasPrefix(l, "microcode") {
			lines = append(lines, l)
		}
	}
	slices.Sort(lines)
	out["cpu"] = slices.Compact(lines)
	paths := map[string]bool{}
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == ".git" || d.Name() == "build") {
				return fs.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".fy", ".c", ".h", ".S":
		default:
			if !strings.HasPrefix(d.Name(), "fairy.") {
				return nil
			}
		}
		n, err := filepath.Rel(root, path)
		if err == nil {
			paths[n] = true
		}
		return err
	})
	if e != nil {
		return nil, e
	}
	project, e := linuxbuild.Load(root)
	if e != nil {
		return nil, e
	}
	if project != nil {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		for _, src := range project.CInputs {
			cmd := exec.CommandContext(ctx, clang, "-std=c11", "-O3", "-march=x86-64", "-I", ".", "-M", "-MT", "input", "--", src.Name)
			cmd.Dir = root
			dep, e := cmd.Output()
			if e != nil {
				if ctx.Err() != nil {
					return nil, fmt.Errorf("clang dependencies for %s: %w", src.Name, ctx.Err())
				}
				var exit *exec.ExitError
				if errors.As(e, &exit) {
					if message := strings.TrimSpace(string(exit.Stderr)); message != "" {
						return nil, fmt.Errorf("clang dependencies for %s: %w: %s", src.Name, e, message)
					}
				}
				return nil, fmt.Errorf("clang dependencies for %s: %w", src.Name, e)
			}
			list, ok := strings.CutPrefix(strings.ReplaceAll(string(dep), "\\\n", " "), "input:")
			if !ok || strings.ContainsAny(list, "\\$") {
				return nil, fmt.Errorf("unsupported profile dependency report")
			}
			for _, n := range strings.Fields(list) {
				paths[filepath.Clean(n)] = true
			}
		}
	}
	for _, n := range spec.Dependencies {
		paths[n] = true
	}
	inputs := map[string]string{}
	for n := range paths {
		path := n
		if !filepath.IsAbs(n) {
			path = filepath.Join(root, n)
		}
		sum, e := trainingHash(path)
		if e != nil {
			return nil, e
		}
		inputs[n] = sum
	}
	out["sources"] = inputs
	return out, nil
}

func reportTrainingInputs(ctx context.Context, root, name string, out, stderr io.Writer) int {
	exe, e := os.Executable()
	if e != nil {
		return buildFailure(stderr, e)
	}
	data, e := trainingInputs(ctx, root, exe, filepath.Join(root, name))
	if e != nil {
		return buildFailure(stderr, e)
	}
	if json.NewEncoder(out).Encode(data) != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
