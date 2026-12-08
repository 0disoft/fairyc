package cli

import (
	"bytes"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

func TestDoctorHostReports(t *testing.T) {
	for _, tc := range []struct {
		host string
		info cdriver.NativeToolchainInfo
		want string
	}{
		{"windows/amd64", cdriver.NativeToolchainInfo{
			Target: target.X8664WindowsMSVC, Compiler: "msvc", Version: "19.50.35729", WindowsSDK: "10.0.26100.0",
		}, "host: windows/amd64\nnative target: x86_64-windows-msvc\ncompiler: msvc\ncompiler version: \"19.50.35729\"\nWindows SDK: 10.0.26100.0\n"},
		{"linux/amd64", cdriver.NativeToolchainInfo{
			Target: target.X8664LinuxGNU, Compiler: "gcc", Version: "15.2.0\x1b", Libc: "glibc 2.43",
		}, "host: linux/amd64\nnative target: x86_64-linux-gnu\ncompiler: gcc\ncompiler version: \"15.2.0\\x1b\"\nlibc: glibc 2.43\n"},
	} {
		t.Run(tc.host, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			inspect := func() (cdriver.NativeToolchainInfo, error) { return tc.info, nil }
			if code := reportDoctor(tc.host, inspect, &stdout, &stderr); code != ExitSuccess || stdout.String() != tc.want || stderr.Len() != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			if code := reportDoctor(tc.host, inspect, failingWriter{}, &stderr); code != ExitInternalFailure {
				t.Fatalf("stdout write failure exit=%d", code)
			}
		})
	}
}

func TestDoctorPreflightFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	inspect := func() (cdriver.NativeToolchainInfo, error) {
		return cdriver.NativeToolchainInfo{}, errors.New("no supported C compiler\n\x1b")
	}
	const want = "fairyc: doctor: linux/amd64: \"no supported C compiler\\n\\x1b\"\n"
	if code := reportDoctor("linux/amd64", inspect, &stdout, &stderr); code != ExitBuildFailure || stdout.Len() != 0 || stderr.String() != want {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	if code := reportDoctor("linux/amd64", inspect, &stdout, failingWriter{}); code != ExitInternalFailure || stdout.Len() != 0 {
		t.Fatalf("stderr write failure exit=%d stdout=%q", code, &stdout)
	}
}

func TestDoctorInvocation(t *testing.T) {
	sourceRoot := filepath.Join(t.TempDir(), "absent")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"doctor", "--help"}, sourceRoot, &stdout, &stderr); code != ExitSuccess || !strings.Contains(stdout.String(), "  fairyc doctor\n") || stderr.Len() != 0 {
		t.Fatalf("help exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	stdout.Reset()
	if code := Run([]string{"doctor", "--json"}, sourceRoot, &stdout, &stderr); code != ExitInvalidInvocation || stdout.Len() != 0 || !strings.Contains(stderr.String(), `command "doctor" does not accept arguments`) {
		t.Fatalf("invalid arguments exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
}

func TestOptInDoctorTargetInvocation(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	for _, args := range [][]string{nil, {"missing"}, {string(target.X8664LinuxGNU)}} {
		code, stdout, stderr := runForTest(append([]string{"experimental", "doctor-target"}, args...), root)
		if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "opt-in target") {
			t.Fatalf("doctor-target %v: %d, %q, %q", args, code, stdout, stderr)
		}
	}
	if runtime.GOOS != "linux" {
		code, stdout, stderr := runForTest([]string{"experimental", "doctor-target", string(target.AArch64LinuxGNU)}, root)
		if code != ExitBuildFailure || stdout != "" || !strings.Contains(stderr, "ARM64 preview builds require linux/arm64 or linux/amd64") {
			t.Fatalf("doctor-target on %s: %d, %q, %q", runtime.GOOS, code, stdout, stderr)
		}
	}
}
