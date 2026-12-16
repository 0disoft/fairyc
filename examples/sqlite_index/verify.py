"""Run the example in an isolated directory with a local Fairy C install."""
import gzip
import json
import os
import shutil
import sqlite3
import subprocess
import tempfile
import argparse
from contextlib import closing
from pathlib import Path


def run(*args, code=0):
    result = subprocess.run(args, cwd=root, capture_output=True, text=True, timeout=90)
    if result.returncode != code:
        raise RuntimeError((args, result.returncode, result.stdout, result.stderr))
    return result.stdout


def rows():
    with closing(sqlite3.connect(root / "index.sqlite3")) as db:
        return db.execute("SELECT path, lines, matches FROM file_index ORDER BY path").fetchall()


def verify_late_rollback(exe):
    with tempfile.TemporaryDirectory() as workspace:
        directory = Path(workspace)
        files = directory / "files"
        files.mkdir()
        changed = files / "changed"
        removed = files / "removed"
        changed.write_bytes(b"clean\n")
        removed.write_bytes(b"error\n")

        def scan():
            return subprocess.run([exe, "files"], cwd=directory, capture_output=True,
                                  text=True, timeout=90)

        def snapshot(db):
            return (db.execute("SELECT path, lines, matches FROM file_index ORDER BY path").fetchall(),
                    dict(db.execute("SELECT path, stamp FROM file_stamp")))

        scan().check_returncode()
        with closing(sqlite3.connect(directory / "index.sqlite3")) as db:
            before = snapshot(db)
            if before[0] != [("files/changed", 1, 0), ("files/removed", 1, 1)] or set(before[1]) != {
                "files/changed", "files/removed"
            }:
                raise RuntimeError(before)
            # Fire only after both tables have received the new file and
            # the obsolete index row has already been deleted.
            db.execute("""
                CREATE TRIGGER reject_prune BEFORE DELETE ON file_stamp
                WHEN OLD.path = 'files/removed'
                  AND NOT EXISTS (SELECT 1 FROM file_index WHERE path = OLD.path)
                  AND EXISTS (SELECT 1 FROM file_index JOIN file_stamp USING(path)
                              WHERE path = 'files/new')
                  AND EXISTS (SELECT 1 FROM file_index WHERE path = 'files/changed' AND matches = 2)
                BEGIN SELECT RAISE(ABORT, 'late failure'); END
            """)
            removed.unlink()
            changed.write_bytes(b"error\nerror\n")
            (files / "new").write_bytes(b"clean\n")
            failed = scan()
            if (failed.returncode, failed.stdout, failed.stderr) != (1, "", "sqlite-index: commit failed\n"):
                raise RuntimeError(failed)
            if snapshot(db) != before:
                raise RuntimeError("late failure left partial rows or file stamps")
            db.execute("DROP TRIGGER reject_prune")
            retry = scan()
            retry.check_returncode()
            rows, stamps = snapshot(db)
            if (retry.stdout != "lines=3 matches=2\n" or
                    rows != [("files/changed", 2, 2), ("files/new", 1, 0)] or
                    set(stamps) != {"files/changed", "files/new"} or
                    stamps["files/changed"] == before[1]["files/changed"]):
                raise RuntimeError((retry, rows, stamps))


parser = argparse.ArgumentParser()
parser.add_argument("--kernels", action="store_true")
parser.add_argument("--backend", choices=("c", "native"), default="c")
options = parser.parse_args()
kernels = options.kernels
compiler = shutil.which(os.environ.get("FAIRYC", "fairyc"))
if not compiler:
    raise SystemExit("Set FAIRYC to the installed compiler path")
compiler = str(Path(compiler).resolve())
example = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    for name in ("fairy.toml", "fairy.lock", "fairy.linux.json"):
        shutil.copy(example / name, root)
    for name in ("src", "native"):
        shutil.copytree(example / name, root / name)
    if kernels:
        for name in ("fairy.toml", "fairy.lock"):
            shutil.copy(example / "language22" / name, root)
        shutil.rmtree(root / "src")
        shutil.copytree(example / "language22/src", root / "src")
        shutil.copy(example / "handles.json", root)
        bindings = run(compiler, "bind", "native/sqlite_adapter.h", "--contracts", "handles.json")
        if bindings not in (root / "src/sqlite.fy").read_text():
            raise RuntimeError("SQLite bindings differ from the reviewed contract")
    files = root / "files"
    files.mkdir()
    sample = files / "A's.txt"
    sample.write_bytes(b"a" * (65534 if kernels else 4094) + b"error error\nOK\nerror")
    (files / "empty").touch()
    (files / "link").symlink_to(sample)
    (files / "nested").mkdir()
    run(compiler, "check", "--locked")
    run(compiler, "prepare", "--all")
    report = run(compiler, "ffi-check", "sqlite", "--header", "native/sqlite_adapter.h",
                 "--ownership-report")
    if "cleanup Statement.handle verified" not in report or "Database.handle conditional" not in report:
        raise RuntimeError(report)
    trace_line = 76
    if kernels:
        source = (root / "src/main.fy").read_text().splitlines()
        trace_line = next(i for i, line in enumerate(source, 1) if "code: i32 = scan_entries" in line)
    trace = run(compiler, "explain", "ownership", f"src/main.fy:{trace_line}")
    if "depends on db" not in trace or "cleanup edge" not in trace:
        raise RuntimeError(trace)
    expected = [("files/A's.txt", 3, 2), ("files/empty", 0, 0)]
    for flags in ([], ["--release"]):
        run(compiler, "build", "--locked", "--backend", options.backend, *flags)
        exe = str(root / "build/sqlite-index")
        if kernels and run(exe, "--count", str(sample), "ErRoR") != "lines=3 matches=2\n":
            raise RuntimeError("cross-chunk folded match failed")
        verify_late_rollback(exe)
        if run(exe, "files") != "lines=3 matches=2\n" or rows() != expected:
            raise RuntimeError(rows())
        run(exe, "missing", code=1)
        if rows() != expected:
            raise RuntimeError("failed scan discarded the previous index")
    nested = files / "nested" / "é.txt"
    nested.write_bytes(b"error\n")
    if run(exe, "files") != "lines=4 matches=3\n":
        raise RuntimeError("nested scan")
    indexed = expected + [("files/nested/é.txt", 1, 1)]
    if rows() != indexed:
        raise RuntimeError(rows())
    if json.loads(run(exe, "--find", "A's")) != {"path": "files/A's.txt", "lines": 3, "matches": 2}:
        raise RuntimeError("literal path search")
    if run(exe, "--find", "%") != "":
        raise RuntimeError("wildcard search")
    exported = subprocess.run([exe, "--export"], cwd=root, capture_output=True, check=True, timeout=90)
    if [json.loads(row) for row in gzip.decompress(exported.stdout).splitlines()] != [
        {"path": p, "lines": n, "matches": m} for p, n, m in indexed
    ]:
        raise RuntimeError("gzip result mismatch")
    with closing(sqlite3.connect(root / "index.sqlite3")) as db:
        db.execute("CREATE TRIGGER reject BEFORE INSERT ON file_index "
                   "BEGIN SELECT RAISE(ABORT, 'test failure'); END")
    # A no-change scan must not attempt a single insertion.
    if run(exe, "files") != "lines=4 matches=3\n" or rows() != indexed:
        raise RuntimeError("unchanged files rewritten")
    sample.unlink()
    nested.write_bytes(b"clean\n")
    run(exe, "files", code=1)
    if rows() != indexed:
        raise RuntimeError("insert failure did not roll back")
    with closing(sqlite3.connect(root / "index.sqlite3")) as db:
        db.execute("DROP TRIGGER reject")
    run(exe, "files")
    if rows() != expected[1:] + [("files/nested/é.txt", 1, 0)]:
        raise RuntimeError(rows())
    nested.unlink()
    run(exe, "files")
    if rows() != expected[1:]:
        raise RuntimeError("stale rows")
    print("PASS nested SQLite index, ownership, both profiles, rollback, incremental refresh, search and gzip")
