package cdriver

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/target"
)

func TestLinuxGeneratedUnitCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	tc, err := Resolve(target.X8664LinuxGNU, "gcc")
	if err != nil {
		t.Fatal(err)
	}
	if !systemGCCSnapshot(tc, os.Environ()) {
		t.Skip("cache admission requires the system GCC driver")
	}
	dir := t.TempDir()
	header := filepath.Join(dir, "value.h")
	source := fmt.Sprintf("#include %q\nint main(void) { return VALUE; }\n", header)
	large := source + strings.Repeat("/* keep the test in the large generated-unit lane */\n", 3000)
	const support = "int fairyc_test_support(void) { return 0; }\n"
	tool := linuxNativeToolchain{tc}
	build := func(profile Profile, unit string, value int32, control NativeBuildControl, reason string) Artifact {
		t.Helper()
		if err := os.WriteFile(header, []byte(fmt.Sprintf("#define VALUE %d\n", value)), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, metrics := ObserveNativeBuild(t.Context())
		control.Context = ctx
		image, err := tool.Build(NativeBuildOptions{Profile: profile, UnitSource: unit, RuntimeSource: support, Control: control})
		if err != nil {
			t.Fatal(err)
		}
		observations := metrics.Observations()
		if got := observations.Objects["unit"]; len(got) != 1 || got[reason] != 1 {
			t.Fatalf("unit should be %s: %v", reason, got)
		}
		wantCompiles := 0
		if control.explicitLimits() {
			wantCompiles = 1 // The explicit path compiles the runtime object.
		}
		if reason == "hit" && (observations.Steps["compile"].Calls != wantCompiles || observations.Steps["link"].Calls != 1) {
			t.Fatalf("unexpected compile/link work on a unit hit: %v", observations.Steps)
		}
		result, err := tool.Execute(image, NativeExecutionOptions{})
		if err != nil || result.ExitCode != value || result.Stdout != "" || result.Stderr != "" {
			t.Fatalf("execute: %+v, %v", result, err)
		}
		return image.Artifact
	}
	defaults := NativeBuildControl{}
	limited := NativeBuildControl{CompileTimeout: 30 * time.Second, LinkTimeout: 15 * time.Second}
	build(LowProfile, large, 41, defaults, "ineligible")
	build(OptimizedProfile, source, 41, defaults, "ineligible")
	build(OptimizedProfile, source, 41, limited, "ineligible")
	cold := build(OptimizedProfile, large, 41, defaults, "no_record")
	warm := build(OptimizedProfile, large, 41, defaults, "hit")
	build(OptimizedProfile, large, 41, limited, "hit")
	uncached, err := BuildCached(tc, OptimizedProfile, large, support)
	if err != nil || !bytes.Equal(cold.Bytes, warm.Bytes) || !bytes.Equal(uncached.Bytes, warm.Bytes) {
		t.Fatalf("images differ across cached and original GCC paths: %v", err)
	}
	build(OptimizedProfile, large, 42, limited, "no_record")
	build(OptimizedProfile, large, 42, defaults, "hit")
	build(OptimizedProfile, large+"/* updated source */\n", 42, limited, "no_record")
}
