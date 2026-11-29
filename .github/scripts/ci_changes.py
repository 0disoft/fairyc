"""Select validation from a complete Git diff, defaulting to full checks on uncertainty."""

import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys


PREVIEW_VERIFIER = "tools/windows-preview/verify-preview2.ps1"
PREVIEW_SCRIPTS = {PREVIEW_VERIFIER, ".github/scripts/test-windows-preview.ps1"}
ROUTING_FILES = {".github/scripts/ci_changes.py", ".github/scripts/test_ci_changes.py"}
WINDOWS_BUILD_PATHS = (
    "internal/cabi", "internal/cbackend", "internal/cbackendnative", "internal/cdriver", "internal/cruntime",
    "internal/cstdlib", "internal/layout", "internal/msvccprobe", "internal/nativesupport",
    "internal/pecoff", "internal/sdkstdlib", "internal/target", "internal/desktopapp",
    "internal/projectscaffold", "internal/buildidentity", "internal/candidatebuild",
    "internal/candidatehost", "tools/win32_app", "tools/windows-preview",
)
WINDOWS_PACKAGING_FILES = {
    "docs/ops/windows-preview-README.txt", "tools/starter-smoke.mjs", "tools/run-go.ts",
    "tools/package-candidate-runtime-assets.py", "examples/lexer_candidate/src/native_runtime_asset_pin.fy",
    "LICENSE", "GO-LICENSE.txt", "LICENSING.md", "THIRD_PARTY_NOTICES.md",
}
WINDOWS_NATIVE_CLI = re.compile(
    r"^internal/cli/(?:build|host_build|host_run|native|target|workspace_native)(?:_|\.)"
)
WINDOWS_PATH = re.compile(r"(?:^|[/_.-])(?:windows|win32|msvc)(?:[/_.-]|$)")
LINUX_PATH = re.compile(r"(?:^|[/_.-])linux(?:[/_.-]|$)")
NATIVE_SUFFIXES = {".asm", ".c", ".cc", ".cpp", ".def", ".h", ".hpp", ".lib", ".rc", ".s"}


def documentation_path(name):
    path = PurePosixPath(name)
    parts = path.parts
    if not parts:
        return False
    if path.suffix == ".md":
        if len(parts) == 1 or parts[0] in {"docs", "diagrams", ".agents"}:
            return True
        if path.name == "README.md" and parts[0] in {"examples", "editors", "spec", "assets"}:
            return True
        if parts[0] in {"examples", "editors"} and {"docs", "guide"}.intersection(parts[1:-1]):
            return True
    if path.suffix.lower() in {".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico"}:
        return parts[0] in {"docs", "diagrams"} or parts[:2] == ("assets", "brand")
    return parts[0] == "diagrams" and path.suffix == ".mmd"


def windows_full_path(path):
    if path in WINDOWS_PACKAGING_FILES or path in {"go.mod", "go.sum"}:
        return True
    if path == ".github/workflows/frontend.yml":
        return True
    if documentation_path(path):
        return False
    path = path.lower()
    if path.startswith("internal/windows") or WINDOWS_PATH.search(path):
        return True
    if LINUX_PATH.search(path):
        return False
    return (
        path.startswith(".github/scripts/")
        or any(path.startswith(prefix + "/") for prefix in WINDOWS_BUILD_PATHS)
        or WINDOWS_NATIVE_CLI.search(path) is not None
        or PurePosixPath(path).suffix in NATIVE_SUFFIXES
    )


def validation_route(event_name, event, directory=Path(".")):
    try:
        if event_name == "push" and not event["ref"].startswith("refs/tags/"):
            base, head = event["before"], event["after"]
            refs = [base, head]
        elif event_name == "pull_request":
            base = event["pull_request"]["base"]["sha"]
            head = event["pull_request"]["head"]["sha"]
            refs = [f"{base}...{head}"]
        else:
            return "full"
        if not all(re.fullmatch(r"[0-9a-f]{40}", sha) and sha != "0" * 40 for sha in (base, head)):
            return "full"
        result = subprocess.run(
            ["git", "diff", "--no-renames", "--name-status", "-z", *refs, "--"],
            cwd=directory, capture_output=True, check=True, timeout=60,
        )
        if not result.stdout.endswith(b"\0"):
            return "full"
        fields = result.stdout[:-1].split(b"\0")
        if len(fields) % 2:
            return "full"
        preview_changed = False
        routing_changed = False
        compiler_changed = False
        for status, name in zip(fields[::2], fields[1::2]):
            path = os.fsdecode(name)
            if not path or status not in {b"A", b"D", b"M", b"T"}:
                return "full"
            if path in PREVIEW_SCRIPTS and status in {b"A", b"M"}:
                preview_changed = True
            elif path in ROUTING_FILES and status == b"M":
                routing_changed = True
            elif windows_full_path(path):
                return "full"
            elif not documentation_path(path):
                compiler_changed = True
        if preview_changed:
            return "full" if compiler_changed else "windows-preview"
        if routing_changed:
            return "full"
        return "windows-smoke" if compiler_changed else "docs"
    except (KeyError, TypeError, ValueError, OSError, subprocess.SubprocessError):
        # Missing history or an unreadable diff must never suppress compiler checks.
        return "full"


def main():
    route = "full"
    try:
        event = json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text(encoding="utf-8"))
        route = validation_route(os.environ.get("GITHUB_EVENT_NAME", ""), event)
    except (KeyError, OSError, ValueError):
        pass
    print(f"route={route}")
    print(f"Frontend validation route: {route}", file=sys.stderr)


if __name__ == "__main__":
    main()
