package cli

import (
	"context"
	"debug/dwarf"
	"debug/elf"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSourceDebugLedger(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "examples", "packet_ledger")
	for _, name := range []string{"fairy.toml", "fairy.lock", "src/main.fy", "src/ledger.fy"} {
		writeWorkspaceFile(t, root, name, string(readSourceFixture(t, fixture, name)))
	}
	for _, args := range [][]string{{"build", "--debug", "--release"}, {"run", "--debug"}, {"build", "--debug", "--debug"}} {
		if code, _, diag := runForTest(args, root); code != ExitInvalidInvocation {
			t.Fatalf("%v: %d %s", args, code, diag)
		}
	}
	// A normal build may populate the checked MIR cache before debugging.
	prepareLockedBuildFixture(t, root)
	prepareLockedBuildFixture(t, root, "--debug")
	if code, _, diag := runForTest([]string{"build", "--locked", "--cache"}, root); code != 0 {
		t.Fatalf("ordinary build: %d %s", code, diag)
	}
	if code, _, diag := runForTest([]string{"build", "--debug", "--locked", "--cache"}, root); code != 0 {
		t.Fatalf("debug build: %d %s", code, diag)
	}
	image := filepath.Join(root, "build", "packet-ledger")
	checkLedgerLines(t, image)
	if gdb := os.Getenv("FAIRYC_GDB"); gdb != "" {
		writeWorkspaceFile(t, root, "bad.bin", "FB\x01\x00\x00")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, gdb, "-q", "-nx", "-batch", "-ex", "set disable-randomization off", "-ex", "break src/ledger.fy:8", "-ex", "run < bad.bin", "-ex", "bt", "-ex", "continue", image)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBUGINFOD_URLS=")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("GDB: %v\n%s", err, out)
		}
		for _, want := range []string{"at src/ledger.fy:8", "at src/ledger.fy:35", "at src/main.fy:19", "\n-3\n", "exited normally"} {
			if !strings.Contains(string(out), want) {
				t.Fatalf("missing %q in GDB output:\n%s", want, out)
			}
		}
	}
}

func checkLedgerLines(t *testing.T, image string) {
	t.Helper()
	f, err := elf.Open(image)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := f.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	missing := map[string]map[int]bool{"src/ledger.fy": {8: true, 35: true}, "src/main.fy": {19: true}}
	r := data.Reader()
	for {
		unit, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if unit == nil {
			break
		}
		r.SkipChildren()
		if unit.Tag != dwarf.TagCompileUnit {
			continue
		}
		lines, err := data.LineReader(unit)
		if err != nil {
			t.Fatal(err)
		}
		for lines != nil {
			var row dwarf.LineEntry
			err := lines.Next(&row)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if !row.EndSequence && row.File != nil {
				delete(missing[filepath.Clean(row.File.Name)], row.Line)
			}
		}
	}
	for path, lines := range missing {
		if len(lines) > 0 {
			t.Errorf("missing DWARF lines in %s: %v", path, lines)
		}
	}
}
