package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func trainingHash(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), e
}

// Use the original Clang dependency enumerator for C projects and the
// Python canonicalizer for older reports with unsorted plan files.
func verifyLocalTraining(root, exe string) (bool, error) {
	if _, e := os.Stat(filepath.Join(root, "fairy.linux.json")); !os.IsNotExist(e) {
		return false, nil
	}
	dir := filepath.Join(root, trainingDir)
	r, e := loadTraining(root)
	if e != nil {
		return true, e
	}
	plan, e := os.ReadFile(filepath.Join(dir, "plan.json"))
	if e != nil {
		return true, e
	}
	if fmt.Sprintf("%x", sha256.Sum256(plan)) != r.PlanSHA256 {
		return false, nil
	}
	var p struct{ Dependencies []string }
	if e = json.Unmarshal(plan, &p); e != nil {
		return true, e
	}
	var version bytes.Buffer
	runVersion(&version, io.Discard)
	clang, e := exec.LookPath("clang")
	if e != nil {
		return true, e
	}
	cpu, e := os.ReadFile("/proc/cpuinfo")
	if e != nil {
		return true, e
	}
	var lines []string
	for _, l := range strings.Split(string(cpu), "\n") {
		if strings.HasPrefix(l, "model name") || strings.HasPrefix(l, "flags") || strings.HasPrefix(l, "microcode") {
			lines = append(lines, l)
		}
	}
	slices.Sort(lines)
	if !slices.Equal(slices.Compact(lines), r.CPU) || version.String() != r.Compiler || r.Target != "x86_64-linux-gnu" || r.Schema != "fairyc.training/v1" {
		return true, fmt.Errorf("training inputs changed: platform or compiler")
	}
	for _, item := range [][2]string{{clang, r.Clang}, {exe, r.CompilerSHA256}, {filepath.Join(dir, "train.profdata"), r.ProfileSHA256}} {
		sum, err := trainingHash(item[0])
		if err != nil {
			return true, err
		}
		if sum != item[1] {
			return true, fmt.Errorf("training inputs changed: %s", item[0])
		}
	}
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
		ext := filepath.Ext(path)
		if strings.HasPrefix(d.Name(), "fairy.") || ext == ".fy" || ext == ".h" || ext == ".c" || ext == ".S" {
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			paths[name] = true
		}
		return nil
	})
	if e != nil {
		return true, e
	}
	for _, n := range p.Dependencies {
		paths[n] = true
	}
	if len(paths) != len(r.Sources) {
		return true, fmt.Errorf("training inputs changed: sources")
	}
	for n := range paths {
		path := n
		if !filepath.IsAbs(n) {
			path = filepath.Join(root, n)
		}
		sum, err := trainingHash(path)
		if err != nil {
			return true, err
		}
		if sum != r.Sources[n] {
			return true, fmt.Errorf("training inputs changed: %s", n)
		}
	}
	return true, nil
}
