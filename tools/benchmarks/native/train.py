"""Run the CLI's embedded training tool from a source checkout."""
import runpy
from pathlib import Path

if __name__ == "__main__":
    runpy.run_path(str(Path(__file__).resolve().parents[3] / "internal/cli/training.py"), run_name="__main__")
