package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

const sdkUTF8FilePublicationSource = `module main;
import std::fs as fs;

@effects(filesystem)
fn bool reject_create(ref str path, u32 status) {
    return switch (fs::create_new_utf8(path)) {
        case .ok(_) : { false }
        case .err(error) : { fs::error_status(error) == status &&
            (fs::error_os_code(error) != 0) == (status == 1) }
    };
}

@effects(filesystem)
fn bool reject_replace(ref str source, ref str destination, u32 status) {
    return switch (fs::replace_file_utf8(source, destination)) {
        case .ok(_) : { false }
        case .err(error) : { fs::error_status(error) == status &&
            (fs::error_os_code(error) != 0) == (status == 1) }
    };
}

@effects(filesystem)
fn bool publish(ref str source, ref str destination) {
    return switch (fs::replace_file_utf8(source, destination)) {
        case .ok(_) : { true }
        case .err(_) : { false }
    };
}

@effects(filesystem)
fn bool prepare(ref str path) {
    var fs::File file = switch (fs::create_new_utf8(path)) {
        case .ok(opened) : { opened }
        case .err(_) : { return false; }
    };
    let bool written = switch (fs::write_all(ref mut file, b"prepared\n")) {
        case .ok(count) : { count == 9 }
        case .err(_) : { false }
    };
    return switch (fs::close(file)) {
        case .ok(_) : { written }
        case .err(_) : { false }
    };
}

@effects(filesystem)
fn bool reject_save(ref str destination, ref str staging, u32 stage, u32 status) {
    return switch (fs::save_file_utf8(destination, staging, b"staged")) {
        case .ok(_) : { false }
        case .err(error) : {
            let u32 actual_stage = switch (error.stage) {
                case .Paths : { 1 }
                case .Create : { 2 }
                case .Write : { 3 }
                case .Sync : { 4 }
                case .Close : { 5 }
                case .Replace : { 6 }
            };
            let bool no_close_error = switch (error.close_error) {
                case .none : { true }
                case .some(_) : { false }
            };
            actual_stage == stage && no_close_error &&
                fs::error_status(error.cause) == status && fs::error_completed(error.cause) == 0 &&
                (fs::error_os_code(error.cause) != 0) == (status == 1)
        }
    };
}

@effects(filesystem)
fn i32 main() {
    if (!reject_create("충돌.txt", 1)) { return 1; }
    if (!reject_create("", 2) || !reject_create("잘못.txt\0suffix", 2)) { return 2; }
    if (!reject_replace("보존.tmp", "폴더", 1) || !reject_replace("없음.tmp", "충돌.txt", 1)) { return 3; }
    if (!reject_replace("보존.tmp", "잘못.txt\0suffix", 2) ||
        !reject_replace("보존.tmp\0suffix", "충돌.txt", 2) ||
        !reject_replace("", "충돌.txt", 2) ||
        !reject_replace("보존.tmp", "LONG_PATH", 2)) { return 4; }
    if (!prepare("교체.tmp") || !publish("교체.tmp", "기존.txt")) { return 5; }
    if (!prepare("첫 저장.tmp") || !publish("첫 저장.tmp", "새 파일.txt")) { return 6; }
    if (!reject_save("같은 이름.txt", "같은 이름.txt", 1, 2) ||
        !reject_save("잘못.txt\0suffix", "입력 거부.tmp", 1, 2) ||
        !reject_save("LONG_PATH", "입력 거부.tmp", 1, 2) ||
        !reject_save("", "입력 거부.tmp", 1, 2)) { return 7; }
    if (!reject_save("충돌.txt", "보존.tmp", 2, 1)) { return 8; }
    if (!reject_save("폴더", "저장 실패.tmp", 6, 1)) { return 9; }
    if (!fs::save_file_utf8("새 데이터.txt", "새 데이터.tmp", b"\x00\xff").is_ok ||
        !fs::save_file_utf8("비울 파일.txt", "빈 데이터.tmp", b"").is_ok) { return 10; }
    return 0;
}
`

func TestSDKUTF8FilePublication(t *testing.T) {
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skipf("requires a supported native build host: %v", err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	workspace := t.TempDir()
	writeEmitWorkspace(t, workspace, true)
	source := strings.ReplaceAll(sdkUTF8FilePublicationSource, "LONG_PATH", strings.Repeat("a", 4096))
	writeWorkspaceFile(t, workspace, "src/main.fy", source)
	if code, stdout, stderr := runForTest([]string{"check"}, workspace); code != ExitSuccess || stderr != "" {
		t.Fatalf("check: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	prepareLockedBuildFixture(t, workspace)
	prepareLockedBuildFixture(t, workspace, "--release")
	artifact := "build/emit-app" + native.ExecutableSuffix
	for _, profile := range []string{"development", "release"} {
		t.Run(profile, func(t *testing.T) {
			var flags []string
			if profile == "release" {
				flags = append(flags, "--release")

			}
			args, state := nativeProofCommand(t, workspace, "build", flags...)
			want := fmt.Sprintf("built: %s (%s, %s, lock %s)\n", artifact, host, profile, state)
			if code, stdout, stderr := runForTest(args, workspace); code != ExitSuccess || stdout != want || stderr != "" {
				t.Fatalf("build: exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			root := t.TempDir()
			writeWorkspaceFile(t, root, "충돌.txt", "collision\n")
			writeWorkspaceFile(t, root, "보존.tmp", "preserve\n")
			writeWorkspaceFile(t, root, "기존.txt", "old\n")
			writeWorkspaceFile(t, root, "비울 파일.txt", "old\n")
			if err := os.Mkdir(filepath.Join(root, "폴더"), 0700); err != nil {
				t.Fatal(err)
			}
			executable := filepath.Join(workspace, filepath.FromSlash(artifact))
			requirePublicCLIObservation(t, observePublicCLI(t, root, executable), publicCLIObservation{})
			for name, want := range map[string]string{
				"충돌.txt":    "collision\n",
				"보존.tmp":    "preserve\n",
				"기존.txt":    "prepared\n",
				"비울 파일.txt": "",
				"새 파일.txt":  "prepared\n",
				"새 데이터.txt": "\x00\xff",
				"저장 실패.tmp": "staged",
			} {
				data, err := os.ReadFile(filepath.Join(root, name))
				if err != nil || string(data) != want {
					t.Errorf("%s: got %q (%v), want %q", name, data, err, want)
				}
			}
			for _, name := range []string{"교체.tmp", "첫 저장.tmp", "잘못.txt", "같은 이름.txt", "입력 거부.tmp", "새 데이터.tmp", "빈 데이터.tmp"} {
				if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Errorf("%s should be absent: %v", name, err)
				}
			}
			if info, err := os.Stat(filepath.Join(root, "폴더")); err != nil || !info.IsDir() {
				t.Errorf("failed replacement changed the directory: %v", err)
			}
		})
	}
}
