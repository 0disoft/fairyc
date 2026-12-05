package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/candidatebuild"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/cruntime"
)

func installGenericCLIPacketCapture(t *testing.T, image string) {
	t.Helper()
	installGenericCLIPacketCaptureWithCompiler(t, image, "")
}

// Record the fresh packet sent to the companion and select the GNU compiler for
// the Linux replay. The observer image is a separate test-only consumer.
func installGenericCLIPacketCaptureWithCompiler(t *testing.T, image, compiler string) {
	t.Helper()
	dir := filepath.Dir(image)
	name := "fairyc-candidate-build.exe"
	proxy := filepath.Join(dir, name)
	real := filepath.Join(t.TempDir(), name)
	if compiler != "" {
		proxy = filepath.Join(dir, "fairyc-candidate-linux-build")
		// The authored companion opens its runtime pack beside its executable.
		real = filepath.Join(dir, "original-fairyc-candidate-linux-build")
	}
	if err := os.Rename(proxy, real); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(proxy); err != nil && !os.IsNotExist(err) {
			t.Error(err)
		}
		if err := os.Rename(real, proxy); err != nil {
			t.Error(err)
		}
	})
	source := filepath.Join(t.TempDir(), "main.go")
	writeTestSource(t, filepath.Dir(source), "main.go", `package main

import (
	"fmt"
	"os"
	"os/exec"
)

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func main() {
	args := os.Args[1:]
	for i := 0; i+1 < len(args); i++ {
		if args[i] != "--packet-input" {
			continue
		}
		raw, err := os.ReadFile(args[i+1])
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(os.Getenv("FAIRYC_GENERIC_CLI_PACKET"), raw, 0600); err != nil {
			fail(err)
		}
		break
	}
	if compiler := `+strconv.Quote(compiler)+`; compiler != "" {
		args = append(args, "--cc", compiler)
	}
	cmd := exec.Command(`+strconv.Quote(real)+`, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fail(err)
	}
}
`)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-o", proxy, source)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("capture proxy: %v %s", err, out)
	}
}

func observeGenericCLIPacket(t *testing.T, path string, second bool, code int32) {
	t.Helper()
	observeGenericCLIPacketWithCompiler(t, path, second, code, "", false)
}

func observeGenericCLIPacketWithCompiler(t *testing.T, path string, second bool, code int32, compiler string, release bool) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := candidatebuild.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	var observer strings.Builder
	observer.WriteString("#include \"fy_project.h\"\n#include <limits.h>\n#include <string.h>\nint fairyc_generic_observe(void){\n")
	for _, v := range genericCLIValues {
		pattern := `(?m)^(?:extern )?` + regexp.QuoteMeta(v.c) + ` (fy_fn_[0-9]+)\(` + regexp.QuoteMeta(v.c) + ` [^,()]+,\s*` + regexp.QuoteMeta(v.c) + ` [^,()]+,\s*int32_t [^,()]+\);`
		found := regexp.MustCompile(pattern).FindAllStringSubmatch(packet.Header, -1)
		if len(found) != 1 {
			t.Fatalf("expected one private %s three-argument observer entry, got %d; header=%s", v.fairy, len(found), packet.Header)
		}
		want := v.first
		if second {
			want = v.second
		}
		fmt.Fprintf(&observer, "{%s actual=%s((%s)(%s),(%s)(%s),0);%s expected=(%s)(%s);if(memcmp(&actual,&expected,sizeof(expected))!=0)return 1;}\n", v.c, found[0][1], v.c, v.first, v.c, v.second, v.c, v.c, want)
	}
	observer.WriteString("return 0;}\n")
	packet.Header += "\nint fairyc_generic_observe(void);\n"
	entry := regexp.MustCompile(`\bint main\([^)]*\)\s*\{`)
	changed := 0
	for i, unit := range packet.Units {
		changed += len(entry.FindAllStringIndex(unit, -1))
		packet.Units[i] = entry.ReplaceAllString(unit, "${0}if(fairyc_generic_observe()!=0)return 99;")
	}
	if changed != 1 {
		t.Fatalf("expected one private C main for test-only observation, got %d", changed)
	}
	rt, err := cruntime.ScalarSource(128)
	if err != nil {
		t.Fatal(err)
	}
	support := rt + "\n" + observer.String()
	if compiler != "" {
		if !strings.Contains(packet.Header, candidatebuild.LinuxPacketMarker) {
			t.Fatal("missing GNU target marker in companion packet")
		}
		profile := cdriver.LowProfile
		if release {
			profile = cdriver.OptimizedProfile
		}
		artifact, err := cdriver.BuildLinuxTargetParts(newLinuxRemoteBuildStage(t), compiler, profile, packet.Header, packet.Literals, packet.Units, support, false, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		result, err := cdriver.ExecuteLinuxTarget(artifact)
		if err != nil || result.ExitCode != code || result.Stdout != "" || result.Stderr != "" || result.TrapCategory != 0 {
			t.Fatalf("seven-scalar GNU packet observation: %+v %v", result, err)
		}
		t.Logf("seven current packet scalar values observed with %s/%s; second=%t exit=%d", compiler, profile.Name, second, code)
		return
	}
	tc, err := cdriver.ResolveWindowsHostMSVC()
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := cdriver.BuildWindowsMSVCTargetParts(tc, cdriver.LowProfile, packet.Header, packet.Literals, packet.Units, support)
	if err != nil {
		t.Fatal(err)
	}
	result, err := cdriver.ExecuteWindowsMSVCABIProbe(artifact)
	if err != nil || result.ExitCode != code || result.Stdout != "" || result.Stderr != "" {
		t.Fatalf("seven-scalar packet observation: %+v %v", result, err)
	}
	t.Logf("seven current packet scalar values observed; second=%t exit=%d", second, code)
}
