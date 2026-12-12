"""Run the example in an isolated directory with a local Fairy C install."""
import os
import shutil
import sqlite3
import subprocess
import tempfile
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
    files = root / "files"
    files.mkdir()
    sample = files / "A's.txt"
    sample.write_bytes(b"a" * 4094 + b"error error\nOK\nerror")
    (files / "empty").touch()
    (files / "link").symlink_to(sample)
    (files / "nested").mkdir()
    run(compiler, "check", "--locked")
    run(compiler, "prepare", "--all")
    report = run(compiler, "ffi-check", "sqlite", "--header", "native/sqlite_adapter.h",
                 "--ownership-report")
    if "cleanup Statement.handle verified" not in report or "Database.handle conditional" not in report:
        raise RuntimeError(report)
    trace = run(compiler, "explain", "ownership", "src/main.fy:76")
    if "depends on db" not in trace or "cleanup edge" not in trace:
        raise RuntimeError(trace)
    expected = [("files/A's.txt", 3, 2), ("files/empty", 0, 0)]
    for flags in ([], ["--release"]):
        run(compiler, "build", "--locked", *flags)
        exe = str(root / "build/sqlite-index")
        if run(exe, "files") != "lines=3 matches=2\n" or rows() != expected:
            raise RuntimeError(rows())
        run(exe, "missing", code=1)
        if rows() != expected:
            raise RuntimeError("failed scan discarded the previous index")
    sample.unlink()
    with closing(sqlite3.connect(root / "index.sqlite3")) as db:
        db.execute("CREATE TRIGGER reject BEFORE INSERT ON file_index "
                   "BEGIN SELECT RAISE(ABORT, 'test failure'); END")
    run(exe, "files", code=1)
    if rows() != expected:
        raise RuntimeError("insert failure did not roll back")
    with closing(sqlite3.connect(root / "index.sqlite3")) as db:
        db.execute("DROP TRIGGER reject")
    run(exe, "files")
    if rows() != expected[1:]:
        raise RuntimeError(rows())
    print("PASS SQLite index, ownership, both profiles, rollback and refresh")
