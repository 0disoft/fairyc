# Standalone consumer. Extract into a new temporary directory and always uninstall.
param([Parameter(Mandatory)][string]$Archive,
      [Parameter(Mandatory)][ValidatePattern('^[0-9a-fA-F]{64}$')][string]$SHA256,
      [Parameter(Mandatory)][string]$Results)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if ((Get-FileHash -LiteralPath $Archive).Hash -ne $SHA256) { throw 'Archive digest mismatch' }
if (!$IsWindows -or ![Environment]::Is64BitProcess) { throw 'Windows x64 required' }
$root = Join-Path ([IO.Path]::GetTempPath()) ("Fairy C " + [guid]::NewGuid())
New-Item -ItemType Directory -Path $root | Out-Null
try {
    [IO.Compression.ZipFile]::ExtractToDirectory((Resolve-Path -LiteralPath $Archive).Path, $root)
    node "$root/tools/consumer-v4/windows.mjs" $Results
} finally {
    Remove-Item -LiteralPath $root -Recurse -Force
    if (Test-Path -LiteralPath $root) { throw 'Kit removal failed' }
}
