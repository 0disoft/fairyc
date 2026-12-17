package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsGUIMouseTarget(t *testing.T) {
	if os.Getenv("FAIRYC_RUN_DESKTOP_INTEGRATION") != "1" {
		t.Skip("set FAIRYC_RUN_DESKTOP_INTEGRATION=1 on an idle interactive Windows desktop")
	}
	root := windowsGUIExample(t)
	if code, out, diag := runForTest([]string{"build", "--release"}, root); code != 0 || diag != "" {
		t.Fatalf("build mouse target: %d %s %s", code, out, diag)
	}
	for _, scenario := range []struct{ name, from, to, failure string }{
		{"targeted", "", "", ""},
		{"untargeted-press", "pointer(x, y, 0xc003, token)", "pointer(x, y, 2, token)", "native press hit"},
		{"untargeted-release", "pointer(x, y, 0xc005, token)", "pointer(x, y, 4, token)", "GUI reply timed out"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir := t.TempDir()
			controller := filepath.Join(dir, "controller.exe")
			args := []string{"build", "-o", controller}
			if scenario.from != "" {
				path, err := filepath.Abs("../../examples/win32_minimal/check/mouse_windows_amd64.go")
				if err != nil {
					t.Fatal(err)
				}
				source, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				broken := strings.Replace(string(source), scenario.from, scenario.to, 1)
				if broken == string(source) {
					t.Fatal("missing targeted mouse input mutation")
				}
				replace := filepath.Join(dir, "replacement.go")
				if err := os.WriteFile(replace, []byte(broken), 0600); err != nil {
					t.Fatal(err)
				}
				data, err := json.Marshal(map[string]any{"Replace": map[string]string{path: replace}})
				if err != nil {
					t.Fatal(err)
				}
				overlay := filepath.Join(dir, "overlay.json")
				if err := os.WriteFile(overlay, data, 0600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "-overlay", overlay)
			}
			if b, err := exec.CommandContext(t.Context(), "go", append(args, "../../examples/win32_minimal/check")...).CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, b)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, controller, "control", "--mouse-target", "--exe", filepath.Join(root, "build/win32-minimal.exe")).CombinedOutput()
			var report struct {
				OK            bool
				Verification  string
				Perturbations []string
				Error         string
			}
			if decode := json.Unmarshal(out, &report); decode != nil {
				t.Fatalf("invalid mouse observation: %v %s", decode, out)
			}
			if scenario.failure == "" {
				if err != nil || !report.OK || report.Verification != "win32-mouse-target" || len(report.Perturbations) != 2 {
					t.Fatalf("atomic target must survive cursor perturbations: %v %s", err, out)
				}
			} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || report.OK || !strings.Contains(report.Error, scenario.failure) {
				t.Fatalf("untargeted input must expose cursor race: %v %s", err, out)
			}
		})
	}
}
