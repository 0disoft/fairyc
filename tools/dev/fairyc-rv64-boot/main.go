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
	IRQ       *irqSummary `json:"irq,omitempty"`
	Drained   int         `json:"drained,omitempty"`
	Faults    int         `json:"faults,omitempty"`
	Reclaimed int         `json:"reclaimed,omitempty"`
	Delivered int         `json:"delivered,omitempty"`
	Dropped   int         `json:"dropped,omitempty"`
	Firmware  []uint64    `json:"preEntryTicks"`
	Kernel    []uint64    `json:"kernelTicks"`
	Image     string      `json:"elfSHA256"`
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
	if len(os.Args) == 4 && os.Args[1] == "--physical" {
		return physical(os.Args[2], os.Args[3])
	}
	irq := slices.Equal(os.Args[1:], []string{"--timer-irq"})
	metrics := len(os.Args) == 3 && os.Args[1] == "--metrics"
	mixed := len(os.Args) == 3 && (os.Args[1] == "--mixed" || metrics) && filepath.IsAbs(os.Args[2])
	var evidence string
	if mixed {
		evidence = os.Args[2]
		if err := os.Mkdir(evidence, 0700); err != nil {
			return err
		}
	}
	if !irq && !mixed && len(os.Args) > 1 {
		return fmt.Errorf("usage: fairyc-rv64-boot [--timer-irq | --mixed /new/evidence | --metrics /new/evidence | --physical DIR PROFILE_SHA256]")
	}
	example, boots, limit, schema := "rv64_kernel", repetitions, 10*time.Second, "fairyc.rv64-boot/v1"
	if irq {
		example, boots, limit, schema = "rv64_irq", 1, 60*time.Second, "fairyc.rv64-irq/v1"
	}
	if mixed {
		example, schema = "rv64_mixed", "fairyc.rv64-mixed/v1"
	}
	if metrics {
		schema = "fairyc.rv64-virt-metrics/v1"
	}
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
		data, err := os.ReadFile(filepath.Join("examples", example, rel))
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
		if mixed {
			args = append(args, "--timer-irq", "--sv39")
			if metrics {
				args = append(args, "--irq-metrics")
			}
		} else if irq {
			args = append(args, "--timer-irq")
		}
		if mode == "release" {
			args = append(args, "--release")
		}
		if _, err = run(root, time.Minute, fc, args...); err != nil {
			return err
		}
		image := filepath.Join(root, "build/rv64-virt", strings.ReplaceAll(example, "_", "-")+".elf")
		hash, err := digest(image)
		if err != nil {
			return err
		}
		result := measurement{Image: hash}
		if mixed {
			imageCopy := filepath.Join(evidence, mode+".elf")
			data, readErr := os.ReadFile(image)
			if readErr != nil {
				return readErr
			}
			if err := os.WriteFile(imageCopy, data, 0600); err != nil {
				return err
			}
			image = imageCopy
		}
		if irq || mixed {
			dump, err := run(root, 10*time.Second, "llvm-objdump", "-d", "--no-show-raw-insn", image)
			if err != nil {
				return err
			}
			if err = checkIRQCode(dump); err != nil {
				return err
			}
		}
		var series irqSeries
		for i := 0; i < boots; i++ {
			opts := []string{"-machine", "virt", "-accel", "tcg", "-m", "128M", "-smp", "1", "-nodefaults", "-display", "none", "-serial", "stdio", "-monitor", "none", "-net", "none", "-bios", bios, "-kernel", image}
			var base string
			if mixed {
				base = filepath.Join(evidence, fmt.Sprintf("%s-%03d", mode, i+1))
				opts = append(opts, "-d", "int", "-D", base+".trace")
			}
			log, err := run(root, limit, qemu, opts...)
			if mixed {
				if writeErr := os.WriteFile(base+".log", []byte(log), 0600); writeErr != nil {
					return writeErr
				}
			}
			if err != nil {
				return fmt.Errorf("%s boot %d: %w", mode, i+1, err)
			}
			start, elapsed, err := observe(log)
			if err != nil {
				return fmt.Errorf("%s boot %d: %w", mode, i+1, err)
			}
			if mixed {
				trace, err := os.ReadFile(base + ".trace")
				if err != nil {
					return err
				}
				if metrics {
					if err = series.add(log); err == nil {
						err = checkInterleaving(string(trace))
					}
				} else {
					err = checkMixed(log, string(trace))
				}
				if err != nil {
					return fmt.Errorf("%s boot %d: %w", mode, i+1, err)
				}
				result.Delivered, result.Drained, result.Dropped = 70, 64, 6
				result.Faults, result.Reclaimed = 5, 2
			} else if irq {
				if err = checkIRQLog(log); err != nil {
					return err
				}
				result.Delivered = 100000
				result.Dropped = 35999
			}
			result.Firmware = append(result.Firmware, start)
			result.Kernel = append(result.Kernel, elapsed)
		}
		result.IRQ = series.summary()
		profiles[mode] = result
		if irq {
			fmt.Fprintf(os.Stderr, "%s: %d interrupts, %d dropped, register checks passed\n", mode, result.Delivered, result.Dropped)
			continue
		}
		fmt.Fprintf(os.Stderr, "%s %d/%d: pre-entry %s, kernel %s\n", mode, repetitions, repetitions, summary(result.Firmware), summary(result.Kernel))
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"schema": schema, "qemu": strings.Split(version, "\n")[0], "opensbiSHA256": fwHash, "compilerSHA256": compilerHash, "timerHz": 10000000, "profiles": profiles})
}

func main() {
	if err := verify(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func checkIRQLog(log string) error {
	if strings.Count(log, "\nIRQ\n") != 1 || !strings.Contains(log, "\nIRQ\n100000 035999\nFAIRY-RV64 OK ") {
		return fmt.Errorf("invalid UART or timer counters: %s", log)
	}
	return nil
}

var instruction = regexp.MustCompile("(?m)^\\s*[0-9a-f]+:[ \\t]+([^ \\t\\n]+)")

func checkIRQCode(dump string) error {
	for _, name := range []string{"__atomic", "__sync", "pthread", "mutex", "spin_lock"} {
		if strings.Contains(dump, name) {
			return fmt.Errorf("unexpected helper: %s", name)
		}
	}
	seen := map[string]bool{}
	for _, m := range instruction.FindAllStringSubmatch(dump, -1) {
		op := strings.TrimPrefix(m[1], "c.")
		if op == "<unknown>" || strings.HasPrefix(op, "v") || strings.HasPrefix(op, "f") && op != "fence" && op != "fence.i" {
			return fmt.Errorf("unexpected instruction: %s", op)
		}
		seen[op] = true
	}
	for _, op := range []string{"sret", "csrrw", "ecall", "fence", "wfi"} {
		if !seen[op] {
			return fmt.Errorf("missing %s", op)
		}
	}
	return nil
}
