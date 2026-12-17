"""Build test-only native I/O gates, then verify the actual Fairy GUI from a CLI."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import uuid


def verify(compiler):
    example = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory(prefix='fairy-hash-slow-io-') as directory:
        root = Path(directory)
        subprocess.run(['go', 'run', './check', 'gate-build', '--compiler', str(compiler),
                        '--gate', 'slow-io', '--output', str(root/'build/win32-hash.exe')],
                       cwd=example, check=True, timeout=660, stdout=subprocess.PIPE)
        env = dict(os.environ, FAIRY_HASH_TEST_PIPE='\\\\.\\pipe\\fairy-hash-'+uuid.uuid4().hex)
        result = subprocess.run([sys.executable, '-B', str(example/'verify_gui.py'), '--exe', str(root/'build/win32-hash.exe'), '--slow-io'],
                                capture_output=True, timeout=90, env=env)
        if result.returncode or result.stderr:
            raise RuntimeError(f'pending-I/O GUI verification failed: {result.stdout!r} {result.stderr!r}')
        report = json.loads(result.stdout)
        if not report.get('ok') or report.get('verification') != 'actual-win32-hash-slow-io':
            raise RuntimeError('missing pending-I/O GUI report')
        report['testOnlyGateBuild'] = True
        return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    try:
        print(json.dumps(verify(args.compiler.resolve())))
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(json.dumps(dict(ok=False, error=str(error))))
        raise SystemExit(1)
