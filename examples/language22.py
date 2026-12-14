"""Create a standalone language 22 example using the shared native fixtures."""
import argparse
from pathlib import Path
import shutil

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("example", choices=("file_search", "sqlite_index", "sqlite_resource"))
parser.add_argument("destination", type=Path)
args = parser.parse_args()
base = Path(__file__).resolve().parent / args.example
shutil.copytree(base / "language22", args.destination, ignore=shutil.ignore_patterns("build", ".fairyc"))
if args.example == "file_search":
    shutil.copy(base / "sample.txt", args.destination)
else:
    shutil.copytree(base / "native", args.destination / "native")
    shutil.copy(base / "fairy.linux.json", args.destination)
