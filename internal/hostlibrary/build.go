package hostlibrary

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/0disoft/fairyc/internal/cdriver"
)

const linuxTarget = "x86_64-linux-gnu"
const windowsTarget = "x86_64-windows-msvc"

func hostTarget() string {
	if runtime.GOOS == "windows" {
		return windowsTarget
	}
	return linuxTarget
}

// Key keeps host libraries separate from executable and run locks.
func Key(release bool) string {
	if release {
		return hostTarget() + "/host-release"
	}
	return hostTarget() + "/host-development"
}

type Stage struct {
	Calls     int   `json:"calls"`
	ElapsedNS int64 `json:"elapsedNs"`
}
type CacheReport struct {
	Status  string   `json:"status"`
	Objects []string `json:"objectsReused"`
	Image   string   `json:"image"`
}
type Observation struct {
	Cache        *CacheReport      `json:"cache,omitempty"`
	Plan         Plan              `json:"plan"`
	Compiler     string            `json:"compilerSha256"`
	Preprocessed map[string]string `json:"preprocessed"`
	Preprocess   Stage             `json:"preprocess"`
	Compile      Stage             `json:"compile"`
	Link         Stage             `json:"link"`
	Image        string            `json:"imageSha256"`
	Lock         string            `json:"lockSha256"`
}

// Run the same real link even for a dry run. Only the original v1 inputs
// enter the lock digest. Timing and presentation are never part of the key.
func (p *Project) BuildObserved(parent context.Context, release bool) ([]byte, Observation, error) {
	return p.execute(parent, release, false, "")
}

// BuildCached primes the cache on preparation (no expected lock). Only
// locked builds may consume entries and still verify the final digest.
func (p *Project) BuildCached(parent context.Context, release bool, expected string) ([]byte, Observation, error) {
	return p.execute(parent, release, true, expected)
}
func (p *Project) execute(parent context.Context, release, enabled bool, expected string) ([]byte, Observation, error) {
	var obs Observation
	if (runtime.GOOS != "linux" && runtime.GOOS != "windows") || runtime.GOARCH != "amd64" {
		return nil, obs, fmt.Errorf("host libraries require Linux or Windows AMD64")
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "fairyc-host-")
	if err != nil {
		return nil, obs, err
	}
	defer os.RemoveAll(dir)
	if hostTarget() == windowsTarget {
		// Match the long paths MSVC records even when TEMP uses an 8.3 alias.
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, obs, fmt.Errorf("resolve host build directory: %w", err)
		}
		return p.buildMSVC(ctx, dir, release)
	}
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
	var cache *cdriver.HostCache
	if enabled {
		obs.Cache = &CacheReport{Objects: []string{}, Image: "bypass"}
		cache, obs.Cache.Status = cdriver.OpenHostCache(ctx, cc)
		if cache != nil {
			defer cache.Close()
		}
	}
	toolchain := cache
	var h bytes.Buffer
	fmt.Fprintf(&h, "%s\n%s\n", Key(plan.Release), obs.Compiler)
	for _, f := range plan.Inputs {
		fmt.Fprintf(&h, "%s %s\n", f.Name, f.SHA256)
		if err := os.WriteFile(filepath.Join(dir, f.Name), files[f.Name], 0600); err != nil {
			return nil, obs, err
		}
	}
	var trace []byte
	run := func(stage *Stage, args []string) error {
		cmd := exec.CommandContext(ctx, cc, args...)
		cmd.Dir = dir
		stage.Calls++
		start := time.Now()
		log, err := cmd.CombinedOutput()
		stage.ElapsedNS += time.Since(start).Nanoseconds()
		if stage == &obs.Link {
			trace = log
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("host library %s: %w: %s", args[len(args)-1], err, log)
		}
		return nil
	}
	var objects []string
	for _, unit := range plan.Units {
		fmt.Fprintf(&h, "%q\n", unit.Preprocess)
		if err := run(&obs.Preprocess, unit.Preprocess); err != nil {
			return nil, obs, err
		}
		b, err := os.ReadFile(filepath.Join(dir, unit.Preprocess[len(unit.Preprocess)-1]))
		if err != nil {
			return nil, obs, err
		}
		obs.Preprocessed[unit.Source] = digest(b)
		fmt.Fprintln(&h, obs.Preprocessed[unit.Source])

		fmt.Fprintf(&h, "%q\n", unit.Compile)
		obj := unit.Compile[len(unit.Compile)-1]
		objects = append(objects, obj)
		path := filepath.Join(dir, obj)
		// Embedded assembler may read files that preprocessing did not see.
		if cache != nil && (bytes.Contains(b, []byte(".incbin")) || bytes.Contains(b, []byte(".include")) || bytes.Contains(b, []byte("#pragma GCC pch_preprocess"))) {
			obs.Cache.Status = "untracked_inputs"
			cache = nil
		}
		if cache != nil {
			key := cache.ObjectKey(plan.Target, plan.Profile, obs.Compiler, digest(files[unit.Source]), obs.Preprocessed[unit.Source], unit.Compile)
			if expected != "" && cache.Restore(key, path) {
				obs.Cache.Objects = append(obs.Cache.Objects, unit.Source)
				continue
			}
			if err := run(&obs.Compile, unit.Compile); err != nil {
				return nil, obs, err
			}
			cache.RememberObject(key, path)
		} else if err := run(&obs.Compile, unit.Compile); err != nil {
			return nil, obs, err
		}
	}
	if p.StrictABI {
		if err := checkDefinitions(dir, objects[1:], p.imports); err != nil {
			return nil, obs, err
		}
	}
	fmt.Fprintf(&h, "%q\n", plan.Link)
	finish := func(image []byte) string {
		sum := sha256.New()
		sum.Write(h.Bytes())
		sum.Write(image)
		return fmt.Sprintf("%x", sum.Sum(nil))
	}
	prefix := sha256.Sum256(h.Bytes())
	if cache != nil && expected != "" && len(obs.Cache.Objects) == len(objects) {
		image := cache.Image(prefix, func(b []byte) bool { return finish(b) == expected })
		if image != nil {
			obs.Cache.Image = "hit"
			obs.Lock = expected
			obs.Image = digest(image)
			return image, obs, ctx.Err()
		}
	}
	args := plan.Link
	if cache != nil {
		args = append(slices.Clone(args), "-Wl,--dependency-file=link.d,--verbose")
	}
	if err := run(&obs.Link, args); err != nil {
		if cache == nil || ctx.Err() != nil {
			return nil, obs, err
		}
		// An older linker may not support dependency reporting.
		if err := run(&obs.Link, plan.Link); err != nil {
			return nil, obs, err
		}
		trace = nil
	}
	image, err := os.ReadFile(filepath.Join(dir, plan.Link[len(plan.Link)-1]))
	if err != nil {
		return nil, obs, err
	}
	obs.Lock = finish(image)
	obs.Image = digest(image)
	if toolchain != nil && !toolchain.Unchanged() {
		return nil, obs, fmt.Errorf("host toolchain changed during build")
	}
	if cache != nil {
		if (expected == "" || obs.Lock == expected) && cache.RememberImage(prefix, dir, trace, objects, image) {
			obs.Cache.Image = "stored"
		}
	}
	return image, obs, ctx.Err()
}
