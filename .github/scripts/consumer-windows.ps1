$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$out = Join-Path $env:RUNNER_TEMP 'consumer'
& ./tools/consumer-v4/package-windows.ps1 -OutputDirectory $out
$zip = "$out/fairyc-consumer-windows-amd64.zip"
$sha = (Get-Content -Raw "$zip.sha256").Substring(0,64)
$runner = (Resolve-Path 'tools/consumer-v4/run-windows.ps1').Path
$vswhere = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
$vs = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
if (!$vs) { throw 'Visual Studio x64 tools unavailable' }
Import-Module "$vs\Common7\Tools\Microsoft.VisualStudio.DevShell.dll"
Enter-VsDevShell -VsInstallPath $vs -SkipAutomaticLocation -DevCmdArguments '-arch=x64 -host_arch=x64'
$dxc = Join-Path $env:WindowsSdkVerBinPath "x64"
if (Test-Path "$dxc/dxcompiler.dll") { $env:PATH = "$dxc;$env:PATH" }
Set-Location $env:RUNNER_TEMP
npm install --prefix pw --ignore-scripts --no-fund --no-audit playwright@1.62.1
$env:NODE_PATH = "$env:RUNNER_TEMP\pw\node_modules"
$asset = 'Dawn-3ccc7b5f11c6c27abf73da9740ee0e2210f41c84-windows-latest-Release'
curl.exe -fsSL --retry 3 -o dawn.tgz "https://github.com/google/dawn/releases/download/v20261218.113410/$asset.tar.gz"
if ((Get-FileHash dawn.tgz).Hash -ne '9207c1c0796154f4167b458e0a94b90b68648f9e2cac5f2845f0098335e656ab') {
    throw 'Dawn archive mismatch'
}
tar -xzf dawn.tgz
$env:DAWN = Join-Path $env:RUNNER_TEMP $asset
try {
    & $runner -Archive $zip -SHA256 $sha -Results "$env:RUNNER_TEMP\observed"
} finally {
    if (Test-Path observed/report.json) { Get-Content -Raw observed/report.json }
}
