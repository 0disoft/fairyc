use std.bytes as bytes
use std.text as text

@repr(C)
struct raw_file_result {
    status: u32
    os_code: u32
    count: usize
}

@repr(C)
struct raw_file_position_result {
    status: u32
    os_code: u32
    position: usize
}

@repr(C)
struct raw_file_size_result {
    status: u32
    os_code: u32
    size: usize
}

@repr(C)
struct raw_file_kind_result {
    status: u32
    os_code: u32
    kind: u32
}

@repr(C)
struct raw_file_attribute_result {
    status: u32
    os_code: u32
    enabled: u32
}

@repr(C)
struct raw_file_buffer_result {
    file_status: u32
    os_code: u32
    allocation_status: u32
    count: usize
}

@repr(C)
struct raw_file_id {
    volume_low: u32
    volume_high: u32
    file_low_0: u32
    file_low_1: u32
    file_high_0: u32
    file_high_1: u32
}

@repr(C)
struct raw_open_options {
    read: u8
    write: u8
    create: u8
    truncate: u8
    exclusive: u8
    append: u8
}

/// Reports a stable status, OS code and operation-specific progress or required count.
export struct FileError {
    status: u32
    os_code: u32
    completed: usize
}

export enum FileSaveStage {
    Paths
    Create
    Write
    Sync
    Close
    Replace
}

/// The first failed stage, its original error, and a later close failure if both failed.
export struct FileSaveError {
    stage: FileSaveStage
    cause: FileError
    close_error: option[FileError]
}

/// Portable classification of a FileError, with Other for unclassified OS errors.
export enum FileErrorKind {
    NotFound
    AlreadyExists
    PermissionDenied
    InvalidArgument
    Closed
    NoProgress
    InvalidEncoding
    PathTooLong
    BufferTooSmall
    UnexpectedEof
    Other
}

/// Reports the independent file and allocation statuses from an owned-buffer read.
export struct ReadAppendError {
    file_status: u32
    os_code: u32
    allocation_status: u32
}

/// Classifies the object behind one open file handle without exposing target constants.
export enum FileKind {
    Unknown
    Disk
    Character
    Pipe
}

/// Classifies one observed filesystem path without exposing target attributes.
export enum PathKind {
    File
    Directory
    Other
}

/// Identifies one observed file on its Windows volume for bounded equality checks.
export struct FileId {
    volume_low: u32
    volume_high: u32
    file_low_0: u32
    file_low_1: u32
    file_high_0: u32
    file_high_1: u32
}

/// Collects sequential target-neutral observations from one open file handle.
/// The fields are not an atomic filesystem snapshot.
export struct FileMetadata {
    size: usize
    allocated_size: usize
    hard_link_count: usize
    kind: FileKind
    read_only: bool
}

/// Owns one native file handle and closes it automatically at scope exit.
@effects(filesystem)
export resource File {
    handle: usize
    open: u8

    drop {
        dropped: u32 = unsafe {
            file_drop_raw(edit self as *void)
        }
    }
}

@effects(filesystem)
@link_name("fy_std_file_open_v0")
@ffi_unchecked
extern C file_open_raw(path: *const u8, options: *const raw_open_options, output: *void) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_open_utf8_v0")
@ffi_unchecked
extern C file_open_utf8_raw(path: *const u8, length: usize, options: *const raw_open_options, output: *void) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_remove_v0")
@ffi_unchecked
extern C file_remove_raw(path: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_remove_utf8_v0")
@ffi_unchecked
extern C file_remove_utf8_raw(path: *const u8, length: usize) -> raw_file_result

@link_name("fy_std_file_classify_os_error_v0")
extern C classify_os_error_raw(os_code: u32) -> u32

@effects(filesystem)
@link_name("fy_std_windows_directory_create_v0")
@ffi_unchecked
extern C directory_create_raw(path: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_directory_ensure_v0")
@ffi_unchecked
extern C directory_create_all_raw(path: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_directory_remove_v0")
@ffi_unchecked
extern C directory_remove_raw(path: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_dir_remove_all_v0")
@ffi_unchecked
extern C directory_remove_all_raw(path: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_directory_rename_v0")
@ffi_unchecked
extern C directory_rename_raw(source: *const u8, destination: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_file_rename_v0")
@ffi_unchecked
extern C file_rename_raw(source: *const u8, destination: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_replace_v0")
@ffi_unchecked
extern C file_replace_raw(replacement: *const u8, replaced: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_replace_utf8_v0")
@ffi_unchecked
extern C file_replace_utf8_raw(replacement: *const u8, replacement_length: usize, replaced: *const u8, replaced_length: usize) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_file_hard_link_v0")
@ffi_unchecked
extern C file_hard_link_raw(source: *const u8, destination: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_file_copy_bytes_v0")
@ffi_unchecked
extern C file_copy_bytes_raw(source: *const u8, destination: *const u8) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_read_v0")
@ffi_unchecked
extern C file_read_raw(file: *void, buffer: *u8, length: usize) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_read_exact_v0")
@ffi_unchecked
extern C file_read_exact_raw(file: *void, buffer: *u8, length: usize) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_read_append_v0")
@ffi_unchecked
extern C file_read_append_raw(file: *void, buffer: *void, maximum: usize) -> raw_file_buffer_result

@effects(filesystem)
@link_name("fy_std_file_position_v0")
@ffi_unchecked
extern C file_position_raw(file: *void) -> raw_file_position_result

@effects(filesystem)
@link_name("fy_std_file_size_v0")
@ffi_unchecked
extern C file_size_raw(file: *const void) -> raw_file_size_result

@effects(filesystem)
@link_name("fy_std_windows_file_kind_v0")
@ffi_unchecked
extern C file_kind_raw(file: *const void) -> raw_file_kind_result

@effects(filesystem)
@link_name("fy_std_windows_file_read_only_v0")
@ffi_unchecked
extern C file_read_only_raw(file: *const void) -> raw_file_attribute_result

@effects(filesystem)
@link_name("fy_std_windows_file_set_readonly_v0")
@ffi_unchecked
extern C file_set_read_only_raw(file: *void, enabled: u32) -> raw_file_attribute_result

@effects(filesystem)
@link_name("fy_std_windows_file_link_count_v0")
@ffi_unchecked
extern C file_hard_link_count_raw(file: *const void) -> raw_file_size_result

@effects(filesystem)
@link_name("fy_std_windows_file_alloc_size_v0")
@ffi_unchecked
extern C file_allocated_size_raw(file: *const void) -> raw_file_size_result

@effects(filesystem)
@link_name("fy_std_windows_file_path_kind_v0")
@ffi_unchecked
extern C file_path_kind_raw(path: *const u8) -> raw_file_kind_result

@effects(filesystem)
@link_name("fy_std_windows_file_id_v0")
@ffi_unchecked
extern C file_id_raw(file: *const void, output: *raw_file_id) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_file_set_len_v0")
@ffi_unchecked
extern C file_set_len_raw(file: *void, size: usize) -> raw_file_size_result

@effects(filesystem)
@link_name("fy_std_file_seek_start_v0")
@ffi_unchecked
extern C file_seek_start_raw(file: *void, offset: usize) -> raw_file_position_result

@effects(filesystem)
@link_name("fy_std_file_seek_current_v0")
@ffi_unchecked
extern C file_seek_current_raw(file: *void, offset: i32) -> raw_file_position_result

@effects(filesystem)
@link_name("fy_std_file_seek_end_v0")
@ffi_unchecked
extern C file_seek_end_raw(file: *void, offset: i32) -> raw_file_position_result

@effects(filesystem)
@link_name("fy_std_file_write_v0")
@ffi_unchecked
extern C file_write_raw(file: *void, data: *const u8, length: usize) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_write_all_v0")
@ffi_unchecked
extern C file_write_all_raw(file: *void, data: *const u8, length: usize) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_sync_v0")
@ffi_unchecked
extern C file_sync_raw(file: *void) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_close_v0")
@ffi_unchecked
extern C file_close_raw(file: *void) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_file_drop_v0")
@ffi_unchecked
extern C file_drop_raw(file: *void) -> u32

file_error(result: raw_file_result) -> FileError {
    return FileError {
        status: result.status,
        os_code: result.os_code,
        completed: result.count,
    }
}

position_error(result: raw_file_position_result) -> FileError {
    return FileError {
        status: result.status,
        os_code: result.os_code,
        completed: 0,
    }
}

size_error(result: raw_file_size_result) -> FileError {
    return FileError {
        status: result.status,
        os_code: result.os_code,
        completed: 0,
    }
}

kind_error(result: raw_file_kind_result) -> FileError {
    return FileError {
        status: result.status,
        os_code: result.os_code,
        completed: 0,
    }
}

attribute_error(result: raw_file_attribute_result) -> FileError {
    return FileError {
        status: result.status,
        os_code: result.os_code,
        completed: 0,
    }
}

read_append_error(result: raw_file_buffer_result) -> ReadAppendError {
    return ReadAppendError {
        file_status: result.file_status,
        os_code: result.os_code,
        allocation_status: result.allocation_status,
    }
}

@effects(filesystem)
discard_closed(file: File) -> i32 {
    return 0
}

@effects(filesystem)
open_with(path: view CStr, options: raw_open_options) -> result[File, FileError] {
    var file: File = File { handle: 0, open: 0 }
    result: raw_file_result = unsafe {
        file_open_raw(
            path as *const u8,
            view options as *const raw_open_options,
            edit file as *void
        )
    }
    return if (result.status == 0) {
        .ok(move file)
    } else {
        discarded: i32 = discard_closed(move file)
        .err(file_error(result))
    }
}

@effects(filesystem)
open_with_utf8(path: view str, options: raw_open_options) -> result[File, FileError] {
    var file: File = File { handle: 0, open: 0 }
    result: raw_file_result = unsafe {
        file_open_utf8_raw(
            path as *const u8,
            path.len,
            view options as *const raw_open_options,
            edit file as *void
        )
    }
    return if (result.status == 0) {
        .ok(move file)
    } else {
        discarded: i32 = discard_closed(move file)
        .err(file_error(result))
    }
}

/// Creates or truncates a file from valid UTF-8 text without allocation.
@effects(filesystem)
export create_truncate_utf8(path: view str) -> result[File, FileError] {
    return open_with_utf8(path, raw_open_options {
        read: 0,
        write: 1,
        create: 1,
        truncate: 1,
        exclusive: 0,
        append: 0,
    })
}

/// Opens an existing file from valid UTF-8 text without allocation.
@effects(filesystem)
export open_read_utf8(path: view str) -> result[File, FileError] {
    return open_with_utf8(path, raw_open_options {
        read: 1,
        write: 0,
        create: 0,
        truncate: 0,
        exclusive: 0,
        append: 0,
    })
}

/// Creates a writable file, replacing its previous contents when it already exists.
@effects(filesystem)
export create_truncate(path: view CStr) -> result[File, FileError] {
    return open_with(path, raw_open_options {
        read: 0,
        write: 1,
        create: 1,
        truncate: 1,
        exclusive: 0,
        append: 0,
    })
}

/// Creates a new writable file and fails without changing an existing file.
@effects(filesystem)
export create_new(path: view CStr) -> result[File, FileError] {
    return open_with(path, raw_open_options {
        read: 0,
        write: 1,
        create: 1,
        truncate: 0,
        exclusive: 1,
        append: 0,
    })
}

/// Creates a new writable file from UTF-8 text and preserves an existing file on collision.
@effects(filesystem)
export create_new_utf8(path: view str) -> result[File, FileError] {
    return open_with_utf8(path, raw_open_options {
        read: 0,
        write: 1,
        create: 1,
        truncate: 0,
        exclusive: 1,
        append: 0,
    })
}

/// Opens a file for reading and writing, creating it when missing without truncating it.
@effects(filesystem)
export open_or_create(path: view CStr) -> result[File, FileError] {
    return open_with(path, raw_open_options {
        read: 1,
        write: 1,
        create: 1,
        truncate: 0,
        exclusive: 0,
        append: 0,
    })
}

/// Opens a write-only append file, creating it when missing.
/// Every underlying write starts at the then-current end of file.
@effects(filesystem)
export open_append(path: view CStr) -> result[File, FileError] {
    return open_with(path, raw_open_options {
        read: 0,
        write: 1,
        create: 1,
        truncate: 0,
        exclusive: 0,
        append: 1,
    })
}

/// Opens an existing file for reading.
@effects(filesystem)
export open_read(path: view CStr) -> result[File, FileError] {
    return open_with(path, raw_open_options {
        read: 1,
        write: 0,
        create: 0,
        truncate: 0,
        exclusive: 0,
        append: 0,
    })
}

/// Opens an existing file for reading and writing without truncating it.
@effects(filesystem)
export open_update(path: view CStr) -> result[File, FileError] {
    return open_with(path, raw_open_options {
        read: 1,
        write: 1,
        create: 0,
        truncate: 0,
        exclusive: 0,
        append: 0,
    })
}

/// Removes one existing file path without closing or changing any open File owner.
@effects(filesystem)
export remove_file(path: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_remove_raw(path as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Removes one existing file at a bounded UTF-8 path without allocating a CString.
@effects(filesystem)
export remove_file_utf8(path: view str) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_remove_utf8_raw(path as *const u8, path.len)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Creates exactly one new directory without creating missing parents.
@effects(filesystem)
export create_dir(path: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        directory_create_raw(path as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Creates every missing directory component and accepts an existing directory.
/// A later failure preserves any prefix directories created by this call.
@effects(filesystem)
export create_dir_all(path: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        directory_create_all_raw(path as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Removes exactly one existing empty directory without recursion.
@effects(filesystem)
export remove_dir(path: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        directory_remove_raw(path as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Recursively removes one directory tree without traversing observed reparse-point children.
/// Success and failure report the number of filesystem objects already removed, including root.
@effects(filesystem)
export remove_dir_all(path: view CStr) -> result[usize, FileError] {
    result: raw_file_result = unsafe {
        directory_remove_all_raw(path as *const u8)
    }
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    }
}

/// Renames one existing directory without replacing the destination or copying across volumes.
@effects(filesystem)
export rename_dir(source: view CStr, destination: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        directory_rename_raw(source as *const u8, destination as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Renames one existing file without replacing the destination or copying across volumes.
@effects(filesystem)
export rename_file(source: view CStr, destination: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_rename_raw(source as *const u8, destination as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Publishes a prepared file by replacing one destination name on the same filesystem.
/// Write, sync and close the replacement first; this operation does not flush file data.
/// Power-loss durability and recovery policy remain the caller's responsibility.
@effects(filesystem)
export replace_file(replacement: view CStr, replaced: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_replace_raw(replacement as *const u8, replaced as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Publishes a prepared file through UTF-8 paths with the same contract as replace_file.
@effects(filesystem)
export replace_file_utf8(replacement: view str, replaced: view str) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_replace_utf8_raw(replacement as *const u8, replacement.len, replaced as *const u8, replaced.len)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Writes and syncs an exclusive staging file, then closes it before publication.
/// The caller must provide distinct paths in the same directory and coordinate its writers.
/// After creation, a failed save preserves the staging file for recovery.
@effects(filesystem)
export save_file_utf8(destination: view str, staging: view str, data: view []u8) -> result[i32, FileSaveError] {
    destination_bytes: view []u8 = text.as_bytes(destination)
    staging_bytes: view []u8 = text.as_bytes(staging)
    if (!save_path_valid(destination_bytes) || !save_path_valid(staging_bytes) ||
        bytes.equal(destination_bytes, staging_bytes)) {
        return .err(save_error(.Paths, FileError { status: 2, os_code: 0, completed: 0 }))
    }
    var file: File = switch (create_new_utf8(staging)) {
        case .ok(file): { move file }
        case .err(error): { return .err(save_error(.Create, error)) }
    }
    prepared: result[i32, FileSaveError] = prepare_save(edit file, data)
    close_error: option[FileError] = switch (close(move file)) {
        case .ok(_): { .none }
        case .err(error): { .some(error) }
    }
    switch (prepared) {
        case .ok(_): {}
        case .err(error): {
            return .err(FileSaveError {
                stage: error.stage, cause: error.cause, close_error: close_error,
            })
        }
    }
    switch (close_error) {
        case .none: {}
        case .some(error): { return .err(save_error(.Close, error)) }
    }
    return switch (replace_file_utf8(staging, destination)) {
        case .ok(_): { .ok(0) }
        case .err(error): { .err(save_error(.Replace, error)) }
    }
}

save_path_valid(path: view []u8) -> bool {
    if (path.len == 0 || path.len > 4095) { return false }
    var index: usize = 0
    for (index < path.len) {
        if (path[index] == 0) { return false }
        index += 1
    }
    return true
}

save_error(stage: FileSaveStage, cause: FileError) -> FileSaveError {
    return FileSaveError { stage: stage, cause: cause, close_error: .none }
}

@effects(filesystem)
prepare_save(file: edit File, data: view []u8) -> result[i32, FileSaveError] {
    switch (write_all(file, data)) {
        case .ok(_): {}
        case .err(error): { return .err(save_error(.Write, error)) }
    }
    return switch (sync(file)) {
        case .ok(_): { .ok(0) }
        case .err(error): { .err(save_error(.Sync, error)) }
    }
}

/// Creates a second name for one existing file without replacing the destination.
@effects(filesystem)
export hard_link(source: view CStr, destination: view CStr) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_hard_link_raw(source as *const u8, destination as *const u8)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Copies one existing file's bytes into a newly created destination without replacing it.
/// A later failure preserves the completed destination prefix reported by FileError.
@effects(filesystem)
export copy_file_bytes(source: view CStr, destination: view CStr) -> result[usize, FileError] {
    result: raw_file_result = unsafe {
        file_copy_bytes_raw(source as *const u8, destination as *const u8)
    }
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    }
}

/// Performs at most one underlying write and returns its exact completed byte count.
@effects(filesystem)
export write(file: edit File, bytes: view []u8) -> result[usize, FileError] {
    result: raw_file_result = unsafe {
        file_write_raw(file as *void, bytes as *const u8, (bytes).len)
    }
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    }
}

/// Writes every byte or reports how many bytes completed before failure.
@effects(filesystem)
export write_all(file: edit File, bytes: view []u8) -> result[usize, FileError] {
    result: raw_file_result = unsafe {
        file_write_all_raw(file as *void, bytes as *const u8, (bytes).len)
    }
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    }
}

/// Reads at most buffer.len bytes; a successful zero count is end-of-file.
@effects(filesystem)
export read(file: edit File, buffer: edit []u8) -> result[usize, FileError] {
    result: raw_file_result = unsafe {
        file_read_raw(file as *void, buffer as *u8, buffer.len)
    }
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    }
}

/// Tracks one file's read-ahead window in a caller-owned scratch buffer.
export resource RecordReader {
    delimiter: u8
    maximum: usize
    next: usize
    end: usize
    discarding: bool
    eof: bool

    drop {}
}

export enum RecordRead {
    Record { length: usize }
    End
    Skipping
}

export enum ReadRecordError {
    ScratchTooSmall { required: usize }
    OutputTooSmall { required: usize }
    LimitExceeded { written: usize }
    ReadFailed { cause: FileError
        written: usize }
}

/// Starts a record stream at the file's current position on the first read.
export record_reader(delimiter: u8, maximum: usize) -> RecordReader {
    return RecordReader {
        delimiter: delimiter, maximum: maximum,
        next: 0, end: 0, discarding: false, eof: false,
    }
}

/// Copies one delimiter-excluded record into output without growing either buffer.
/// Keep the same file, cursor and scratch contents between calls.
/// After an oversized or partially read record, skips its tail one window at a time.
@effects(filesystem)
export read_record(reader: edit RecordReader, file: edit File, scratch: edit []u8, output: edit []u8) -> result[RecordRead, ReadRecordError] {
    if (output.len < reader.maximum) {
        return .err(.OutputTooSmall { required: reader.maximum })
    }
    required: usize = if (reader.next < reader.end) { reader.end } else { 1 }
    if (scratch.len < required) {
        return .err(.ScratchTooSmall { required: required })
    }
    var written: usize = 0
    for (true) {
        if (reader.next == reader.end) {
            if (!reader.eof) {
                count: usize = switch (read(file, scratch)) {
                    case .ok(count): { count }
                    case .err(cause): {
                        if (written != 0) { reader.discarding = true }
                        return .err(.ReadFailed { cause: cause, written: written })
                    }
                }
                reader.next = 0
                reader.end = count
                reader.eof = count == 0
            }
            if (reader.eof) {
                reader.discarding = false
                return if (written == 0) { .ok(.End) } else { .ok(.Record { length: written }) }
            }
        }
        for (reader.next < reader.end) {
            byte: u8 = scratch[reader.next]
            reader.next += 1
            if (byte == reader.delimiter) {
                if (!reader.discarding) { return .ok(.Record { length: written }) }
                reader.discarding = false
                break
            }
            if (!reader.discarding) {
                if (written == reader.maximum) {
                    reader.discarding = true
                    return .err(.LimitExceeded { written: written })
                }
                output[written] = byte
                written += 1
            }
        }
        if (reader.discarding) { return .ok(.Skipping) }
    }
    return .ok(.End)
}

/// Fills buffer or reports an incomplete prefix as status 7.
@effects(filesystem)
export read_exact(file: edit File, buffer: edit []u8) -> result[usize, FileError] {
    result: raw_file_result = unsafe {
        file_read_exact_raw(file as *void, buffer as *u8, buffer.len)
    }
    return if (result.status == 0) {
        .ok(result.count)
    } else {
        .err(file_error(result))
    }
}

/// Reads at most maximum bytes once and appends only the initialized result to buffer.
/// End-of-file succeeds with zero and leaves the initialized prefix unchanged.
@effects(filesystem)
export read_append(file: edit File, buffer: edit bytes.Buffer, maximum: usize) -> result[usize, ReadAppendError] {
    result: raw_file_buffer_result = unsafe {
        file_read_append_raw(file as *void, buffer as *void, maximum)
    }
    return if (result.file_status == 0 && result.allocation_status == 0) {
        .ok(result.count)
    } else {
        .err(read_append_error(result))
    }
}

/// Reads from the current position through end-of-file and appends every initialized byte.
/// A failure preserves the prefix appended by earlier completed reads.
@effects(filesystem)
export read_to_end(file: edit File, buffer: edit bytes.Buffer) -> result[usize, ReadAppendError] {
    var total: usize = 0
    var maximum: usize = 65536
    for (true) {
        count: usize = try read_append(file, buffer, maximum)
        total += count
        if (count == 0) {
            return .ok(total)
        }
        if (count < maximum) {
            maximum -= count
        } else {
            maximum = 65536
        }
    }
    return .ok(total)
}

/// Describes why a bounded read stopped and how many bytes it appended.
export enum ReadToEndLimitedError {
    LimitExceeded { appended: usize }
    ReadFailed { cause: ReadAppendError
        appended: usize }
}

/// Appends up to maximum new bytes from the current file position.
/// At the limit, a one-byte read distinguishes EOF from excess input. An excess byte
/// is consumed from the file but is not appended. Errors retain every completed append.
@effects(filesystem)
export read_to_end_limited(file: edit File, buffer: edit bytes.Buffer, maximum: usize) -> result[usize, ReadToEndLimitedError] {
    var total: usize = 0
    for (total < maximum) {
        remaining: usize = maximum - total
        window: usize = if (remaining < 65536) { remaining } else { 65536 }
        count: usize = switch (read_append(file, buffer, window)) {
            case .ok(n): { n }
            case .err(cause): { return .err(.ReadFailed { cause: cause, appended: total }) }
        }
        if (count == 0) { return .ok(total) }
        total += count
    }
    var probe: [1]u8 = [0]
    return switch (read(file, edit probe)) {
        case .ok(count): {
            if (count == 0) { .ok(total) } else { .err(.LimitExceeded { appended: total }) }
        }
        case .err(error): {
            cause: ReadAppendError = ReadAppendError {
                file_status: error.status, os_code: error.os_code, allocation_status: 0,
            }
            .err(.ReadFailed { cause: cause, appended: total })
        }
    }
}

/// Returns the current absolute byte position.
@effects(filesystem)
export position(file: edit File) -> result[usize, FileError] {
    result: raw_file_position_result = unsafe {
        file_position_raw(file as *void)
    }
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    }
}

/// Returns the file length in bytes without changing its current position.
@effects(filesystem)
export size(file: view File) -> result[usize, FileError] {
    result: raw_file_size_result = unsafe {
        file_size_raw(file as *const void)
    }
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    }
}

/// Returns the target-neutral kind of the object behind this open handle.
@effects(filesystem)
export kind(file: view File) -> result[FileKind, FileError] {
    result: raw_file_kind_result = unsafe {
        file_kind_raw(file as *const void)
    }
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
    }
}

/// Reports whether the object behind this open handle currently has read-only metadata.
@effects(filesystem)
export is_read_only(file: view File) -> result[bool, FileError] {
    result: raw_file_attribute_result = unsafe {
        file_read_only_raw(file as *const void)
    }
    return if (result.status == 0) {
        .ok(result.enabled != 0)
    } else {
        .err(attribute_error(result))
    }
}

/// Changes only the read-only attribute of the object behind this open handle.
/// The handle must have target permission to write file attributes.
@effects(filesystem)
export set_read_only(file: edit File, enabled: bool) -> result[bool, FileError] {
    result: raw_file_attribute_result = unsafe {
        file_set_read_only_raw(file as *void, if (enabled) { 1 } else { 0 })
    }
    return if (result.status == 0) {
        .ok(result.enabled != 0)
    } else {
        .err(attribute_error(result))
    }
}

/// Returns the current number of hard links to the object behind this open handle.
@effects(filesystem)
export hard_link_count(file: view File) -> result[usize, FileError] {
    result: raw_file_size_result = unsafe {
        file_hard_link_count_raw(file as *const void)
    }
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    }
}

/// Returns the file-system-reported allocation length for the object behind this open handle.
/// This momentary value is not a portable physical-disk-usage or compression accounting promise.
@effects(filesystem)
export allocated_size(file: view File) -> result[usize, FileError] {
    result: raw_file_size_result = unsafe {
        file_allocated_size_raw(file as *const void)
    }
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    }
}

/// Collects the current size, allocation, link, kind, and read-only observations.
/// External mutation may occur between fields; this is not an atomic snapshot.
@effects(filesystem)
export metadata(file: view File) -> result[FileMetadata, FileError] {
    observed_size: usize = try size(file)
    observed_allocated_size: usize = try allocated_size(file)
    observed_hard_link_count: usize = try hard_link_count(file)
    observed_kind: FileKind = try kind(file)
    observed_read_only: bool = try is_read_only(file)
    return .ok(FileMetadata {
        size: observed_size,
        allocated_size: observed_allocated_size,
        hard_link_count: observed_hard_link_count,
        kind: observed_kind,
        read_only: observed_read_only,
    })
}

/// Observes whether one bounded path currently names a file, directory, or other object.
/// This snapshot is not a persistent identity, authorization decision, or race-free precheck.
@effects(filesystem)
export path_kind(path: view CStr) -> result[PathKind, FileError] {
    result: raw_file_kind_result = unsafe {
        file_path_kind_raw(path as *const u8)
    }
    return if (result.status != 0) {
        .err(kind_error(result))
    } else if (result.kind == 1) {
        .ok(.File)
    } else if (result.kind == 2) {
        .ok(.Directory)
    } else {
        .ok(.Other)
    }
}

/// Reports whether kind names an ordinary file path.
export path_kind_is_file(kind: PathKind) -> bool {
    return switch (kind) {
        case .File : { true }
        case .Directory : { false }
        case .Other : { false }
    }
}

/// Reports whether kind names a directory path.
export path_kind_is_directory(kind: PathKind) -> bool {
    return switch (kind) {
        case .File : { false }
        case .Directory : { true }
        case .Other : { false }
    }
}

/// Reports whether kind names an ordinary disk file.
export kind_is_disk(kind: FileKind) -> bool {
    return switch (kind) {
        case .Unknown : { false }
        case .Disk : { true }
        case .Character : { false }
        case .Pipe : { false }
    }
}

/// Reports whether kind names a character device such as a console.
export kind_is_character(kind: FileKind) -> bool {
    return switch (kind) {
        case .Unknown : { false }
        case .Disk : { false }
        case .Character : { true }
        case .Pipe : { false }
    }
}

/// Reports whether kind names a socket, named pipe, or anonymous pipe.
export kind_is_pipe(kind: FileKind) -> bool {
    return switch (kind) {
        case .Unknown : { false }
        case .Disk : { false }
        case .Character : { false }
        case .Pipe : { true }
    }
}

/// Reports whether the target could not classify kind more specifically.
export kind_is_unknown(kind: FileKind) -> bool {
    return switch (kind) {
        case .Unknown : { true }
        case .Disk : { false }
        case .Character : { false }
        case .Pipe : { false }
    }
}

/// Observes the opened file's volume and 128-bit target identifier.
/// The value is for bounded equality checks, not persistence or authorization.
@effects(filesystem)
export file_id(file: view File) -> result[FileId, FileError] {
    var value: raw_file_id = raw_file_id {
        volume_low: 0,
        volume_high: 0,
        file_low_0: 0,
        file_low_1: 0,
        file_high_0: 0,
        file_high_1: 0,
    }
    result: raw_file_result = unsafe {
        file_id_raw(file as *const void, edit value as *raw_file_id)
    }
    return if (result.status != 0) {
        .err(file_error(result))
    } else {
        .ok(FileId {
            volume_low: value.volume_low,
            volume_high: value.volume_high,
            file_low_0: value.file_low_0,
            file_low_1: value.file_low_1,
            file_high_0: value.file_high_0,
            file_high_1: value.file_high_1,
        })
    }
}

/// Reports whether two bounded observations identify the same file on one computer.
export file_id_equal(left: view FileId, right: view FileId) -> bool {
    return left.volume_low == right.volume_low &&
        left.volume_high == right.volume_high &&
        left.file_low_0 == right.file_low_0 &&
        left.file_low_1 == right.file_low_1 &&
        left.file_high_0 == right.file_high_0 &&
        left.file_high_1 == right.file_high_1
}

/// Changes the file length without changing its current position.
/// Bytes added by extending a file have unspecified contents until written.
@effects(filesystem)
export set_len(file: edit File, length: usize) -> result[usize, FileError] {
    result: raw_file_size_result = unsafe {
        file_set_len_raw(file as *void, length)
    }
    return if (result.status == 0) {
        .ok(result.size)
    } else {
        .err(size_error(result))
    }
}

/// Moves to one absolute byte position from the start and returns that position.
@effects(filesystem)
export seek_start(file: edit File, offset: usize) -> result[usize, FileError] {
    result: raw_file_position_result = unsafe {
        file_seek_start_raw(file as *void, offset)
    }
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    }
}

/// Moves by one signed byte delta from the current position and returns the absolute position.
@effects(filesystem)
export seek_current(file: edit File, offset: i32) -> result[usize, FileError] {
    result: raw_file_position_result = unsafe {
        file_seek_current_raw(file as *void, offset)
    }
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    }
}

/// Moves by one signed byte delta from the current end of file and returns the absolute position.
/// Moving beyond the end changes only the cursor until a later write or length change.
@effects(filesystem)
export seek_end(file: edit File, offset: i32) -> result[usize, FileError] {
    result: raw_file_position_result = unsafe {
        file_seek_end_raw(file as *void, offset)
    }
    return if (result.status == 0) {
        .ok(result.position)
    } else {
        .err(position_error(result))
    }
}

/// Synchronizes buffered file contents with the operating system.
@effects(filesystem)
export sync(file: edit File) -> result[i32, FileError] {
    result: raw_file_result = unsafe {
        file_sync_raw(file as *void)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Consumes the file and attempts one close; success and failure both leave it closed.
@effects(filesystem)
export close(input: File) -> result[i32, FileError] {
    var file: File = move input
    result: raw_file_result = unsafe {
        file_close_raw(edit file as *void)
    }
    return if (result.status == 0) {
        .ok(0)
    } else {
        .err(file_error(result))
    }
}

/// Returns the stable file status carried by error.
export error_status(error: FileError) -> u32 {
    return error.status
}

/// Classifies an error without modifying its status, native code or progress.
export error_kind(error: FileError) -> FileErrorKind {
    if (error.status == 1) {
        kind: u32 = unsafe { classify_os_error_raw(error.os_code) }
        if (kind == 1) { return .NotFound }
        if (kind == 2) { return .AlreadyExists }
        if (kind == 3) { return .PermissionDenied }
        if (kind == 4) { return .PathTooLong }
    }
    if (error.status == 2) { return .InvalidArgument }
    if (error.status == 3) { return .Closed }
    if (error.status == 4 && error.os_code == 0) { return .NoProgress }
    if (error.status == 5) { return .InvalidEncoding }
    if (error.status == 6) {
        if (error.os_code == 0) { return .PathTooLong }
        kind: u32 = unsafe { classify_os_error_raw(error.os_code) }
        if (kind == 4) { return .PathTooLong }
        if (kind == 5) { return .BufferTooSmall }
    }
    if (error.status == 7) { return .UnexpectedEof }
    return .Other
}

/// Returns the target operating-system status carried by error.
export error_os_code(error: FileError) -> u32 {
    return error.os_code
}

/// Returns operation progress; next_dir buffer shortage reports required name bytes.
export error_completed(error: FileError) -> usize {
    return error.completed
}

@repr(C)
struct raw_directory_entry_result {
    status: u32
    os_code: u32
    name_length: usize
    kind: u32
    size: usize
    reparse: u32
}

/// Owns one Windows directory search and its bounded native state allocation.
@effects(filesystem)
export resource ReadDir {
    state: usize
    open: u8

    drop {
        dropped: u32 = unsafe {
            read_dir_drop_raw(edit self as *void)
        }
    }
}

/// Describes one observed entry; its name was copied to the caller's buffer.
/// has_entry=false means EOF. size is a logical byte count for ordinary files.
export struct DirEntry {
    has_entry: bool
    name_length: usize
    kind: PathKind
    size: usize
    is_reparse: bool
}

@effects(filesystem)
@link_name("fy_std_windows_read_dir_open_v0")
@ffi_unchecked
extern C read_dir_open_raw(path: *const u8, length: usize, output: *void) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_read_dir_next_v0")
@ffi_unchecked
extern C read_dir_next_raw(directory: *void, name: *u8, capacity: usize) -> raw_directory_entry_result

@effects(filesystem)
@link_name("fy_std_windows_read_dir_close_v0")
@ffi_unchecked
extern C read_dir_close_raw(directory: *void) -> raw_file_result

@effects(filesystem)
@link_name("fy_std_windows_read_dir_drop_v0")
@ffi_unchecked
extern C read_dir_drop_raw(directory: *void) -> u32

@effects(filesystem)
discard_closed_dir(directory: ReadDir) -> i32 {
    return 0
}

/// Opens a UTF-8 directory path with one bounded allocation, on Windows AMD64.
/// Rejects observed root/prefix reparse points, wildcard paths and device namespaces.
/// Concurrent path replacement can race with observation; this is not a sandbox.
@effects(filesystem)
export read_dir_utf8(path: view str) -> result[ReadDir, FileError] {
    var directory: ReadDir = ReadDir { state: 0, open: 0 }
    result: raw_file_result = unsafe {
        read_dir_open_raw(path as *const u8, path.len, edit directory as *void)
    }
    return if (result.status == 0) { .ok(move directory) } else {
        discarded: i32 = discard_closed_dir(move directory)
        .err(file_error(result))
    }
}

/// Copies the next entry name as UTF-8, without a NUL terminator; skips dot entries.
/// EOF is stable. A short buffer reports required bytes in FileError.completed and
/// leaves the entry pending for retry. Order is filesystem-defined; no snapshot.
@effects(filesystem)
export next_dir(directory: edit ReadDir, name: edit []u8) -> result[DirEntry, FileError] {
    result: raw_directory_entry_result = unsafe {
        read_dir_next_raw(directory as *void, name as *u8, name.len)
    }
    if (result.status != 0) {
        return .err(FileError {
            status: result.status, os_code: result.os_code, completed: result.name_length,
        })
    }
    kind: PathKind = if (result.kind == 1) { .File } else if (result.kind == 2) {
        .Directory
    } else { .Other }
    return .ok(DirEntry {
        has_entry: result.kind != 0, name_length: result.name_length,
        kind: kind, size: result.size, is_reparse: result.reparse != 0,
    })
}

/// Consumes the search and attempts one close; automatic cleanup does not retry.
@effects(filesystem)
export close_dir(input: ReadDir) -> result[i32, FileError] {
    var directory: ReadDir = move input
    result: raw_file_result = unsafe {
        read_dir_close_raw(edit directory as *void)
    }
    return if (result.status == 0) { .ok(0) } else { .err(file_error(result)) }
}

/// Returns the stable file status from an owned-buffer read failure, or zero otherwise.
export read_append_error_file_status(error: ReadAppendError) -> u32 {
    return error.file_status
}

/// Returns the target operating-system status from an owned-buffer read failure.
export read_append_error_os_code(error: ReadAppendError) -> u32 {
    return error.os_code
}

/// Returns the stable allocation status from an owned-buffer read failure, or zero otherwise.
export read_append_error_allocation_status(error: ReadAppendError) -> u32 {
    return error.allocation_status
}
