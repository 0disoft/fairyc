package cli

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/nativesupport"
	"github.com/0disoft/fairyc/internal/target"
)

const sdkRecordReaderFixture = `module main;
import std::bytes as bytes;
import std::fs as fs;

@effects(filesystem)
fn Result<fs::File, fs::FileError> input(ref str path, ref u8[] content) {
    var fs::File output = fs::create_new_utf8(path)?;
    let usize written = fs::write_all(ref mut output, content)?;
    assert(written == content.len);
    let i32 closed = fs::close(output)?;
    return fs::open_read_utf8(path);
}

fn bool record_is(Result<fs::RecordRead, fs::ReadRecordError> result, usize length) {
    return switch (result) {
        case .ok(record): {
            switch (record) {
                case .Record { .length = n }: { n == length }
                case .End: { false }
                case .Skipping: { false }
            }
        }
        case .err(_): { false }
    };
}

fn bool state_is(Result<fs::RecordRead, fs::ReadRecordError> result, bool eof) {
    return switch (result) {
        case .ok(record): {
            switch (record) {
                case .Record { .length = _ }: { false }
                case .End: { eof }
                case .Skipping: { !eof }
            }
        }
        case .err(_): { false }
    };
}

fn bool limit_is(Result<fs::RecordRead, fs::ReadRecordError> result, usize expected) {
    return switch (result) {
        case .ok(_): { false }
        case .err(error): {
            switch (error) {
                case .LimitExceeded { .written = written }: { written == expected }
                case .ScratchTooSmall { .required = _ }: { false }
                case .OutputTooSmall { .required = _ }: { false }
                case .ReadFailed { .cause = unused_cause, .written = unused_written }: { false }
            }
        }
    };
}
`

func TestSDKRecordReader(t *testing.T) {
	runSDKNativeFixture(t, sdkRecordReaderFixture+`
@effects(filesystem)
fn i32 main() {
    var fs::File file = switch (input("records.bin", b"!!\nAB\nABCDE\n123456789012\nq\nlast!")) {
        case .ok(file): { file }
        case .err(_): { return 1; }
    };
    assert(fs::seek_start(ref mut file, 2).is_ok);
    var fs::RecordReader reader = fs::record_reader(10, 5);
    var u8[4] work = [0; 4];
    var u8[6] record = [88; 6];
    let ref mut u8[] scratch = ref mut work;
    let ref mut u8[] output = ref mut record;

    assert(switch (fs::read_record(ref mut reader, ref mut file, scratch, output[..4])) {
        case .err(error): {
            switch (error) {
                case .OutputTooSmall { .required = required }: { required == 5 }
                case .ScratchTooSmall { .required = _ }: { false }
                case .LimitExceeded { .written = _ }: { false }
                case .ReadFailed { .cause = unused_cause, .written = unused_written }: { false }
            }
        }
        case .ok(_): { false }
    });
    assert(switch (fs::read_record(ref mut reader, ref mut file, scratch[..0], output)) {
        case .err(error): {
            switch (error) {
                case .ScratchTooSmall { .required = required }: { required == 1 }
                case .OutputTooSmall { .required = _ }: { false }
                case .LimitExceeded { .written = _ }: { false }
                case .ReadFailed { .cause = unused_cause, .written = unused_written }: { false }
            }
        }
        case .ok(_): { false }
    });
    assert(switch (fs::position(ref mut file)) {
        case .ok(position): { position == 2 }
        case .err(_): { false }
    });

    assert(record_is(fs::read_record(ref mut reader, ref mut file, scratch, output), 0));
    assert(bytes::equal(output, b"XXXXXX"));
    assert(switch (fs::read_record(ref mut reader, ref mut file, scratch[..2], output)) {
        case .err(error): {
            switch (error) {
                case .ScratchTooSmall { .required = required }: { required == 4 }
                case .OutputTooSmall { .required = _ }: { false }
                case .LimitExceeded { .written = _ }: { false }
                case .ReadFailed { .cause = unused_cause, .written = unused_written }: { false }
            }
        }
        case .ok(_): { false }
    });
    assert(record_is(fs::read_record(ref mut reader, ref mut file, scratch, output), 2));
    assert(bytes::equal(output, b"ABXXXX"));
    assert(record_is(fs::read_record(ref mut reader, ref mut file, scratch, output), 5));
    assert(bytes::equal(output, b"ABCDEX"));
    assert(limit_is(fs::read_record(ref mut reader, ref mut file, scratch, output), 5));
    assert(bytes::equal(output, b"12345X"));
    assert(state_is(fs::read_record(ref mut reader, ref mut file, scratch, output), false));
    assert(bytes::equal(output, b"12345X"));
    assert(record_is(fs::read_record(ref mut reader, ref mut file, scratch, output), 1));
    assert(bytes::equal(output, b"q2345X"));
    assert(record_is(fs::read_record(ref mut reader, ref mut file, scratch, output), 5));
    assert(bytes::equal(output, b"last!X"));
    assert(state_is(fs::read_record(ref mut reader, ref mut file, scratch, output), true));
    assert(state_is(fs::read_record(ref mut reader, ref mut file, scratch, output), true));
    assert(fs::close(file).is_ok);

    var fs::File binary = switch (input("zero.bin", b"\x00\x00X\x01")) {
        case .ok(file): { file }
        case .err(_): { return 2; }
    };
    var fs::RecordReader zero = fs::record_reader(0, 0);
    assert(record_is(fs::read_record(ref mut zero, ref mut binary, scratch, output[..0]), 0));
    assert(record_is(fs::read_record(ref mut zero, ref mut binary, scratch, output[..0]), 0));
    assert(limit_is(fs::read_record(ref mut zero, ref mut binary, scratch, output[..0]), 0));
    assert(state_is(fs::read_record(ref mut zero, ref mut binary, scratch, output[..0]), false));
    assert(state_is(fs::read_record(ref mut zero, ref mut binary, scratch, output[..0]), true));
    assert(bytes::equal(output, b"last!X"));
    assert(fs::close(binary).is_ok);
    return 0;
}
`)
}

func TestSDKRecordReaderNativeReadCountsAndErrors(t *testing.T) {
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skip(err)
	}
	workspace := checkedIntegerConversionWorkspace(t, sdkRecordReaderFixture+
		strings.ReplaceAll(sdkRecordReaderNativeReadSource, "MANY_RECORDS", strings.Repeat(`a\n`, 100)))
	var diagnostics strings.Builder
	lowered, code := lowerWorkspaceExecutable(workspace.Root, false, workspaceCompilePolicy{stableDiagnostics: true}, "SDK record reader probe", &diagnostics)
	if code != ExitSuccess {
		t.Fatalf("lower: exit=%d %s", code, diagnostics.String())
	}
	unit, err := cbackend.Emit(lowered.program, lowered.entryName, cbackend.Profile{Target: host, Dialect: cbackend.DialectC11})
	if err != nil {
		t.Fatal(err)
	}
	symbols := slices.DeleteFunc(unit.ForeignSymbols, func(symbol string) bool {
		return symbol == "record_test_read_count" || symbol == "record_test_fail_on"
	})
	support, err := nativesupport.Source(host, symbols, nativesupport.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var runtimePrefix, readCall, replacement, readHook string
	switch host {
	case target.X8664WindowsMSVC:
		readCall = "ReadFile((HANDLE)file.handle, buffer, requested, &completed, NULL)"
		replacement = "record_test_read((HANDLE)file.handle, buffer, requested, &completed)"
		readHook = sdkRecordReaderWindowsReadHook
	case target.X8664LinuxGNU:
		runtimePrefix = "#ifndef _POSIX_C_SOURCE\n#define _POSIX_C_SOURCE 200809L\n#endif\n"
		readCall = "read(file->descriptor, buffer, length)"
		replacement = "record_test_read(file->descriptor, buffer, length)"
		readHook = sdkRecordReaderLinuxReadHook
	default:
		t.Skipf("no native read hook for %s", host)
	}
	if strings.Count(support, readCall) != 1 {
		t.Fatal("expected one production read seam")
	}
	support = runtimePrefix + sdkRecordReaderReadHook + readHook + strings.Replace(support, readCall, replacement, 1)
	toolchain, err := cdriver.ResolveNativeToolchain(host, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
		t.Run(profile.Name, func(t *testing.T) {
			artifact, err := toolchain.Build(cdriver.NativeBuildOptions{
				Profile: profile, UnitSource: unit.Source, RuntimeSource: support,
			})
			if err != nil {
				t.Fatal(err)
			}
			outcome, err := toolchain.Execute(artifact, cdriver.NativeExecutionOptions{
				WorkingDirectory: t.TempDir(), Timeout: 10 * time.Second, RejectOutput: true,
			})
			if err != nil || outcome.ExitCode != 0 || outcome.Stdout != "" || outcome.Stderr != "" || outcome.TrapCategory != "" {
				t.Fatalf("record read probe: %+v, err=%v", outcome, err)
			}
		})
	}
}

const sdkRecordReaderNativeReadSource = `
@effects(filesystem)
unsafe extern C fn u32 record_test_read_count();

@effects(filesystem)
unsafe extern C fn u32 record_test_fail_on(u32 first, u32 second);

fn bool failure_is(Result<fs::RecordRead, fs::ReadRecordError> result, usize length) {
    return switch (result) {
        case .err(error): {
            switch (error) {
                case .ReadFailed { .cause = cause, .written = written }: {
                    written == length && fs::error_status(cause) == 1 && fs::error_os_code(cause) != 0 &&
                    fs::error_completed(cause) == 0
                }
                case .ScratchTooSmall { .required = _ }: { false }
                case .OutputTooSmall { .required = _ }: { false }
                case .LimitExceeded { .written = _ }: { false }
            }
        }
        case .ok(_): { false }
    };
}

@effects(filesystem)
fn void verify_small_records(ref mut fs::File small, ref mut u8[] work, ref mut u8[] output, u32 expected_reads) {
    var fs::RecordReader reader = fs::record_reader(10, 1);
    discard unsafe { record_test_fail_on(0, 0) };
    var usize count = 0;
    while (count < 100) {
        assert(record_is(fs::read_record(ref mut reader, small, work, output), 1));
        assert(bytes::equal(output, b"aXXX"));
        count += 1;
    }
    assert(state_is(fs::read_record(ref mut reader, small, work, output), true));
    assert(state_is(fs::read_record(ref mut reader, small, work, output), true));
    assert(unsafe { record_test_read_count() } == expected_reads);
}

@effects(filesystem)
fn i32 main() {
    var fs::File small = switch (input("small.bin", b"MANY_RECORDS")) {
        case .ok(file): { file }
        case .err(_): { return 1; }
    };
    var u8[16] scratch = [0; 16];
    var u8[4] storage = [88; 4];
    let ref mut u8[] work = ref mut scratch;
    let ref mut u8[] output = ref mut storage;
    verify_small_records(ref mut small, work[..1], output, 201);
    assert(fs::seek_start(ref mut small, 0).is_ok);
    verify_small_records(ref mut small, work, output, 14);
    assert(fs::close(small).is_ok);

    var fs::File faults = switch (input("errors.bin", b"abcde\nZ\n")) {
        case .ok(file): { file }
        case .err(_): { return 2; }
    };
    var fs::RecordReader retry = fs::record_reader(10, 4);
    discard unsafe { record_test_fail_on(1, 3) };
    assert(failure_is(fs::read_record(ref mut retry, ref mut faults, work[..2], output), 0));
    assert(bytes::equal(output, b"aXXX"));
    assert(failure_is(fs::read_record(ref mut retry, ref mut faults, work[..2], output), 2));
    assert(bytes::equal(output, b"abXX"));
    discard unsafe { record_test_fail_on(1, 0) };
    assert(failure_is(fs::read_record(ref mut retry, ref mut faults, work[..2], output), 0));
    assert(state_is(fs::read_record(ref mut retry, ref mut faults, work[..2], output), false));
    assert(bytes::equal(output, b"abXX"));
    assert(record_is(fs::read_record(ref mut retry, ref mut faults, work[..2], output), 1));
    assert(bytes::equal(output, b"ZbXX"));
    assert(state_is(fs::read_record(ref mut retry, ref mut faults, work[..2], output), true));
    assert(fs::close(faults).is_ok);
    return 0;
}
`

const sdkRecordReaderReadHook = `
#include <stddef.h>
#include <stdint.h>
static uint32_t calls;
static uint32_t first_failure;
static uint32_t second_failure;

uint32_t record_test_read_count(void) { return calls; }

uint32_t record_test_fail_on(uint32_t first, uint32_t second) {
    calls = 0;
    first_failure = first;
    second_failure = second;
    return 0;
}

static int record_test_fail_now(void) {
    ++calls;
    return calls == first_failure || calls == second_failure;
}
`

const sdkRecordReaderWindowsReadHook = `
#include <windows.h>
static BOOL record_test_read(HANDLE file, void *buffer, DWORD size, DWORD *completed) {
    if (record_test_fail_now()) {
        SetLastError(ERROR_READ_FAULT);
        return FALSE;
    }
    return ReadFile(file, buffer, size, completed, NULL);
}
`

const sdkRecordReaderLinuxReadHook = `
#include <errno.h>
#include <unistd.h>
static ssize_t record_test_read(int file, void *buffer, size_t length) {
    if (record_test_fail_now()) {
        errno = EIO;
        return -1;
    }
    return read(file, buffer, length);
}
`
