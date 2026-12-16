"""Exercise offline libpng and libcurl adapters on Linux with development headers."""
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile
import zlib


def chunk(tag, data):
    return (struct.pack(">I", len(data)) + tag + data
            + struct.pack(">I", zlib.crc32(tag + data)))


png = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 6, 0, 0, 0))
       + chunk(b"IDAT", zlib.compress(bytes(5))) + chunk(b"IEND", b""))
src = Path(__file__).resolve().parent
compiler = os.environ.get("FAIRYC", "fairyc")
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    for name in ("api.h", "api.c", "handles.json"):
        shutil.copy(src / name, root)
    shutil.copy(src.parent / "native_backend/fairy.toml", root)
    (root / "fairy.linux.json").write_text(json.dumps({
        "schema": "fairyc.linux-build/v1", "sources": ["api.c"], "libraries": ["png16", "curl"]}))
    generated = subprocess.check_output([compiler, "bind", "api.h", "--contracts", "handles.json"],
                                        cwd=root, text=True)
    (root / "src").mkdir()
    main = (src / "main.fy.in").read_text().replace("PNG_LENGTH", str(len(png))).replace(
        "PNG_BYTES", ", ".join(map(str, png)))
    (root / "src/main.fy").write_text(generated + main)
    for backend in ("c", "native"):
        subprocess.run([compiler, "build", "--release", "--backend", backend], cwd=root, check=True)
        subprocess.run([root / "build/native-backend"], cwd=root, check=True)
        print("PASS", backend, "libpng and libcurl")
