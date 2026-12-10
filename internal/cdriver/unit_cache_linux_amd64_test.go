package cdriver

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	build := func(profile Profile, unit string, value int32, reason string) Artifact {
		t.Helper()
		if err := os.WriteFile(header, []byte(fmt.Sprintf("#define VALUE %d\n", value)), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, metrics := ObserveNativeBuild(t.Context())
		image, err := tool.Build(NativeBuildOptions{Profile: profile, UnitSource: unit, RuntimeSource: support, Control: NativeBuildControl{Context: ctx}})
		if err != nil {
			t.Fatal(err)
		}
		observations := metrics.Observations()
		if got := observations.Objects["unit"]; len(got) != 1 || got[reason] != 1 {
			t.Fatalf("unit should be %s: %v", reason, got)
		}
		if reason == "hit" && (observations.Steps["compile"].Calls != 0 || observations.Steps["link"].Calls != 1) {
			t.Fatalf("warm unit compiled or skipped linking: %v", observations.Steps)
		}
		result, err := tool.Execute(image, NativeExecutionOptions{})
		if err != nil || result.ExitCode != value || result.Stdout != "" || result.Stderr != "" {
			t.Fatalf("execute: %+v, %v", result, err)
		}
		return image.Artifact
	}
	build(LowProfile, large, 41, "ineligible")
	build(OptimizedProfile, source, 41, "ineligible")
	cold := build(OptimizedProfile, large, 41, "no_record")
	warm := build(OptimizedProfile, large, 41, "hit")
	uncached, err := BuildCached(tc, OptimizedProfile, large, support)
	if err != nil || !bytes.Equal(cold.Bytes, warm.Bytes) || !bytes.Equal(uncached.Bytes, warm.Bytes) {
		t.Fatalf("images differ across cached and original GCC paths: %v", err)
	}
	build(OptimizedProfile, large, 42, "no_record")
	build(OptimizedProfile, large, 42, "hit")
	build(OptimizedProfile, large+"/* updated source */\n", 42, "no_record")
}
