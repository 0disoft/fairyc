"""Create/build/package through fairyc only; never launch a window or inject input."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile

def command(args,cwd,expected=0,env=None):
    run=subprocess.run(list(map(str,args)),cwd=cwd,capture_output=True,timeout=180,env=env)
    if run.returncode!=expected or (expected==0 and run.stderr):
        raise RuntimeError(f'CLI command failed: {run.returncode} {run.stdout!r} {run.stderr!r}')
    if expected and run.stdout: raise RuntimeError('failure emitted a success report')
    return run.stdout

def verify(compiler,companion=None):
    with tempfile.TemporaryDirectory(prefix='package-cli-한글-') as temporary:
        parent=Path(temporary);binary=parent/'fairyc.exe';shutil.copy2(compiler,binary)
        if companion is not None: shutil.copy2(companion,parent/'fairyc-candidate-build.exe')
        command([binary,'new','my-tool','--uid','example.my-tool','--template','win32'],parent,env=dict(os.environ,PATH=''))
        project=parent/'my-tool';command([binary,'check'],project);command([binary,'test','--locked'],project)
        marker=project/'fairy.desktop.json'
        if json.loads(marker.read_bytes()) != {'schema':'fairyc.desktop-tools/v1'}:
            raise RuntimeError('missing built-in desktop tooling marker')
        windows=Path(os.environ['SystemRoot'])
        no_python=dict(os.environ,PATH=os.pathsep.join(map(str,(windows/'System32',windows))))
        if any(shutil.which(name,path=no_python['PATH']) for name in ('python','python3','py')):
            raise RuntimeError('Python-free test PATH contains a Python launcher')
        settings=project/'app.toml';original=settings.read_text(encoding='utf-8')
        configured=original.replace('product_name = "my-tool"','product_name = "CLI 포장 Ω"')
        settings.write_text(configured,encoding='utf-8')
        # Moving both helpers out proves the native lane never invokes them.
        for helper in ('prepare_resources.py','package_release.py'):
            (project/helper).rename(parent/helper)
        command([binary,'build','--locked','--release'],project,env=no_python)
        raw=command([binary,'package','--locked','--json'],project,env=no_python);report=json.loads(raw)
        archive=project/report['archive']
        verified=json.loads(command([sys.executable,'-B','-c',
            'from pathlib import Path;import json,sys;from win32_app.portable import verify;'
            'from verify_cli import verify as cli;'
            'checks=lambda exe: {k:v for k,v in cli(exe).items() if k.endswith("Cases")};'
            'print(json.dumps(verify(Path(sys.argv[1]),Path.cwd(),checks)))',
            archive],project))
        resources=verified['resources']
        if resources['windowTitle']!='CLI 포장 Ω' or resources['guiLaunched']: raise RuntimeError('build did not prepare configured resources')
        if companion is not None:
            sidecar=parent/'fairyc-candidate-build.exe'
            command([sidecar,'--desktop','prepare'],project,env=no_python)
            command([sidecar,'--desktop','validate'],project,env=no_python)
            result=json.loads(command([sidecar,'--desktop','package','--json'],project,env=no_python))
            if result!=report: raise RuntimeError('candidate companion changed the packaging report')
        if report['schema']!='fairyc.package-report/v1' or report['signed'] or report['published'] or str(parent).encode() in raw:
            raise RuntimeError('package report leaked paths or used wrong envelope')
        digest=hashlib.sha256(archive.read_bytes()).hexdigest()
        if digest!=report['sha256'] or archive.stat().st_size!=report['zipBytes']: raise RuntimeError('package checksum mismatch')
        if archive.with_suffix('.zip.sha256').read_text().split()[0]!=digest: raise RuntimeError('sidecar mismatch')
        exe=(project/'build/my-tool.exe').read_bytes()
        with zipfile.ZipFile(archive) as bundle:
            if len(bundle.namelist())!=4 or bundle.testzip(): raise RuntimeError('invalid portable archive')
            if bundle.read('my-tool.exe')!=exe or report['exeBytes']!=len(exe):
                raise RuntimeError('packaged executable or reported size differs from the published release build')
        previous=archive.read_bytes();lock=(project/'fairy.lock').read_bytes()
        marker.write_text('{"schema":"unknown"}',encoding='utf-8')
        command([binary,'package','--locked'],project,7,no_python)
        marker.write_text('{"schema":"fairyc.desktop-tools/v1"}\n',encoding='utf-8')
        settings.write_text(original.replace('executable_name = "my-tool.exe"','executable_name = "../escape.exe"'),encoding='utf-8')
        command([binary,'package','--locked'],project,6,no_python)
        if archive.read_bytes()!=previous or (project/'build/my-tool.exe').read_bytes()!=exe or (project/'fairy.lock').read_bytes()!=lock:
            raise RuntimeError('failed preflight modified previous output or lock')
        settings.write_text(configured,encoding='utf-8')
        (project/'src/domain.fy').write_text((project/'src/domain.fy').read_text(encoding='utf-8')+'\n// stale lock\n',encoding='utf-8')
        command([binary,'package','--locked'],project,7,no_python)
        if archive.read_bytes()!=previous or (project/'fairy.lock').read_bytes()!=lock: raise RuntimeError('locked failure changed output')
        # Unlocked packaging refreshes the lock and plain success has no helper chatter.
        plain=command([binary,'package'],project,env=no_python)
        if plain!=b'packaged: dist/my-tool-0.1.0-windows-x64.zip (unsigned, release, local only)\n': raise RuntimeError('plain report mismatch')
        # Markerless generated projects still use and require their own helpers.
        marker.unlink()
        for helper in ('prepare_resources.py','package_release.py'):
            (parent/helper).rename(project/helper)
        command([binary,'package','--locked'],project,6,no_python)
        legacy=json.loads(command([binary,'package','--locked','--json'],project))
        if legacy['schema']!=report['schema'] or legacy['archive']!=report['archive']:
            raise RuntimeError('legacy packaging report changed')
        (project/'package_release.py').unlink();command([binary,'package'],project,7)
        return dict(ok=True,verification='win32-package-cli',cliCases=verified['cliCases'],
                    saveCases=verified['saveCases'],asyncCases=verified['asyncCases'],
                    pythonFreeBuildAndPackage=True,legacyHelpers=True,
                    candidateCompanion=companion is not None,
                    resourcePreparation=True,preflightPreservesOutput=True,lockedFailurePreservesLock=True,
                    jsonAndPlainReport=True,exeBytes=report['exeBytes'],zipBytes=report['zipBytes'],
                    guiLaunched=False,inputInjected=False,published=False)

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--compiler',type=Path,required=True);parser.add_argument('--companion',type=Path)
    args=parser.parse_args()
    try: print(json.dumps(verify(args.compiler.resolve(),args.companion.resolve() if args.companion else None)))
    except (OSError,ValueError,RuntimeError,subprocess.TimeoutExpired) as error:
        print(json.dumps(dict(ok=False,error=str(error))));raise SystemExit(1)
