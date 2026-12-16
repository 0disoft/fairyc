"""Compare checked outputs on trusted Linux example workspaces."""
import argparse
import json
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile
import time


# Optional scanner isolation for comparison with historical results.
# Reuse its line scanner with C file I/O, preserving its chunk boundaries.
def scan_case(root):
    (root / "fairy.linux.json").write_text(json.dumps({
        "schema": "fairyc.linux-build/v1", "sources": ["reader.c"]}))
    (root / "reader.c").write_text(r"""
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
static unsigned char data[16];
uint8_t *chunk(void) { return data; }
uintptr_t read_chunk(void) {
    static FILE *f;
    if (!f) f = fopen("sample.txt","rb");
    if (!f) abort();
    size_t n = fread(data,1,sizeof data,f);
    if (ferror(f)) abort();
    if (!n && fclose(f)) abort();
    return n;
}
int32_t report_counts(uintptr_t lines, uintptr_t hits) {
    return printf("lines=%zu matches=%zu\n",(size_t)lines,(size_t)hits)<0;
}
""")
    (root / "src/main.fy").write_text("""use search as scan
@ffi_unchecked
extern C chunk() -> *u8
extern C read_chunk() -> usize
extern C report_counts(lines: usize, hits: usize) -> i32
main() -> i32 {
    var state := scan.start()
    var block: [16]u8 = [0 repeat 16]
    for true {
        size := unsafe { read_chunk() }
        if size == 0 { break }
        assert(size <= 16)
        unsafe {
            p := chunk()
            for i in 0..size { block[i] = p[i] }
        }
        data: view []u8 = view block
        state = scan.feed(state, data[..size])
    }
    final := scan.finish(state)
    return unsafe { report_counts(final.lines, final.matches) }
}
""")


def numeric_case(root):
    (root / "src/main.fy").write_text("""use std.memory as m
use std.numeric as n
fill(a: edit []f32) {
    for i in 0..a.len { a[i] = 2.0 }
}
measure() -> result[i32, u32] {
    var a := try m.aligned_f32(262144)
    fill(m.edit_f32(edit a))
    v := m.view_f32(view a)
    x := try n.dot_f32(v, v)
    assert(x == 1048576.0 && n.sum_f32(v) == 524288.0)
    return .ok(0)
}
main() -> i32 {
    code := measure() catch err { return 1 }
    return code
}
""")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compiler", default="fairyc")
    parser.add_argument("--samples", type=int, default=5)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--full-file-cli", action="store_true")
    mode.add_argument("--scanner-only", action="store_true")
    args = parser.parse_args()
    compiler = shutil.which(args.compiler)
    if compiler is None or not 1 <= args.samples <= 100:
        parser.error("expected a compiler and 1..100 samples")
    compiler = str(Path(compiler).resolve())
    examples = Path(__file__).resolve().parents[3] / "examples"
    results = {}
    for project in ("zlib_resource", "sqlite_resource", "file_search", "native_backend"):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / project
            shutil.copytree(examples / project, root, ignore=shutil.ignore_patterns("build"))
            if (root / "language22").is_dir():
                shutil.rmtree(root / "src")
                shutil.copytree(root / "language22/src", root / "src")
                for filename in ("fairy.toml", "fairy.lock"):
                    shutil.copy(root / "language22" / filename, root)
            if project == "file_search" and args.scanner_only:
                scan_case(root)
            if project == "native_backend":
                numeric_case(root)
            argv = ["sample.txt"] if project == "file_search" else []
            exe = root / "build" / project.replace("_", "-")
            expected = b"lines=4 matches=2\n" if argv else None
            if project == "native_backend":
                project = "numeric"
            if project == "file_search" and args.scanner_only:
                project = "file_scanner_c_io"
            results[project] = {}
            for backend in ("c", "native"):
                cmd = [compiler, "build", "--backend", backend, "--release"]
                build = subprocess.run(cmd, cwd=root, capture_output=True, timeout=180)
                if build.returncode:
                    results[project][backend] = {"buildExit": build.returncode,
                                                 "error": build.stderr.decode(errors="replace")[:1024]}
                    continue
                if project == "file_search":
                    folder = root / "boundary"
                    folder.mkdir(exist_ok=True)
                    sample = folder / "split.txt"
                    sample.write_bytes(b"x" * 4094 + b"error error\n\nerrerror")
                    for case in ([sample], ["--dir", folder]):
                        if subprocess.check_output([exe, *case], cwd=root, timeout=30) != b"lines=3 matches=2\n":
                            raise RuntimeError("chunk or directory mismatch")
                    failed = subprocess.run([exe, "absent"], cwd=root, capture_output=True, timeout=30)
                    if failed.returncode != 1 or b"cannot open" not in failed.stderr:
                        raise RuntimeError("missing input did not fail as expected")
                times = []
                for i in range(args.samples + 1):
                    start = time.perf_counter_ns()
                    output = subprocess.check_output([exe, *argv], cwd=root, timeout=30)
                    elapsed = time.perf_counter_ns() - start
                    if expected is None:
                        expected = output
                    if output != expected:
                        raise RuntimeError(f"{project} {backend}: output mismatch")
                    if i:
                        times.append(elapsed)
                results[project][backend] = {"processMedianNs": statistics.median(times),
                                             "executableBytes": exe.stat().st_size}
    print(json.dumps(results, indent=2))
    if any("error" in row for pair in results.values() for row in pair.values()):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
