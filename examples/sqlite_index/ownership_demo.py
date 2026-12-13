"""Trace real SQLite calls made by the file indexer on Ubuntu AMD64."""
from contextlib import closing
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile

EXAMPLE = Path(__file__).resolve().parent


def invoke(root, *args, expected=0):
    result = subprocess.run(args, cwd=root, text=True, capture_output=True, timeout=90)
    if result.returncode != expected:
        raise RuntimeError((args, result.returncode, result.stdout, result.stderr))
    return result


def check_rejections(root, compiler):
    source = root / "src/main.fy"
    original = source.read_text(encoding="utf-8")
    prefix = original + """
@effects(filesystem)
fn void close_db(sqlite::Database db) {}

@effects(filesystem)
fn Result<i32, i32> invalid_owner() {
    let db = sqlite::open()?;
"""
    for action, code, roles in [
        ("let stmt = db.prepare()?;", "E1110", ["dependent", "owner"]),
        ("close_db(db);", "E1101", ["declaration", "move"]),
    ]:
        text = prefix + f"    {action}\n    close_db(db);\n    return .ok(0);\n}}\n"
        source.write_text(text, encoding="utf-8")
        result = invoke(root, compiler, "check", "--json", expected=3)
        (diagnostic,) = json.loads(result.stdout)["diagnostics"]
        offset = text.encode().rindex(b"close_db(db)") + len(b"close_db(")
        if (diagnostic["code"] != code or
                diagnostic["location"] != {"path": "src/main.fy", "startByte": offset, "endByte": offset + 2} or
                [item["role"] for item in diagnostic["related"]] != roles):
            raise RuntimeError(diagnostic)
        print(f"{code} rejected  {action} close_db(db);")
    source.write_text(original, encoding="utf-8")


def scan(work, exe, name, count, message="", directory="files"):
    run = invoke(work, exe, directory, expected=1 if message else 0)
    lines = run.stderr.splitlines()
    events = [line[6:] for line in lines if line.startswith("trace ")]
    errors = [line for line in lines if not line.startswith("trace ")]
    expected = ["open"]
    for i in range(1, count + 1):
        expected.append(f"prepare-{i}")
        if i > 4:  # Each totals query has a separate, short-lived statement.
            expected.append(f"finalize-{i}")
    expected += [f"finalize-{i}" for i in range(1, min(count, 4) + 1)] + ["close"]
    if (events != expected or errors != ([message] if message else []) or
            run.stdout != ("" if message else "lines=3 matches=2\n")):
        raise RuntimeError((name, run.stdout, run.stderr))
    print(f"{name:16} {' '.join(events)}")


def exercise(work, exe):
    files = work / "files"
    files.mkdir()
    sample = files / "A's.txt"
    sample.write_bytes(b"x" * 4094 + b"error error\nOK\nerror")
    database = work / "index.sqlite3"
    scan(work, exe, "success", 6)
    with closing(sqlite3.connect(database)) as db:
        def snapshot():
            rows = db.execute("SELECT path, lines, matches FROM file_index ORDER BY path").fetchall()
            stamps = db.execute("SELECT path, stamp FROM file_stamp ORDER BY path").fetchall()
            return rows, stamps

        before = snapshot()
        if before[0] != [("files/A's.txt", 3, 2)] or [row[0] for row in before[1]] != ["files/A's.txt"]:
            raise RuntimeError(before)
        print("stored row      ", before[0][0])
        scan(work, exe, "early return", 4, "sqlite-index: cannot open directory", "missing")
        if snapshot() != before:
            raise RuntimeError("early return changed the index or file stamp")
        db.execute("CREATE TRIGGER reject BEFORE INSERT ON file_index "
                   "BEGIN SELECT RAISE(ABORT, 'demo'); END")
        sample.write_bytes(b"clean\n")
        scan(work, exe, "insert failure", 4, "sqlite-index: insertion failed")
        if snapshot() != before:
            raise RuntimeError("failed scan changed the index or file stamp")

    # The first two statements can prepare, but the INSERT needs missing columns.
    partial = work / "partial"
    partial.mkdir()
    with closing(sqlite3.connect(partial / "index.sqlite3")) as db:
        db.execute("CREATE TABLE file_index(path TEXT PRIMARY KEY)")
    scan(partial, exe, "prepare failure", 2, "sqlite-index: cannot prepare insertion")
    blocked = work / "blocked"
    (blocked / "index.sqlite3").mkdir(parents=True)
    scan(blocked, exe, "open failure", 0, "sqlite-index: cannot open database")


def main():
    compiler = shutil.which(os.environ.get("FAIRYC", "fairyc"))
    if not compiler:
        raise SystemExit("Set FAIRYC to the installed compiler path")
    compiler = str(Path(compiler).resolve())
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        for name in ("fairy.toml", "fairy.lock", "fairy.linux.json"):
            shutil.copy(EXAMPLE / name, root)
        for name in ("src", "native"):
            shutil.copytree(EXAMPLE / name, root / name)
        invoke(root, compiler, "check", "--locked")
        check_rejections(root, compiler)
        adapter = root / "native/sqlite_adapter.c"
        shutil.copy(EXAMPLE / "trace_sqlite.h", adapter.parent)
        text = adapter.read_text(encoding="utf-8")
        adapter.write_text(text.replace("#include <sqlite3.h>", '#include "trace_sqlite.h"', 1), encoding="utf-8")
        invoke(root, compiler, "prepare", "--all")
        for profile, flags in [("development", []), ("release", ["--release"])]:
            invoke(root, compiler, "build", "--locked", *flags)
            print(profile)
            work = root / profile
            work.mkdir()
            exercise(work, root / "build/sqlite-index")


if __name__ == "__main__":
    main()
