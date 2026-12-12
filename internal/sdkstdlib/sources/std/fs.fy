module std::fs;

import std::bytes as bytes;
import std::text as text;

@repr(C)
struct raw_file_result {
    u32 status;
    u32 os_code;
    usize count;
}

@repr(C)
struct raw_file_position_result {
    u32 status;
    u32 os_code;
    usize position;
}

@repr(C)
struct raw_file_size_result {
    u32 status;
    u32 os_code;
    usize size;
}

@repr(C)
struct raw_file_kind_result {
    u32 status;
    u32 os_code;
    u32 kind;
}

@repr(C)
struct raw_file_attribute_result {
    u32 status;
    u32 os_code;
    u32 enabled;
}

@repr(C)
struct raw_file_buffer_result {
    u32 file_status;
    u32 os_code;
    u32 allocation_status;
    usize count;
}

@repr(C)
struct raw_file_id {
    u32 volume_low;
    u32 volume_high;
    u32 file_low_0;
    u32 file_low_1;
    u32 file_high_0;
    u32 file_high_1;
}

@repr(C)
struct raw_open_options {
    u8 read;
    u8 write;
    u8 create;
    u8 truncate;
    u8 exclusive;
    u8 append;
}

/// Reports a stable status, OS code and operation-specific progress or required count.
pub struct FileError {
    u32 status;
    u32 os_code;
    usize completed;
}

pub enum FileSaveStage {
    Paths;
    Create;
    Write;
    Sync;
    Close;
    Replace;
}

/// The first failed stage, its original error, and a later close failure if both failed.
pub struct FileSaveError {
    FileSaveStage stage;
    FileError cause;
    Option<FileError> close_error;
}

/// Portable classification of a FileError, with Other for unclassified OS errors.
pub enum FileErrorKind {
    NotFound;
    AlreadyExists;
    PermissionDenied;
    InvalidArgument;
    Closed;
    NoProgress;
    InvalidEncoding;
    PathTooLong;
    BufferTooSmall;
    UnexpectedEof;
    Other;
}

/// Reports the independent file and allocation statuses from an owned-buffer read.
pub struct ReadAppendError {
    u32 file_status;
    u32 os_code;
    u32 allocation_status;
}

/// Classifies the object behind one open file handle without exposing target constants.
pub enum FileKind {
    Unknown;
    Disk;
    Character;
    Pipe;
}

/// Classifies one observed filesystem path without exposing target attributes.
pub enum PathKind {
    File;
    Directory;
    Other;
}

/// Identifies one observed file on its Windows volume for bounded equality checks.
pub struct FileId {
    u32 volume_low;
    u32 volume_high;
    u32 file_low_0;
    u32 file_low_1;
    u32 file_high_0;
    u32 file_high_1;
}

/// Collects sequential target-neutral observations from one open file handle.
/// The fields are not an atomic filesystem snapshot.
pub struct FileMetadata {
    usize size;
    usize allocated_size;
    usize hard_link_count;
    FileKind kind;
    bool read_only;
}

/// Owns one native file handle and closes it automatically at scope exit.
@effects(filesystem)
pub resource File {
    usize handle;
    u8 open;

    cleanup {
        let u32 dropped = unsafe {
            file_drop_raw(ref mut this as ptr mut void)
        };
    }
}

@effects(filesystem)
@link_name("fy_std_file_open_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_open_raw(ptr u8 path, ptr raw_open_options options, ptr mut void output) ;

@effects(filesystem)
@link_name("fy_std_file_open_utf8_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_open_utf8_raw(ptr u8 path, usize length, ptr raw_open_options options, ptr mut void output) ;

@effects(filesystem)
@link_name("fy_std_file_remove_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_remove_raw(ptr u8 path) ;

@effects(filesystem)
@link_name("fy_std_file_remove_utf8_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_remove_utf8_raw(ptr u8 path, usize length) ;

@link_name("fy_std_file_classify_os_error_v0")
unsafe extern C fn u32 classify_os_error_raw(u32 os_code) ;

@effects(filesystem)
@link_name("fy_std_windows_directory_create_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result directory_create_raw(ptr u8 path) ;

@effects(filesystem)
@link_name("fy_std_windows_directory_ensure_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result directory_create_all_raw(ptr u8 path) ;

@effects(filesystem)
@link_name("fy_std_windows_directory_remove_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result directory_remove_raw(ptr u8 path) ;

@effects(filesystem)
@link_name("fy_std_windows_dir_remove_all_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result directory_remove_all_raw(ptr u8 path) ;

@effects(filesystem)
@link_name("fy_std_windows_directory_rename_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result directory_rename_raw(ptr u8 source, ptr u8 destination) ;

@effects(filesystem)
@link_name("fy_std_windows_file_rename_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_rename_raw(ptr u8 source, ptr u8 destination) ;

@effects(filesystem)
@link_name("fy_std_file_replace_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_replace_raw(ptr u8 replacement, ptr u8 replaced) ;

@effects(filesystem)
@link_name("fy_std_file_replace_utf8_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_replace_utf8_raw(ptr u8 replacement, usize replacement_length, ptr u8 replaced, usize replaced_length) ;

@effects(filesystem)
@link_name("fy_std_windows_file_hard_link_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_hard_link_raw(ptr u8 source, ptr u8 destination) ;

@effects(filesystem)
@link_name("fy_std_windows_file_copy_bytes_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_copy_bytes_raw(ptr u8 source, ptr u8 destination) ;

@effects(filesystem)
@link_name("fy_std_file_read_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_read_raw(ptr mut void file, ptr mut u8 buffer, usize length) ;

@effects(filesystem)
@link_name("fy_std_file_read_exact_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_read_exact_raw(ptr mut void file, ptr mut u8 buffer, usize length) ;

@effects(filesystem)
@link_name("fy_std_file_read_append_v0")
@ffi_unchecked
unsafe extern C fn raw_file_buffer_result file_read_append_raw(ptr mut void file, ptr mut void buffer, usize maximum) ;

@effects(filesystem)
@link_name("fy_std_file_position_v0")
@ffi_unchecked
unsafe extern C fn raw_file_position_result file_position_raw(ptr mut void file) ;

@effects(filesystem)
@link_name("fy_std_file_size_v0")
@ffi_unchecked
unsafe extern C fn raw_file_size_result file_size_raw(ptr void file) ;

@effects(filesystem)
@link_name("fy_std_windows_file_kind_v0")
@ffi_unchecked
unsafe extern C fn raw_file_kind_result file_kind_raw(ptr void file) ;

@effects(filesystem)
@link_name("fy_std_windows_file_read_only_v0")
@ffi_unchecked
unsafe extern C fn raw_file_attribute_result file_read_only_raw(ptr void file) ;

@effects(filesystem)
@link_name("fy_std_windows_file_set_readonly_v0")
@ffi_unchecked
unsafe extern C fn raw_file_attribute_result file_set_read_only_raw(ptr mut void file, u32 enabled) ;

@effects(filesystem)
@link_name("fy_std_windows_file_link_count_v0")
@ffi_unchecked
unsafe extern C fn raw_file_size_result file_hard_link_count_raw(ptr void file) ;

@effects(filesystem)
@link_name("fy_std_windows_file_alloc_size_v0")
@ffi_unchecked
unsafe extern C fn raw_file_size_result file_allocated_size_raw(ptr void file) ;

@effects(filesystem)
@link_name("fy_std_windows_file_path_kind_v0")
@ffi_unchecked
unsafe extern C fn raw_file_kind_result file_path_kind_raw(ptr u8 path) ;

@effects(filesystem)
@link_name("fy_std_windows_file_id_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_id_raw(ptr void file, ptr mut raw_file_id output) ;

@effects(filesystem)
@link_name("fy_std_windows_file_set_len_v0")
@ffi_unchecked
unsafe extern C fn raw_file_size_result file_set_len_raw(ptr mut void file, usize size) ;

@effects(filesystem)
@link_name("fy_std_file_seek_start_v0")
@ffi_unchecked
unsafe extern C fn raw_file_position_result file_seek_start_raw(ptr mut void file, usize offset) ;

@effects(filesystem)
@link_name("fy_std_file_seek_current_v0")
@ffi_unchecked
unsafe extern C fn raw_file_position_result file_seek_current_raw(ptr mut void file, i32 offset) ;

@effects(filesystem)
@link_name("fy_std_file_seek_end_v0")
@ffi_unchecked
unsafe extern C fn raw_file_position_result file_seek_end_raw(ptr mut void file, i32 offset) ;

@effects(filesystem)
@link_name("fy_std_file_write_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_write_raw(ptr mut void file, ptr u8 data, usize length) ;

@effects(filesystem)
@link_name("fy_std_file_write_all_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_write_all_raw(ptr mut void file, ptr u8 data, usize length) ;

@effects(filesystem)
@link_name("fy_std_file_sync_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_sync_raw(ptr mut void file) ;

@effects(filesystem)
@link_name("fy_std_file_close_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result file_close_raw(ptr mut void file) ;

@effects(filesystem)
@link_name("fy_std_file_drop_v0")
@ffi_unchecked
unsafe extern C fn u32 file_drop_raw(ptr mut void file) ;

fn FileError file_error(raw_file_result result) {
    return FileError {
        .status = result.status,
        .os_code = result.os_code,
        .completed = result.count,
    };
}

fn FileError position_error(raw_file_position_result result) {
    return FileError {
        .status = result.status,
        .os_code = result.os_code,
        .completed = 0,
    };
}

fn FileError size_error(raw_file_size_result result) {
    return FileError {
        .status = result.status,
        .os_code = result.os_code,
        .completed = 0,
    };
}

fn FileError kind_error(raw_file_kind_result result) {
    return FileError {
        .status = result.status,
        .os_code = result.os_code,
        .completed = 0,
    };
}

fn FileError attribute_error(raw_file_attribute_result result) {
    return FileError {
        .status = result.status,
        .os_code = result.os_code,
        .completed = 0,
    };
}

fn ReadAppendError read_append_error(raw_file_buffer_result result) {
    return ReadAppendError {
        .file_status = result.file_status,
        .os_code = result.os_code,
        .allocation_status = result.allocation_status,
    };
}

@effects(filesystem)
fn i32 discard_closed(File file) {
    return 0;
}

@effects(filesystem)
fn Result<File, FileError> open_with(ref CStr path, raw_open_options options) {
    var File file = File { .handle = 0, .open = 0 };
    let raw_file_result result = unsafe {
        file_open_raw(
            path as ptr u8,
            ref options as ptr raw_open_options,
            ref mut file as ptr mut void
        )
    };
    return if (result.status == 0) {
        .ok(file)
    } else {
        let i32 discarded = discard_closed(file);
        .err(file_error(result))
    };
}

@effects(filesystem)
fn Result<File, FileError> open_with_utf8(ref str path, raw_open_options options) {
    var File file = File { .handle = 0, .open = 0 };
    let raw_file_result result = unsafe {
        file_open_utf8_raw(
            path as ptr u8,
            path.len,
            ref options as ptr raw_open_options,
            ref mut file as ptr mut void
        )
    };
    return if (result.status == 0) {
        .ok(file)
    } else {
        let i32 discarded = discard_closed(file);
        .err(file_error(result))
    };
}

/// Creates or truncates a file from valid UTF-8 text without allocation.
@effects(filesystem)
pub fn Result<File, FileError> create_truncate_utf8(ref str path) {
    return open_with_utf8(path, raw_open_options {
        .read = 0,
        .write = 1,
        .create = 1,
        .truncate = 1,
        .exclusive = 0,
        .append = 0,
    });
}

/// Opens an existing file from valid UTF-8 text without allocation.
@effects(filesystem)
pub fn Result<File, FileError> open_read_utf8(ref str path) {
    return open_with_utf8(path, raw_open_options {
        .read = 1,
        .write = 0,
        .create = 0,
        .truncate = 0,
        .exclusive = 0,
        .append = 0,
    });
}

/// Creates a writable file, replacing its previous contents when it already exists.
@effects(filesystem)
pub fn Result<File, FileError> create_truncate(ref CStr path) {
    return open_with(path, raw_open_options {
        .read = 0,
        .write = 1,
        .create = 1,
        .truncate = 1,
        .exclusive = 0,
        .append = 0,
    });
}

/// Creates a new writable file and fails without changing an existing file.
@effects(filesystem)
pub fn Result<File, FileError> create_new(ref CStr path) {
    return open_with(path, raw_open_options {
        .read = 0,
        .write = 1,
        .create = 1,
        .truncate = 0,
        .exclusive = 1,
        .append = 0,
    });
}

/// Creates a new writable file from UTF-8 text and preserves an existing file on collision.
@effects(filesystem)
pub fn Result<File, FileError> create_new_utf8(ref str path) {
    return open_with_utf8(path, raw_open_options {
        .read = 0,
        .write = 1,
        .create = 1,
        .truncate = 0,
        .exclusive = 1,
        .append = 0,
    });
}

/// Opens a file for reading and writing, creating it when missing without truncating it.
@effects(filesystem)
pub fn Result<File, FileError> open_or_create(ref CStr path) {
    return open_with(path, raw_open_options {
        .read = 1,
        .write = 1,
        .create = 1,
        .truncate = 0,
        .exclusive = 0,
        .append = 0,
    });
}

/// Opens a write-only append file, creating it when missing.
/// Every underlying write starts at the then-current end of file.
@effects(filesystem)
pub fn Result<File, FileError> open_append(ref CStr path) {
    return open_with(path, raw_open_options {
        .read = 0,
        .write = 1,
        .create = 1,
        .truncate = 0,
        .exclusive = 0,
        .append = 1,
    });
}

/// Opens an existing file for reading.
@effects(filesystem)
pub fn Result<File, FileError> open_read(ref CStr path) {
    return open_with(path, raw_open_options {
        .read = 1,
        .write = 0,
        .create = 0,
        .truncate = 0,
        .exclusive = 0,
        .append = 0,
    });
}

/// Opens an existing file for reading and writing without truncating it.
@effects(filesystem)
pub fn Result<File, FileError> open_update(ref CStr path) {
    return open_with(path, raw_open_options {
        .read = 1,
        .write = 1,
        .create = 0,
        .truncate = 0,
        .exclusive = 0,
        .append = 0,
    });
}

/// Removes one existing file path without closing or changing any open File owner.
@effects(filesystem)
pub fn Result<i32, FileError> remove_file(ref CStr path) {
    let raw_file_result result = unsafe {
        file_remove_raw(path as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Removes one existing file at a bounded UTF-8 path without allocating a CString.
@effects(filesystem)
pub fn Result<i32, FileError> remove_file_utf8(ref str path) {
    let raw_file_result result = unsafe {
        file_remove_utf8_raw(path as ptr u8, path.len)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Creates exactly one new directory without creating missing parents.
@effects(filesystem)
pub fn Result<i32, FileError> create_dir(ref CStr path) {
    let raw_file_result result = unsafe {
        directory_create_raw(path as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Creates every missing directory component and accepts an existing directory.
/// A later failure preserves any prefix directories created by this call.
@effects(filesystem)
pub fn Result<i32, FileError> create_dir_all(ref CStr path) {
    let raw_file_result result = unsafe {
        directory_create_all_raw(path as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Removes exactly one existing empty directory without recursion.
@effects(filesystem)
pub fn Result<i32, FileError> remove_dir(ref CStr path) {
    let raw_file_result result = unsafe {
        directory_remove_raw(path as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Recursively removes one directory tree without traversing observed reparse-point children.
/// Success and failure report the number of filesystem objects already removed, including root.
@effects(filesystem)
pub fn Result<usize, FileError> remove_dir_all(ref CStr path) {
    let raw_file_result result = unsafe {
        directory_remove_all_raw(path as ptr u8)
    };
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    };
}

/// Renames one existing directory without replacing the destination or copying across volumes.
@effects(filesystem)
pub fn Result<i32, FileError> rename_dir(ref CStr source, ref CStr destination) {
    let raw_file_result result = unsafe {
        directory_rename_raw(source as ptr u8, destination as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Renames one existing file without replacing the destination or copying across volumes.
@effects(filesystem)
pub fn Result<i32, FileError> rename_file(ref CStr source, ref CStr destination) {
    let raw_file_result result = unsafe {
        file_rename_raw(source as ptr u8, destination as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Publishes a prepared file by replacing one destination name on the same filesystem.
/// Write, sync and close the replacement first; this operation does not flush file data.
/// Power-loss durability and recovery policy remain the caller's responsibility.
@effects(filesystem)
pub fn Result<i32, FileError> replace_file(ref CStr replacement, ref CStr replaced) {
    let raw_file_result result = unsafe {
        file_replace_raw(replacement as ptr u8, replaced as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Publishes a prepared file through UTF-8 paths with the same contract as replace_file.
@effects(filesystem)
pub fn Result<i32, FileError> replace_file_utf8(ref str replacement, ref str replaced) {
    let raw_file_result result = unsafe {
        file_replace_utf8_raw(replacement as ptr u8, replacement.len, replaced as ptr u8, replaced.len)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Writes and syncs an exclusive staging file, then closes it before publication.
/// The caller must provide distinct paths in the same directory and coordinate its writers.
/// After creation, a failed save preserves the staging file for recovery.
@effects(filesystem)
pub fn Result<i32, FileSaveError> save_file_utf8(ref str destination, ref str staging, ref u8[] data) {
    let ref u8[] destination_bytes = text::as_bytes(destination);
    let ref u8[] staging_bytes = text::as_bytes(staging);
    if (!save_path_valid(destination_bytes) || !save_path_valid(staging_bytes) ||
        bytes::equal(destination_bytes, staging_bytes)) {
        return .err(save_error(.Paths, FileError { .status = 2, .os_code = 0, .completed = 0 }));
    }
    var File file = switch (create_new_utf8(staging)) {
        case .ok(file): { file }
        case .err(error): { return .err(save_error(.Create, error)); }
    };
    let Result<i32, FileSaveError> prepared = prepare_save(ref mut file, data);
    let Option<FileError> close_error = switch (close(file)) {
        case .ok(_): { .none }
        case .err(error): { .some(error) }
    };
    switch (prepared) {
        case .ok(_): {}
        case .err(error): {
            return .err(FileSaveError {
                .stage = error.stage, .cause = error.cause, .close_error = close_error,
            });
        }
    };
    switch (close_error) {
        case .none: {}
        case .some(error): { return .err(save_error(.Close, error)); }
    };
    return switch (replace_file_utf8(staging, destination)) {
        case .ok(_): { .ok(0) }
        case .err(error): { .err(save_error(.Replace, error)) }
    };
}

fn bool save_path_valid(ref u8[] path) {
    if (path.len == 0 || path.len > 4095) { return false; }
    var usize index = 0;
    while (index < path.len) {
        if (path[index] == 0) { return false; }
        index += 1;
    }
    return true;
}

fn FileSaveError save_error(FileSaveStage stage, FileError cause) {
    return FileSaveError { .stage = stage, .cause = cause, .close_error = .none };
}

@effects(filesystem)
fn Result<i32, FileSaveError> prepare_save(ref mut File file, ref u8[] data) {
    switch (write_all(file, data)) {
        case .ok(_): {}
        case .err(error): { return .err(save_error(.Write, error)); }
    };
    return switch (sync(file)) {
        case .ok(_): { .ok(0) }
        case .err(error): { .err(save_error(.Sync, error)) }
    };
}

/// Creates a second name for one existing file without replacing the destination.
@effects(filesystem)
pub fn Result<i32, FileError> hard_link(ref CStr source, ref CStr destination) {
    let raw_file_result result = unsafe {
        file_hard_link_raw(source as ptr u8, destination as ptr u8)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Copies one existing file's bytes into a newly created destination without replacing it.
/// A later failure preserves the completed destination prefix reported by FileError.
@effects(filesystem)
pub fn Result<usize, FileError> copy_file_bytes(ref CStr source, ref CStr destination) {
    let raw_file_result result = unsafe {
        file_copy_bytes_raw(source as ptr u8, destination as ptr u8)
    };
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    };
}

/// Performs at most one underlying write and returns its exact completed byte count.
@effects(filesystem)
pub fn Result<usize, FileError> write(ref mut File file, ref u8[] bytes) {
    let raw_file_result result = unsafe {
        file_write_raw(file as ptr mut void, bytes as ptr u8, bytes.len)
    };
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    };
}

/// Writes every byte or reports how many bytes completed before failure.
@effects(filesystem)
pub fn Result<usize, FileError> write_all(ref mut File file, ref u8[] bytes) {
    let raw_file_result result = unsafe {
        file_write_all_raw(file as ptr mut void, bytes as ptr u8, bytes.len)
    };
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    };
}

/// Reads at most buffer.len bytes; a successful zero count is end-of-file.
@effects(filesystem)
pub fn Result<usize, FileError> read(ref mut File file, ref mut u8[] buffer) {
    let raw_file_result result = unsafe {
        file_read_raw(file as ptr mut void, buffer as ptr mut u8, buffer.len)
    };
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    };
}

/// Tracks one file's read-ahead window in a caller-owned scratch buffer.
pub resource RecordReader {
    u8 delimiter;
    usize maximum;
    usize next;
    usize end;
    bool discarding;
    bool eof;

    cleanup {}
}

pub enum RecordRead {
    Record { usize length; };
    End;
    Skipping;
}

pub enum ReadRecordError {
    ScratchTooSmall { usize required; };
    OutputTooSmall { usize required; };
    LimitExceeded { usize written; };
    ReadFailed { FileError cause; usize written; };
}

/// Starts a record stream at the file's current position on the first read.
pub fn RecordReader record_reader(u8 delimiter, usize maximum) {
    return RecordReader {
        .delimiter = delimiter, .maximum = maximum,
        .next = 0, .end = 0, .discarding = false, .eof = false,
    };
}

/// Copies one delimiter-excluded record into output without growing either buffer.
/// Keep the same file, cursor and scratch contents between calls.
/// After an oversized or partially read record, skips its tail one window at a time.
@effects(filesystem)
pub fn Result<RecordRead, ReadRecordError> read_record(
    ref mut RecordReader reader, ref mut File file, ref mut u8[] scratch, ref mut u8[] output
) {
    if (output.len < reader.maximum) {
        return .err(.OutputTooSmall { .required = reader.maximum });
    }
    let usize required = if (reader.next < reader.end) { reader.end } else { 1 };
    if (scratch.len < required) {
        return .err(.ScratchTooSmall { .required = required });
    }
    var usize written = 0;
    while (true) {
        if (reader.next == reader.end) {
            if (!reader.eof) {
                let usize count = switch (read(file, scratch)) {
                    case .ok(count): { count }
                    case .err(cause): {
                        if (written != 0) { reader.discarding = true; }
                        return .err(.ReadFailed { .cause = cause, .written = written });
                    }
                };
                reader.next = 0;
                reader.end = count;
                reader.eof = count == 0;
            }
            if (reader.eof) {
                reader.discarding = false;
                return if (written == 0) { .ok(.End) } else { .ok(.Record { .length = written }) };
            }
        }
        while (reader.next < reader.end) {
            let u8 byte = scratch[reader.next];
            reader.next += 1;
            if (byte == reader.delimiter) {
                if (!reader.discarding) { return .ok(.Record { .length = written }); }
                reader.discarding = false;
                break;
            }
            if (!reader.discarding) {
                if (written == reader.maximum) {
                    reader.discarding = true;
                    return .err(.LimitExceeded { .written = written });
                }
                output[written] = byte;
                written += 1;
            }
        }
        if (reader.discarding) { return .ok(.Skipping); }
    }
    return .ok(.End);
}

/// Fills buffer or reports an incomplete prefix as status 7.
@effects(filesystem)
pub fn Result<usize, FileError> read_exact(ref mut File file, ref mut u8[] buffer) {
    let raw_file_result result = unsafe {
        file_read_exact_raw(file as ptr mut void, buffer as ptr mut u8, buffer.len)
    };
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    };
}

/// Reads at most maximum bytes once and appends only the initialized result to buffer.
/// End-of-file succeeds with zero and leaves the initialized prefix unchanged.
@effects(filesystem)
pub fn Result<usize, ReadAppendError> read_append(
    ref mut File file,
    ref mut bytes::Buffer buffer,
    usize maximum
) {
    let raw_file_buffer_result result = unsafe {
        file_read_append_raw(file as ptr mut void, buffer as ptr mut void, maximum)
    };
    return if (result.file_status == 0 && result.allocation_status == 0) {
        .ok(result.count)
    } else {
        .err(read_append_error(result))
    };
}

/// Reads from the current position through end-of-file and appends every initialized byte.
/// A failure preserves the prefix appended by earlier completed reads.
@effects(filesystem)
pub fn Result<usize, ReadAppendError> read_to_end(
    ref mut File file,
    ref mut bytes::Buffer buffer
) {
    var usize total = 0;
    var usize maximum = 65536;
    while (true) {
        let usize count = read_append(file, buffer, maximum)?;
        total += count;
        if (count == 0) {
            return .ok(total);
        }
        if (count < maximum) {
            maximum -= count;
        } else {
            maximum = 65536;
        }
    }
    return .ok(total);
}

/// Describes why a bounded read stopped and how many bytes it appended.
pub enum ReadToEndLimitedError {
    LimitExceeded { usize appended; };
    ReadFailed { ReadAppendError cause; usize appended; };
}

/// Appends up to maximum new bytes from the current file position.
/// At the limit, a one-byte read distinguishes EOF from excess input. An excess byte
/// is consumed from the file but is not appended. Errors retain every completed append.
@effects(filesystem)
pub fn Result<usize, ReadToEndLimitedError> read_to_end_limited(
    ref mut File file, ref mut bytes::Buffer buffer, usize maximum
) {
    var usize total = 0;
    while (total < maximum) {
        let usize remaining = maximum - total;
        let usize window = if (remaining < 65536) { remaining } else { 65536 };
        let usize count = switch (read_append(file, buffer, window)) {
            case .ok(n): { n }
            case .err(cause): { return .err(.ReadFailed { .cause = cause, .appended = total }); }
        };
        if (count == 0) { return .ok(total); }
        total += count;
    }
    var u8[1] probe = [0];
    return switch (read(file, ref mut probe)) {
        case .ok(count): {
            if (count == 0) { .ok(total) } else { .err(.LimitExceeded { .appended = total }) }
        }
        case .err(error): {
            let ReadAppendError cause = ReadAppendError {
                .file_status = error.status, .os_code = error.os_code, .allocation_status = 0,
            };
            .err(.ReadFailed { .cause = cause, .appended = total })
        }
    };
}

/// Returns the current absolute byte position.
@effects(filesystem)
pub fn Result<usize, FileError> position(ref mut File file) {
    let raw_file_position_result result = unsafe {
        file_position_raw(file as ptr mut void)
    };
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    };
}

/// Returns the file length in bytes without changing its current position.
@effects(filesystem)
pub fn Result<usize, FileError> size(ref File file) {
    let raw_file_size_result result = unsafe {
        file_size_raw(file as ptr void)
    };
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    };
}

/// Returns the target-neutral kind of the object behind this open handle.
@effects(filesystem)
pub fn Result<FileKind, FileError> kind(ref File file) {
    let raw_file_kind_result result = unsafe {
        file_kind_raw(file as ptr void)
    };
    return if (result.status != 0) {
        .err(kind_error(result))
    } else if (result.kind == 1) {
        .ok(.Disk)
    } else if (result.kind == 2) {
        .ok(.Character)
    } else if (result.kind == 3) {
        .ok(.Pipe)
    } else {
        .ok(.Unknown)
    };
}

/// Reports whether the object behind this open handle currently has read-only metadata.
@effects(filesystem)
pub fn Result<bool, FileError> is_read_only(ref File file) {
    let raw_file_attribute_result result = unsafe {
        file_read_only_raw(file as ptr void)
    };
    return if (result.status == 0) {
        .ok(result.enabled != 0)
    } else {
        .err(attribute_error(result))
    };
}

/// Changes only the read-only attribute of the object behind this open handle.
/// The handle must have target permission to write file attributes.
@effects(filesystem)
pub fn Result<bool, FileError> set_read_only(ref mut File file, bool enabled) {
    let raw_file_attribute_result result = unsafe {
        file_set_read_only_raw(file as ptr mut void, if (enabled) { 1 } else { 0 })
    };
    return if (result.status == 0) {
        .ok(result.enabled != 0)
    } else {
        .err(attribute_error(result))
    };
}

/// Returns the current number of hard links to the object behind this open handle.
@effects(filesystem)
pub fn Result<usize, FileError> hard_link_count(ref File file) {
    let raw_file_size_result result = unsafe {
        file_hard_link_count_raw(file as ptr void)
    };
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    };
}

/// Returns the file-system-reported allocation length for the object behind this open handle.
/// This momentary value is not a portable physical-disk-usage or compression accounting promise.
@effects(filesystem)
pub fn Result<usize, FileError> allocated_size(ref File file) {
    let raw_file_size_result result = unsafe {
        file_allocated_size_raw(file as ptr void)
    };
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    };
}

/// Collects the current size, allocation, link, kind, and read-only observations.
/// External mutation may occur between fields; this is not an atomic snapshot.
@effects(filesystem)
pub fn Result<FileMetadata, FileError> metadata(ref File file) {
    let usize observed_size = size(file)?;
    let usize observed_allocated_size = allocated_size(file)?;
    let usize observed_hard_link_count = hard_link_count(file)?;
    let FileKind observed_kind = kind(file)?;
    let bool observed_read_only = is_read_only(file)?;
    return .ok(FileMetadata {
        .size = observed_size,
        .allocated_size = observed_allocated_size,
        .hard_link_count = observed_hard_link_count,
        .kind = observed_kind,
        .read_only = observed_read_only,
    });
}

/// Observes whether one bounded path currently names a file, directory, or other object.
/// This snapshot is not a persistent identity, authorization decision, or race-free precheck.
@effects(filesystem)
pub fn Result<PathKind, FileError> path_kind(ref CStr path) {
    let raw_file_kind_result result = unsafe {
        file_path_kind_raw(path as ptr u8)
    };
    return if (result.status != 0) {
        .err(kind_error(result))
    } else if (result.kind == 1) {
        .ok(.File)
    } else if (result.kind == 2) {
        .ok(.Directory)
    } else {
        .ok(.Other)
    };
}

/// Reports whether kind names an ordinary file path.
pub fn bool path_kind_is_file(PathKind kind) {
    return switch (kind) {
        case .File : { true }
        case .Directory : { false }
        case .Other : { false }
    };
}

/// Reports whether kind names a directory path.
pub fn bool path_kind_is_directory(PathKind kind) {
    return switch (kind) {
        case .File : { false }
        case .Directory : { true }
        case .Other : { false }
    };
}

/// Reports whether kind names an ordinary disk file.
pub fn bool kind_is_disk(FileKind kind) {
    return switch (kind) {
        case .Unknown : { false }
        case .Disk : { true }
        case .Character : { false }
        case .Pipe : { false }
    };
}

/// Reports whether kind names a character device such as a console.
pub fn bool kind_is_character(FileKind kind) {
    return switch (kind) {
        case .Unknown : { false }
        case .Disk : { false }
        case .Character : { true }
        case .Pipe : { false }
    };
}

/// Reports whether kind names a socket, named pipe, or anonymous pipe.
pub fn bool kind_is_pipe(FileKind kind) {
    return switch (kind) {
        case .Unknown : { false }
        case .Disk : { false }
        case .Character : { false }
        case .Pipe : { true }
    };
}

/// Reports whether the target could not classify kind more specifically.
pub fn bool kind_is_unknown(FileKind kind) {
    return switch (kind) {
        case .Unknown : { true }
        case .Disk : { false }
        case .Character : { false }
        case .Pipe : { false }
    };
}

/// Observes the opened file's volume and 128-bit target identifier.
/// The value is for bounded equality checks, not persistence or authorization.
@effects(filesystem)
pub fn Result<FileId, FileError> file_id(ref File file) {
    var raw_file_id value = raw_file_id {
        .volume_low = 0,
        .volume_high = 0,
        .file_low_0 = 0,
        .file_low_1 = 0,
        .file_high_0 = 0,
        .file_high_1 = 0,
    };
    let raw_file_result result = unsafe {
        file_id_raw(file as ptr void, ref mut value as ptr mut raw_file_id)
    };
    return if (result.status != 0) {
        .err(file_error(result))
    } else {
        .ok(FileId {
            .volume_low = value.volume_low,
            .volume_high = value.volume_high,
            .file_low_0 = value.file_low_0,
            .file_low_1 = value.file_low_1,
            .file_high_0 = value.file_high_0,
            .file_high_1 = value.file_high_1,
        })
    };
}

/// Reports whether two bounded observations identify the same file on one computer.
pub fn bool file_id_equal(ref FileId left, ref FileId right) {
    return left.volume_low == right.volume_low &&
        left.volume_high == right.volume_high &&
        left.file_low_0 == right.file_low_0 &&
        left.file_low_1 == right.file_low_1 &&
        left.file_high_0 == right.file_high_0 &&
        left.file_high_1 == right.file_high_1;
}

/// Changes the file length without changing its current position.
/// Bytes added by extending a file have unspecified contents until written.
@effects(filesystem)
pub fn Result<usize, FileError> set_len(ref mut File file, usize length) {
    let raw_file_size_result result = unsafe {
        file_set_len_raw(file as ptr mut void, length)
    };
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    };
}

/// Moves to one absolute byte position from the start and returns that position.
@effects(filesystem)
pub fn Result<usize, FileError> seek_start(ref mut File file, usize offset) {
    let raw_file_position_result result = unsafe {
        file_seek_start_raw(file as ptr mut void, offset)
    };
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    };
}

/// Moves by one signed byte delta from the current position and returns the absolute position.
@effects(filesystem)
pub fn Result<usize, FileError> seek_current(ref mut File file, i32 offset) {
    let raw_file_position_result result = unsafe {
        file_seek_current_raw(file as ptr mut void, offset)
    };
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    };
}

/// Moves by one signed byte delta from the current end of file and returns the absolute position.
/// Moving beyond the end changes only the cursor until a later write or length change.
@effects(filesystem)
pub fn Result<usize, FileError> seek_end(ref mut File file, i32 offset) {
    let raw_file_position_result result = unsafe {
        file_seek_end_raw(file as ptr mut void, offset)
    };
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    };
}

/// Synchronizes buffered file contents with the operating system.
@effects(filesystem)
pub fn Result<i32, FileError> sync(ref mut File file) {
    let raw_file_result result = unsafe {
        file_sync_raw(file as ptr mut void)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Consumes the file and attempts one close; success and failure both leave it closed.
@effects(filesystem)
pub fn Result<i32, FileError> close(File input) {
    var File file = input;
    let raw_file_result result = unsafe {
        file_close_raw(ref mut file as ptr mut void)
    };
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    };
}

/// Returns the stable file status carried by error.
pub fn u32 error_status(FileError error) {
    return error.status;
}

/// Classifies an error without modifying its status, native code or progress.
pub fn FileErrorKind error_kind(FileError error) {
    if (error.status == 1) {
        let u32 kind = unsafe { classify_os_error_raw(error.os_code) };
        if (kind == 1) { return .NotFound; }
        if (kind == 2) { return .AlreadyExists; }
        if (kind == 3) { return .PermissionDenied; }
        if (kind == 4) { return .PathTooLong; }
    }
    if (error.status == 2) { return .InvalidArgument; }
    if (error.status == 3) { return .Closed; }
    if (error.status == 4 && error.os_code == 0) { return .NoProgress; }
    if (error.status == 5) { return .InvalidEncoding; }
    if (error.status == 6) {
        if (error.os_code == 0) { return .PathTooLong; }
        let u32 kind = unsafe { classify_os_error_raw(error.os_code) };
        if (kind == 4) { return .PathTooLong; }
        if (kind == 5) { return .BufferTooSmall; }
    }
    if (error.status == 7) { return .UnexpectedEof; }
    return .Other;
}

/// Returns the target operating-system status carried by error.
pub fn u32 error_os_code(FileError error) {
    return error.os_code;
}

/// Returns operation progress; next_dir buffer shortage reports required name bytes.
pub fn usize error_completed(FileError error) {
    return error.completed;
}

@repr(C)
struct raw_directory_entry_result {
    u32 status;
    u32 os_code;
    usize name_length;
    u32 kind;
    usize size;
    u32 reparse;
}

/// Owns one Windows directory search and its bounded native state allocation.
@effects(filesystem)
pub resource ReadDir {
    usize state;
    u8 open;

    cleanup {
        let u32 dropped = unsafe {
            read_dir_drop_raw(ref mut this as ptr mut void)
        };
    }
}

/// Describes one observed entry; its name was copied to the caller's buffer.
/// has_entry=false means EOF. size is a logical byte count for ordinary files.
pub struct DirEntry {
    bool has_entry;
    usize name_length;
    PathKind kind;
    usize size;
    bool is_reparse;
}

@effects(filesystem)
@link_name("fy_std_windows_read_dir_open_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result read_dir_open_raw(ptr u8 path, usize length, ptr mut void output) ;

@effects(filesystem)
@link_name("fy_std_windows_read_dir_next_v0")
@ffi_unchecked
unsafe extern C fn raw_directory_entry_result read_dir_next_raw(ptr mut void directory, ptr mut u8 name, usize capacity) ;

@effects(filesystem)
@link_name("fy_std_windows_read_dir_close_v0")
@ffi_unchecked
unsafe extern C fn raw_file_result read_dir_close_raw(ptr mut void directory) ;

@effects(filesystem)
@link_name("fy_std_windows_read_dir_drop_v0")
@ffi_unchecked
unsafe extern C fn u32 read_dir_drop_raw(ptr mut void directory) ;

@effects(filesystem)
fn i32 discard_closed_dir(ReadDir directory) {
    return 0;
}

/// Opens a UTF-8 directory path with one bounded allocation, on Windows AMD64.
/// Rejects observed root/prefix reparse points, wildcard paths and device namespaces.
/// Concurrent path replacement can race with observation; this is not a sandbox.
@effects(filesystem)
pub fn Result<ReadDir, FileError> read_dir_utf8(ref str path) {
    var ReadDir directory = ReadDir { .state = 0, .open = 0 };
    let raw_file_result result = unsafe {
        read_dir_open_raw(path as ptr u8, path.len, ref mut directory as ptr mut void)
    };
    return if (result.status == 0) { .ok(directory) } else {
        let i32 discarded = discard_closed_dir(directory);
        .err(file_error(result))
    };
}

/// Copies the next entry name as UTF-8, without a NUL terminator; skips dot entries.
/// EOF is stable. A short buffer reports required bytes in FileError.completed and
/// leaves the entry pending for retry. Order is filesystem-defined; no snapshot.
@effects(filesystem)
pub fn Result<DirEntry, FileError> next_dir(ref mut ReadDir directory, ref mut u8[] name) {
    let raw_directory_entry_result result = unsafe {
        read_dir_next_raw(directory as ptr mut void, name as ptr mut u8, name.len)
    };
    if (result.status != 0) {
        return .err(FileError {
            .status = result.status, .os_code = result.os_code, .completed = result.name_length,
        });
    }
    let PathKind kind = if (result.kind == 1) { .File } else if (result.kind == 2) {
        .Directory
    } else { .Other };
    return .ok(DirEntry {
        .has_entry = result.kind != 0, .name_length = result.name_length,
        .kind = kind, .size = result.size, .is_reparse = result.reparse != 0,
    });
}

/// Consumes the search and attempts one close; automatic cleanup does not retry.
@effects(filesystem)
pub fn Result<i32, FileError> close_dir(ReadDir input) {
    var ReadDir directory = input;
    let raw_file_result result = unsafe {
        read_dir_close_raw(ref mut directory as ptr mut void)
    };
    return if (result.status == 0) { .ok(0) } else { .err(file_error(result)) };
}

/// Returns the stable file status from an owned-buffer read failure, or zero otherwise.
pub fn u32 read_append_error_file_status(ReadAppendError error) {
    return error.file_status;
}

/// Returns the target operating-system status from an owned-buffer read failure.
pub fn u32 read_append_error_os_code(ReadAppendError error) {
    return error.os_code;
}

/// Returns the stable allocation status from an owned-buffer read failure, or zero otherwise.
pub fn u32 read_append_error_allocation_status(ReadAppendError error) {
    return error.allocation_status;
}
