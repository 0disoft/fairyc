package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cdriver"
)

const sdkFileRemoveUTF8Source = `module main;
import std::fs as fs;
import std::text as text;

fn u32 classification(fs::FileError error) {
    return switch (fs::error_kind(error)) {
        case .NotFound: { 1 }
        case .AlreadyExists: { 2 }
        case .PermissionDenied: { 3 }
        case .InvalidArgument: { 4 }
        case .Closed: { 5 }
        case .NoProgress: { 6 }
        case .InvalidEncoding: { 7 }
        case .PathTooLong: { 8 }
        case .BufferTooSmall: { 11 }
        case .UnexpectedEof: { 9 }
        case .Other: { 10 }
    };
}

@effects(filesystem)
fn bool directory_short_buffer() {
    var fs::ReadDir dir = switch (fs::read_dir_utf8("keep-dir")) {
        case .ok(dir): { dir }
        case .err(_): { return false; }
    };
    var u8[1] name = [0];
    let bool correct = switch (fs::next_dir(ref mut dir, ref mut name)) {
        case .ok(_): { false }
        case .err(error): {
            fs::error_status(error) == 6 && fs::error_os_code(error) != 0 &&
                fs::error_completed(error) == 5 && classification(error) == 11
        }
    };
    return fs::close_dir(dir).is_ok && correct;
}

@effects(filesystem)
fn bool remove_error(ref str path, u32 status, u32 kind) {
    return switch (fs::remove_file_utf8(path)) {
        case .ok(_): { false }
        case .err(error): {
            fs::error_status(error) == status && classification(error) == kind &&
                (fs::error_os_code(error) != 0) == (status == 1) && fs::error_completed(error) == 0
        }
    };
}

@effects(filesystem)
fn bool progress_preserved() {
    var fs::File file = switch (fs::open_read_utf8("keep.txt")) {
        case .ok(file): { file }
        case .err(_): { return false; }
    };
    var u8[2] buffer = [0; 2];
    let bool correct = switch (fs::read_exact(ref mut file, ref mut buffer)) {
        case .ok(_): { false }
        case .err(error): {
            fs::error_status(error) == 7 && fs::error_os_code(error) == 0 &&
                fs::error_completed(error) == 1 && classification(error) == 9 && buffer[0] == 88
        }
    };
    return fs::close(file).is_ok && correct;
}

@effects(filesystem)
fn i32 main() {
    assert(remove_error("", 2, 4));
    assert(remove_error("keep.txt\0suffix", 2, 4));
    assert(remove_error("OVERLONG", 2, 4));
    assert(remove_error("not-present.txt", 1, 1));
    assert(remove_error("missing-dir/not-present.txt", 1, 1));
    assert(!fs::remove_file_utf8("keep-dir").is_ok);
    PERMISSION_CASE
    assert(switch (fs::create_new_utf8("keep.txt")) {
        case .ok(_): { false }
        case .err(error): {
            fs::error_status(error) == 1 && fs::error_os_code(error) != 0 && classification(error) == 2
        }
    });
    assert(progress_preserved());
    assert(directory_short_buffer());
    assert(fs::remove_file_utf8("삭제할 파일.txt").is_ok);
    assert(remove_error("삭제할 파일.txt", 1, 1));
    assert(fs::remove_file_utf8(LONG_PATH).is_ok);
    assert(remove_error(LONG_PATH, 1, 1));

    let text::CString legacy = switch (text::cstring_from_text("legacy.txt")) {
        case .ok(path): { path }
        case .err(_): { return 1; }
    };
    assert(fs::remove_file(text::cstring_as_cstr(ref legacy)).is_ok);
    return 0;
}
`

func TestSDKFileRemoveUTF8(t *testing.T) {
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skip(err)
	}
	native, _ := cdriver.LookupNativeTarget(host)
	for _, profile := range []string{"development", "release"} {
		t.Run(profile, func(t *testing.T) {
			root := t.TempDir()
			component := "한글-" + strings.Repeat("w", 90)
			longFile := filepath.Join(root, component, component, component, "끝.txt")
			if runtime.GOOS == "windows" {
				longFile = `\\?\` + longFile
			}
			if err := os.MkdirAll(filepath.Dir(longFile), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(longFile, []byte("long path"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{"keep.txt", "삭제할 파일.txt", "legacy.txt", "protected/locked.txt", "keep-dir/child"} {
				writeWorkspaceFile(t, root, path, "X")
			}
			permissionCase := "assert(remove_error(\"protected/locked.txt\", 1, 3));"
			switch {
			case runtime.GOOS == "windows":
				protectSDKFileRemovalFixture(t, filepath.Join(root, "protected", "locked.txt"), 0o444, 0o600)
			case os.Geteuid() == 0:
				t.Log("permission-denied assertion requires an unprivileged Linux user")
				permissionCase = ""
			default:
				protectSDKFileRemovalFixture(t, filepath.Join(root, "protected"), 0o555, 0o700)
			}
			source := strings.NewReplacer(
				"PERMISSION_CASE", permissionCase,
				"OVERLONG", strings.Repeat("x", 4096),
				"LONG_PATH", strconv.Quote(longFile),
			).Replace(sdkFileRemoveUTF8Source)
			writeEmitWorkspace(t, root, true)
			writeWorkspaceFile(t, root, "src/main.fy", source)
			args := []string{"build"}
			if profile == "release" {
				args = append(args, "--release")
			}
			if code, stdout, stderr := runForTest(args, root); code != ExitSuccess || stderr != "" {
				t.Fatalf("build: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			executable := filepath.Join(root, "build", "emit-app"+native.ExecutableSuffix)
			requirePublicCLIObservation(t, observePublicCLI(t, root, executable), publicCLIObservation{})
			for _, path := range []string{longFile, filepath.Join(root, "삭제할 파일.txt"), filepath.Join(root, "legacy.txt")} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Errorf("removed file %q: %v", path, err)
				}
			}
			for _, path := range []string{"keep.txt", "keep-dir/child", "protected/locked.txt"} {
				if data, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(data) != "X" {
					t.Errorf("preserved file %q: data=%q err=%v", path, data, err)
				}
			}
		})
	}
}

func protectSDKFileRemovalFixture(t *testing.T, path string, mode, restore os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, restore); err != nil {
			t.Error(err)
		}
	})
}
