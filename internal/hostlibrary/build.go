package hostlibrary

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const linuxTarget = "x86_64-linux-gnu"

// Key keeps host libraries separate from executable and run locks.
func Key(release bool) string {
	if release {
		return linuxTarget + "/host-release"
	}
	return linuxTarget + "/host-development"
}

type Stage struct {
	Calls     int   `json:"calls"`
	ElapsedNS int64 `json:"elapsedNs"`
}
type Observation struct {
	Plan         Plan              `json:"plan"`
	Compiler     string            `json:"compilerSha256"`
	Preprocessed map[string]string `json:"preprocessed"`
	Preprocess   Stage             `json:"preprocess"`
	Compile      Stage             `json:"compile"`
	Link         Stage             `json:"link"`
	Image        string            `json:"imageSha256"`
	Lock         string            `json:"lockSha256"`
}

func (p *Project) Build(parent context.Context, release bool) ([]byte, string, error) {
	image, obs, err := p.BuildObserved(parent, release)
	return image, obs.Lock, err
}

// Run the same real link even for a dry run. Only the original v1 inputs
// enter the lock digest. Timing and presentation are never part of the key.
func (p *Project) BuildObserved(parent context.Context, release bool) ([]byte, Observation, error) {
	var obs Observation
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil, obs, fmt.Errorf("host libraries require Linux AMD64 GCC")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "fairyc-host-")
	if err != nil {
		return nil, obs, err
	}
	defer os.RemoveAll(dir)
	cc, err := exec.LookPath("gcc")
	if err != nil {
		return nil, obs, err
	}
	binary, err := os.ReadFile(cc)
	if err != nil {
		return nil, obs, err
	}
	plan, files := p.buildPlan(release)
	obs = Observation{Plan: plan, Compiler: digest(binary), Preprocessed: make(map[string]string)}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n", Key(plan.Release), obs.Compiler)
	for _, f := range plan.Inputs {
		fmt.Fprintf(h, "%s %s\n", f.Name, f.SHA256)
		if err := os.WriteFile(filepath.Join(dir, f.Name), files[f.Name], 0600); err != nil {
			return nil, obs, err
		}
	}
	run := func(stage *Stage, args []string) error {
		fmt.Fprintf(h, "%q\n", args)
		cmd := exec.CommandContext(ctx, cc, args...)
		cmd.Dir = dir
		stage.Calls++
		start := time.Now()
		log, err := cmd.CombinedOutput()
		stage.ElapsedNS += time.Since(start).Nanoseconds()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("host library %s: %w: %s", args[len(args)-1], err, log)
		}
		return nil
	}
	for _, unit := range plan.Units {
		if err := run(&obs.Preprocess, unit.Preprocess); err != nil {
			return nil, obs, err
		}
		b, err := os.ReadFile(filepath.Join(dir, unit.Preprocess[len(unit.Preprocess)-1]))
		if err != nil {
			return nil, obs, err
		}
		obs.Preprocessed[unit.Source] = digest(b)
		fmt.Fprintln(h, obs.Preprocessed[unit.Source])
		if err := run(&obs.Compile, unit.Compile); err != nil {
			return nil, obs, err
		}
	}
	if err := run(&obs.Link, plan.Link); err != nil {
		return nil, obs, err
	}
	image, err := os.ReadFile(filepath.Join(dir, plan.Link[len(plan.Link)-1]))
	if err != nil {
		return nil, obs, err
	}
	h.Write(image)
	obs.Lock = fmt.Sprintf("%x", h.Sum(nil))
	obs.Image = digest(image)
	return image, obs, nil
}
