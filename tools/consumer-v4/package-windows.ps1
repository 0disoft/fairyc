# Producer. Use PowerShell 7 from a clean checkout on Windows x64.
param([Parameter(Mandatory)][string]$OutputDirectory)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (!$IsWindows -or ![Environment]::Is64BitProcess) { throw 'Windows x64 required' }
if (git status --porcelain --untracked-files=all) { throw 'Dirty checkout' }
$rev = git rev-parse HEAD
$out = (New-Item -ItemType Directory -Path $OutputDirectory).FullName
$kit = (New-Item -ItemType Directory -Path "$out/kit").FullName
New-Item -ItemType Directory -Path "$kit/bin" | Out-Null
git archive -o "$out/source.tar" $rev LICENSE NOTICE LICENSING.md THIRD_PARTY_NOTICES.md GO-LICENSE.txt LICENSE-LLVM-EXCEPTION tools/consumer-v4 examples/batch examples/webgpu_submit examples/webgpu_move_x/sprite.wgsl
tar -xf "$out/source.tar" -C $kit
foreach ($cmd in 'fairyc','fairyc-lsp') {
    go build -trimpath -mod=readonly -buildvcs=true -o "$kit/bin/$cmd.exe" "./cmd/$cmd"
}
if ((git rev-parse HEAD) -cne $rev -or (git status --porcelain --untracked-files=all)) { throw 'Source changed' }
$identity = & "$kit/bin/fairyc.exe" --version
if ($identity -cnotcontains "revision: $rev" -or $identity -cnotcontains 'modified: false') { throw 'Compiler mismatch' }
[IO.File]::WriteAllText("$kit/IDENTITY", ($identity -join "`n") + "`n")
[IO.File]::WriteAllText("$kit/REVISION", "$rev`n")
$lines = Get-ChildItem -LiteralPath $kit -Recurse -File | Sort-Object FullName | ForEach-Object {
    $path = [IO.Path]::GetRelativePath($kit, $_.FullName).Replace('\','/')
    (Get-FileHash -LiteralPath $_.FullName).Hash.ToLowerInvariant() + '  ./' + $path
}
[IO.File]::WriteAllText("$kit/SHA256SUMS", ($lines -join "`n") + "`n")
$name = 'fairyc-consumer-windows-amd64.zip'
[IO.Compression.ZipFile]::CreateFromDirectory($kit, "$out/$name")
$digest = (Get-FileHash "$out/$name").Hash.ToLowerInvariant()
[IO.File]::WriteAllText("$out/$name.sha256", "$digest  $name`n")
Write-Output "$rev $digest"
