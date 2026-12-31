#requires -Version 7.2
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
[CmdletBinding()]
param(
    [string]$SourceZip,
    [string]$GoExe = 'go'
)

$ErrorActionPreference = 'Stop'
if (-not $IsWindows -or [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne 'X64') {
    throw 'Run on Windows x64 with the Windows x64 Go toolchain.'
}
$go = (Get-Command -Name $GoExe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$pin = Get-Content -LiteralPath "$PSScriptRoot/upstream.json" -Raw | ConvertFrom-Json
if ($pin.project -cne 'https://github.com/NVIDIA/NOCA' -or
    $pin.commit -cnotmatch '^[a-f0-9]{40}$' -or $pin.zipSha256 -cnotmatch '^[a-f0-9]{64}$') {
    throw 'Invalid upstream pin.'
}
$cache = [IO.Directory]::CreateDirectory("$PSScriptRoot/.build").FullName
if (-not $SourceZip) {
    $SourceZip = Join-Path $cache "NOCA-$($pin.commit).zip"
    if (-not (Test-Path -LiteralPath $SourceZip -PathType Leaf)) {
        $tmp = Join-Path $cache ([IO.Path]::GetRandomFileName())
        Invoke-WebRequest "https://codeload.github.com/NVIDIA/NOCA/zip/$($pin.commit)" -OutFile $tmp -TimeoutSec 300
        if ((Get-FileHash -LiteralPath $tmp).Hash -ne $pin.zipSha256) { throw 'Download failed SHA-256 check.' }
        [IO.File]::Move($tmp, $SourceZip)
    }
}
$SourceZip = (Resolve-Path -LiteralPath $SourceZip).ProviderPath
if ((Get-FileHash -LiteralPath $SourceZip -Algorithm SHA256).Hash -ne $pin.zipSha256) {
    throw 'Unexpected upstream ZIP. Use the commit ZIP specified by upstream.json.'
}
Write-Host "Verified NVIDIA/NOCA $($pin.release) $($pin.commit)"
# Extract the Go tree to a new directory. Never patch a user's checkout in place.
$stage = [IO.Directory]::CreateDirectory((Join-Path $cache ([IO.Path]::GetRandomFileName()))).FullName
$up = [IO.Directory]::CreateDirectory("$stage/src").FullName
$prefix = "NOCA-$($pin.commit)/"
$archive = [IO.Compression.ZipFile]::OpenRead($SourceZip)
try {
    foreach ($entry in $archive.Entries) {
        if (-not $entry.Name -or -not $entry.FullName.StartsWith($prefix, [StringComparison]::Ordinal)) { continue }
        $relative = $entry.FullName.Substring($prefix.Length)
        if ($relative -cnotmatch '^(go\.mod$|go\.sum$|main\.go$|cmd/|internal/|agent_skills/|examples/guardrails/|security/|LICENSE$|NOTICE$|THIRD_PARTY_NOTICES\.md$)') { continue }
        $dest = [IO.Path]::GetFullPath("$up/$relative")
        if (-not $dest.StartsWith($up + '\', [StringComparison]::OrdinalIgnoreCase)) { throw 'Invalid archive entry.' }
        [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($dest))
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $dest)
    }
} finally { $archive.Dispose() }

# Restrict the demo entry point before Cobra parses any arguments.
$root = [IO.Path]::GetFullPath("$up/cmd/root.go")
$code = [IO.File]::ReadAllText($root)
$anchor = 'func Execute() {'
$loader = 'cobra.OnInitialize(initConfig)'
foreach ($s in @($anchor, $loader)) {
    if ([regex]::Matches($code, [regex]::Escape($s)).Count -ne 1) { throw 'Upstream cmd/root.go changed.' }
}
$code = $code.Replace($anchor, "$anchor`n    installWindowsDemo()").Replace($loader, '// Configuration is disabled in the offline demo.')
$replacement = [IO.Path]::GetFullPath("$stage/root.go")
[IO.File]::WriteAllText($replacement, "// Modified by the Windows API overlay.`n$code")
$files = [ordered]@{}
$files[$root] = $replacement
foreach ($relative in @(
    'cmd/demo_windows.go', 'cmd/api_windows.go', 'cmd/api_windows_test.go',
    'internal/router/process_windows.go', 'internal/router/process_windows_test.go'
)) {
    $target = [IO.Path]::GetFullPath("$up/$relative")
    if (Test-Path -LiteralPath $target) { throw "Upstream already defines $relative." }
    $files[$target] = (Resolve-Path -LiteralPath "$PSScriptRoot/overlay/$relative").ProviderPath
}
# Run this overlay's tests only. Upstream integration tests require other environments.
foreach ($dir in @('cmd', 'internal/router')) {
    foreach ($test in Get-ChildItem -LiteralPath "$up/$dir" -File -Filter '*_test.go') {
        $files[$test.FullName] = ''
    }
}
$overlay = Join-Path $stage 'overlay.json'
[IO.File]::WriteAllText($overlay, (@{Replace = $files} | ConvertTo-Json -Depth 4))

$settings = @{GOOS='windows'; GOARCH='amd64'; CGO_ENABLED='0'; GOWORK='off'; GOFLAGS=''; GOTOOLCHAIN='local'}
$previous = @{}
Push-Location -LiteralPath $up
try {
    foreach ($key in $settings.Keys) {
        $previous[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $settings[$key])
    }
    $options = @("-overlay=$overlay", '-mod=readonly', '-trimpath', '-buildvcs=false')
    & $go version
    if ($LASTEXITCODE) { throw 'Check Go installation.' }
    & $go test @options -count=1 -v ./cmd ./internal/router
    if ($LASTEXITCODE) { throw 'Overlay tests failed.' }
    $info = 'github.com/NVIDIA/NOCA/internal/buildinfo'
    $flags = "-s -w -X $info.Version=$($pin.release)-windows-api-demo -X $info.Commit=$($pin.commit) -X $info.Date=source"
    $built = Join-Path $stage 'noca-api-demo.exe'
    & $go build @options -ldflags $flags -o $built .
    if ($LASTEXITCODE) { throw 'Windows build failed.' }
    & "$PSScriptRoot/Test-Example.ps1" -Exe $built
    $dist = [IO.Directory]::CreateDirectory("$PSScriptRoot/dist").FullName
    [IO.File]::Copy($built, "$dist/noca-api-demo.exe", $true)
    Write-Host "Built $dist\noca-api-demo.exe"
} finally {
    Pop-Location
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key]) }
}
