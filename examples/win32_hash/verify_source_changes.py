"""Build isolated mutation gates; verify real file edits through native GUI/CLI."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import uuid
from source_change_probe import verify_cli


def verify(compiler):
    example = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory(prefix='fairy-hash-change-') as directory:
        root = Path(directory)
        subprocess.run(['go', 'run', './check', 'gate-build', '--compiler', str(compiler),
                        '--gate', 'source-changes', '--output', str(root/'build/win32-hash.exe')],
                       cwd=example, check=True, timeout=660, stdout=subprocess.PIPE)
        image = root/'build/win32-hash.exe'
        prefix = '\\\\.\\pipe\\fairy-change-'+uuid.uuid4().hex
        env = dict(os.environ, FAIRY_HASH_CHANGE_PIPE=prefix)
        result = subprocess.run([sys.executable, '-B', str(example/'verify_gui.py'), '--exe', str(image), '--source-changes'],
                                capture_output=True, timeout=120, env=env)
        if result.returncode or result.stderr: raise RuntimeError(f'source-change GUI failed: {result.stdout!r} {result.stderr!r}')
        report = json.loads(result.stdout)
        if not report.get('ok') or report.get('verification') != 'actual-win32-hash-source-changes':
            raise RuntimeError('missing GUI source-change report')
        # The CLI process receives its own explicitly scoped gate environment.
        original = os.environ.get('FAIRY_HASH_CHANGE_PIPE')
        try:
            os.environ['FAIRY_HASH_CHANGE_PIPE'] = prefix
            report['cli'] = verify_cli(image, root, prefix)
        finally:
            if original is None: os.environ.pop('FAIRY_HASH_CHANGE_PIPE', None)
            else: os.environ['FAIRY_HASH_CHANGE_PIPE'] = original
        report['cases'] += 1; report['testOnlyGateBuild'] = True
        report['relaxedSharingIsTestOnly'] = True
        return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    try: print(json.dumps(verify(args.compiler.resolve())))
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(json.dumps(dict(ok=False, error=str(error)))); raise SystemExit(1)
