package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A board operator supplies these pins before collecting serial logs.
// This reader never flashes a board or creates an approval receipt.
type boardProfile struct {
	Schema   string            `json:"schema"`
	Model    string            `json:"model"`
	Firmware string            `json:"firmwareSHA256"`
	RAM      uint64            `json:"ramStart"`
	Limit    uint64            `json:"ramEnd"`
	Timer    uint64            `json:"timerHz"`
	UART     string            `json:"uart"`
	Base     uint64            `json:"uartBase"`
	Baud     uint64            `json:"baud"`
	Images   map[string]string `json:"elfSHA256"`
}

func boardImage(path string, p boardProfile) (uint64, error) {
	f, err := elf.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if f.Machine != elf.EM_RISCV || f.Type != elf.ET_EXEC || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return 0, fmt.Errorf("expected RV64 little-endian executable")
	}
	entry := false
	for _, seg := range f.Progs {
		if seg.Type != elf.PT_LOAD {
			continue
		}
		if seg.Paddr < p.RAM || seg.Paddr >= p.Limit || seg.Memsz > p.Limit-seg.Paddr || seg.Filesz > seg.Memsz || seg.Vaddr != seg.Paddr {
			return 0, fmt.Errorf("invalid load segment for board")
		}
		if seg.Flags&elf.PF_X != 0 && f.Entry >= seg.Paddr && f.Entry-seg.Paddr < seg.Filesz {
			entry = true
		}
	}
	if !entry {
		return 0, fmt.Errorf("entry is outside executable RAM")
	}
	return f.Entry, nil
}

func boardLog(log string, p boardProfile, entry uint64) error {
	if strings.Contains(strings.ToLower(log), "qemu") || !supervisor.MatchString(log) || !strings.Contains(log, "OpenSBI v") {
		return fmt.Errorf("expected non-QEMU OpenSBI S-mode capture")
	}
	expected := map[string]string{"Platform Name": p.Model, "Platform Console Device": p.UART,
		"Domain0 Next Address": fmt.Sprintf("0x%016x", entry), "Platform Timer Device": " @ " + strconv.FormatUint(p.Timer, 10) + "Hz"}
	for line := range strings.SplitSeq(log, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		want, found := expected[key]
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		if key == "Platform Timer Device" {
			if !strings.HasSuffix(value, want) {
				return fmt.Errorf("timer mismatch")
			}
		} else if value != want {
			return fmt.Errorf("mismatched %s", key)
		}
		delete(expected, key)
	}
	if len(expected) > 0 {
		return fmt.Errorf("incomplete board identity")
	}
	return nil
}

func physical(dir, pin string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "profile.json"))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != pin {
		return fmt.Errorf("profile digest mismatch")
	}
	var p boardProfile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&p); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || p.Schema != "fairyc.rv64-physical/v1" || p.Model == "" ||
		strings.Contains(strings.ToLower(p.Model), "qemu") || p.Limit <= p.RAM ||
		p.Timer == 0 || p.UART == "" || p.Base == 0 || p.Base >= p.RAM && p.Base < p.Limit || p.Baud == 0 ||
		len(p.Images) != 2 || p.Images["development"] == p.Images["release"] {
		return fmt.Errorf("invalid physical profile")
	}
	fw := filepath.Join(dir, "firmware.bin")
	if h, e := digest(fw); e != nil || h != p.Firmware || h == fmt.Sprintf("%x", sha256.Sum256(nil)) {
		return fmt.Errorf("firmware mismatch")
	}
	seen := map[[32]byte]bool{}
	reports := map[string]any{}
	for _, mode := range []string{"development", "release"} {
		image := filepath.Join(dir, mode+".elf")
		if h, e := digest(image); e != nil || h != p.Images[mode] {
			return fmt.Errorf("%s ELF mismatch", mode)
		}
		entry, e := boardImage(image, p)
		if e != nil {
			return e
		}
		var series irqSeries
		hashes := make([]string, 0, repetitions)
		for i := 1; i <= repetitions; i++ {
			name := fmt.Sprintf("%s-%03d.log", mode, i)
			data, e := os.ReadFile(filepath.Join(dir, name))
			if e != nil {
				return e
			}
			log := strings.ReplaceAll(string(data), "\r\n", "\n")
			if err = boardLog(log, p, entry); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			key := sha256.Sum256([]byte(log))
			if seen[key] {
				return fmt.Errorf("replayed serial capture: %s", name)
			}
			seen[key] = true
			if err = series.add(log); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(data)))
		}
		reports[mode] = map[string]any{"boots": len(hashes), "irq": series.summary(), "serialSHA256": hashes}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"schema": "fairyc.rv64-serial-review/v1", "profileSHA256": pin, "board": p, "profiles": reports, "status": "requires-review"})
}
