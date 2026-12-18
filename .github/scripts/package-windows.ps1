$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$tag = $env:RELEASE_VERSION
if ($tag -cnotmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { throw 'Expected a stable version tag' }

$dest = Join-Path $env:RUNNER_TEMP 'distribution'
New-Item -ItemType Directory -Path $dest | Out-Null
$baseline = Join-Path $env:RUNNER_TEMP 'baseline'
$previous = Join-Path $env:RUNNER_TEMP 'baseline.zip'
$name = 'fairyc-windows-amd64-preview-candidate.zip'
Invoke-WebRequest "https://github.com/0disoft/fairyc/releases/download/v0.39.0/$name" -OutFile $previous
if ((Get-FileHash $previous).Hash -ne 'cb5704eae298605754a5a0504d8d84605ec542aed52a9418953642268a2dabeb') {
    throw 'Unexpected v0.39.0 upgrade baseline'
}
Expand-Archive $previous $baseline

go mod download
node tools/release-preflight.mjs
bun tools/run-go.ts build -mod=readonly -trimpath -o "$env:RUNNER_TEMP\warm.exe" ./cmd/fairyc
$build = node tools/starter-smoke.mjs --package-local --release-version $tag | Tee-Object "$env:RUNNER_TEMP\package.log"
$receipt = (Resolve-Path (($build[-1] | ConvertFrom-Json).receipt)).Path
$zip = Join-Path (Split-Path $receipt) $name
$installed = Join-Path $env:RUNNER_TEMP 'installed'
Expand-Archive $zip $installed
try {
    $smoke = node tools/release-candidate-smoke.mjs --installed $installed --release-version $tag --revision $env:GITHUB_SHA --package-receipt $receipt --upgrade-baseline $baseline | Tee-Object "$env:RUNNER_TEMP\smoke.log"
} catch {
    Get-Content "$env:RUNNER_TEMP\smoke.log" -Tail 12
    $latest = Get-ChildItem .cache/release-candidate-smoke-* -Directory | Sort-Object LastWriteTime -Descending | Select-Object -First 1
    if ($latest) {
        Get-ChildItem $latest.FullName -File | Sort-Object LastWriteTime -Descending |
            Select-Object -First 1 | Get-Content | Where-Object { $_ -match "\.go:[0-9]+|FAIL|error|panic" } | Select-Object -Last 25 | ForEach-Object { $_.Substring(0, [Math]::Min(500, $_.Length)) }
    }
    throw
}
$checked = (Resolve-Path (($smoke[-1] | ConvertFrom-Json).receipt)).Path
Copy-Item $zip,"$zip.sha256" -Destination $dest
$record = Join-Path $dest 'windows.json'
node tools/release-candidate-record.mjs --platform $receipt $checked $record
node tools/release-candidate-record.mjs --verify-platform $record $dest
