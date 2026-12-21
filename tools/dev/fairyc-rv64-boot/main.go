// Command fairyc-rv64-boot exercises the checked-in kernel with a fresh
// QEMU system instance for each observation. Run from the repository root.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const repetitions = 100

var marker = regexp.MustCompile("(?m)^FAIRY-RV64 OK ([0-9a-f]{16}) ([0-9a-f]{16})$")
var supervisor = regexp.MustCompile("(?m)^Domain0 Next Mode +: S-mode$")
var timer = regexp.MustCompile("(?m)^Platform Timer Device +: .* @ 10000000Hz$")

type measurement struct {
	Firmware []uint64 `json:"preEntryTicks"`
	Kernel   []uint64 `json:"kernelTicks"`
	Image    string   `json:"elfSHA256"`
}

func run(root string, limit time.Duration, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = root
	data, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", bin, err, data)
	}
	return strings.ReplaceAll(string(data), "\r", ""), nil
}

func observe(log string) (uint64, uint64, error) {
	m := marker.FindStringSubmatch(log)
	if len(m) != 3 || strings.Count(log, "FAIRY-RV64") != 1 || !strings.Contains(log, "OpenSBI v") || !supervisor.MatchString(log) || !timer.MatchString(log) {
		return 0, 0, fmt.Errorf("invalid boot transcript: %s", log)
	}
	start, _ := strconv.ParseUint(m[1], 16, 64)
	elapsed, _ := strconv.ParseUint(m[2], 16, 64)
	if start == 0 || elapsed == 0 {
		return 0, 0, fmt.Errorf("missing timer sample")
	}
	return start, elapsed, nil
}

func digest(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func summary(ticks []uint64) string {
	v := slices.Clone(ticks)
	slices.Sort(v)
	return fmt.Sprintf("p50 %.1f us, p95 %.1f us", float64(v[49])/10, float64(v[94])/10)
}

func verify() error {
	fc := os.Getenv("FAIRYC")
	if fc == "" {
		fc = "fairyc"
	}
	fc, err := exec.LookPath(fc)
	if err != nil {
		return err
	}
	fc, err = filepath.Abs(fc)
	if err != nil {
		return err
	}
	bios := os.Getenv("OPENSBI")
	if bios == "" {
		return fmt.Errorf("set OPENSBI to the RV64 generic fw_dynamic.bin")
	}
	bios, err = filepath.Abs(bios)
	if err != nil {
		return err
	}
	fwHash, err := digest(bios)
	if err != nil {
		return err
	}
	compilerHash, err := digest(fc)
	if err != nil {
		return err
	}
	root, err := os.MkdirTemp("", "fairyc-virt-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	if err = os.Mkdir(filepath.Join(root, "src"), 0700); err != nil {
		return err
	}
	for _, rel := range []string{"fairy.toml", "src/main.fy"} {
		data, err := os.ReadFile(filepath.Join("examples/rv64_kernel", rel))
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(root, rel), data, 0600); err != nil {
			return err
		}
	}
	if _, err = run(root, time.Minute, fc, "lock"); err != nil {
		return err
	}
	qemu := "qemu-system-riscv64"
	version, err := run(root, 10*time.Second, qemu, "--version")
	if err != nil {
		return err
	}
	profiles := map[string]measurement{}
	for _, mode := range []string{"development", "release"} {
		args := []string{"experimental", "build-kernel", "--board", "rv64-virt", "--locked"}
		if mode == "release" {
			args = append(args, "--release")
		}
		if _, err = run(root, time.Minute, fc, args...); err != nil {
			return err
		}
		image := filepath.Join(root, "build/rv64-virt/rv64-kernel.elf")
		hash, err := digest(image)
		if err != nil {
			return err
		}
		result := measurement{Image: hash}
		for i := 0; i < repetitions; i++ {
			log, err := run(root, 10*time.Second, qemu, "-machine", "virt", "-accel", "tcg", "-m", "128M", "-smp", "1", "-nodefaults", "-display", "none", "-serial", "stdio", "-monitor", "none", "-net", "none", "-bios", bios, "-kernel", image)
			if err != nil {
				return fmt.Errorf("%s boot %d: %w", mode, i+1, err)
			}
			start, elapsed, err := observe(log)
			if err != nil {
				return fmt.Errorf("%s boot %d: %w", mode, i+1, err)
			}
			result.Firmware = append(result.Firmware, start)
			result.Kernel = append(result.Kernel, elapsed)
		}
		profiles[mode] = result
		fmt.Fprintf(os.Stderr, "%s %d/%d: pre-entry %s, kernel %s\n", mode, repetitions, repetitions, summary(result.Firmware), summary(result.Kernel))
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"schema": "fairyc.rv64-boot/v1", "qemu": strings.Split(version, "\n")[0], "opensbiSHA256": fwHash, "compilerSHA256": compilerHash, "timerHz": 10000000, "profiles": profiles})
}

func main() {
	if err := verify(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
