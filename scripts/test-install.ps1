# Smoke-test the shipped PowerShell installer against local release assets.
param([Parameter(Mandatory)][string]$Assets, [Parameter(Mandatory)][string]$Version)
$ErrorActionPreference = 'Stop'
$assets = (Resolve-Path -LiteralPath $Assets).Path
$installer = Join-Path $assets 'install.ps1'
$temporaryParent = (Resolve-Path -LiteralPath ([IO.Path]::GetTempPath())).Path.TrimEnd([IO.Path]::DirectorySeparatorChar)
$temporary = Join-Path $temporaryParent ('tradebird-install-test-' + [Guid]::NewGuid().ToString('N'))
$env:TRADEBIRD_INSTALL_DIR = Join-Path $temporary 'win install'
$env:TRADEBIRD_NO_MODIFY_PATH = '1'
$env:TRADEBIRD_VERSION = $null
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$sessionPath = $env:Path
$base = 'https://github.com/tradebird-ai/tradebird-cli/releases'
$requested = [System.Collections.Generic.List[string]]::new()
$corrupt = $false
$probeArchive = $false
$architectureProbeMessage = 'Selected a release archive.'

function Invoke-WebRequest {
    param([switch]$UseBasicParsing, [string]$Uri, [string]$OutFile)
    if (!$Uri.StartsWith($base + '/')) { throw "Unexpected release URL $Uri" }
    $requested.Add($Uri.Substring($base.Length))
    $name = $Uri.Split('/')[-1]
    if (!$OutFile) {
        return [PSCustomObject]@{ Content = [IO.File]::ReadAllBytes((Join-Path $assets $name)) }
    }
    if ($probeArchive) { throw $architectureProbeMessage }
    if ($corrupt) { [IO.File]::WriteAllText($OutFile, 'damaged asset') }
    else { Copy-Item -LiteralPath (Join-Path $assets $name) -Destination $OutFile }
}

function Assert-ReleaseArchitecture {
    param([string]$ProcessArchitecture, [string]$WowArchitecture, [string]$ExpectedArchitecture)
    $previousProcessArchitecture = $env:PROCESSOR_ARCHITECTURE
    $previousWowArchitecture = $env:PROCESSOR_ARCHITEW6432
    $probeArchive = $true
    $record = $requested.Count
    try {
        $env:PROCESSOR_ARCHITECTURE = $ProcessArchitecture
        $env:PROCESSOR_ARCHITEW6432 = $WowArchitecture
        try {
            & $installer | Out-Host
            throw 'The installer did not stop at the archive download.'
        } catch {
            if ($_.Exception.Message -ne $architectureProbeMessage) { throw }
        }
        $expectedArchive = "/download/v$Version/tradebird_${Version}_windows_$ExpectedArchitecture.zip"
        if ($requested.Count -ne ($record + 2) -or $requested[$record + 1] -ne $expectedArchive) {
            throw "Expected $expectedArchive for Windows architecture '$ProcessArchitecture' with WOW64 architecture '$WowArchitecture'."
        }
    } finally {
        $env:PROCESSOR_ARCHITECTURE = $previousProcessArchitecture
        $env:PROCESSOR_ARCHITEW6432 = $previousWowArchitecture
    }
}

try {
    Get-Content -LiteralPath $installer -Raw | Invoke-Expression | Out-Host
    $exe = Join-Path $env:TRADEBIRD_INSTALL_DIR 'tradebird.exe'
    if ((& $exe --version) -ne "tradebird version $Version") { throw "Installed binary did not report $Version" }
    if ($requested[0] -ne '/latest/download/SHA256SUMS') { throw 'Expected the latest release checksums' }
    if (!(Test-Path -LiteralPath (Join-Path $env:TRADEBIRD_INSTALL_DIR 'tradebird-licenses/THIRD_PARTY_NOTICES'))) {
        throw 'Missing installed licenses'
    }
    $env:TRADEBIRD_VERSION = "v$Version"
    & $installer | Out-Host
    if ($requested[2] -ne "/download/v$Version/SHA256SUMS") { throw 'Expected pinned release checksums' }
    $installedHash = (Get-FileHash -LiteralPath $exe).Hash
    $corrupt = $true
    $failed = $false
    try { & $installer | Out-Host } catch {
        if ($_ -notmatch 'SHA-256') { throw }
        $failed = $true
    }
    if (!$failed -or (Get-FileHash -LiteralPath $exe).Hash -ne $installedHash) {
        throw 'Checksum rejection changed the installed CLI'
    }
    if ([Environment]::GetEnvironmentVariable('Path', 'User') -ne $userPath -or $env:Path -ne $sessionPath) {
        throw 'The no-PATH flag changed settings'
    }
    $runtimeArchitecture = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
        X64 { 'amd64' }
        Arm64 { 'arm64' }
    }
    Assert-ReleaseArchitecture 'AMD64' '' 'amd64'
    Assert-ReleaseArchitecture 'ARM64' '' 'arm64'
    Assert-ReleaseArchitecture 'x86' 'AMD64' 'amd64'
    Assert-ReleaseArchitecture 'x86' 'ARM64' 'arm64'
    Assert-ReleaseArchitecture '' '' $runtimeArchitecture
    Write-Output 'PowerShell installer passed architecture selection, latest, pinned reinstall, no-PATH and bad checksum tests.'
} finally {
    if (Test-Path -LiteralPath $temporary) {
        $resolved = (Resolve-Path -LiteralPath $temporary).Path
        if ((Split-Path -Parent $resolved) -ne $temporaryParent) { throw 'Unexpected test directory' }
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
