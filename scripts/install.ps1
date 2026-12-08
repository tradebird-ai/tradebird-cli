# Install a Tradebird CLI release from GitHub.
& {
    $ErrorActionPreference = 'Stop'
    if ($env:OS -ne 'Windows_NT') {
        throw 'Use install.sh on macOS and Linux.'
    }
    # WOW64 supplies the native architecture when PowerShell runs under emulation.
    $windowsArchitecture = $env:PROCESSOR_ARCHITEW6432
    if (!$windowsArchitecture) {
        $windowsArchitecture = $env:PROCESSOR_ARCHITECTURE
    }
    if ($windowsArchitecture -notin @('AMD64', 'ARM64')) {
        $runtimeArchitecture = 'unknown'
        if ('System.Runtime.InteropServices.RuntimeInformation' -as [type]) {
            $runtimeArchitecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
        }
        $windowsArchitecture = switch ($runtimeArchitecture) {
            X64 { 'AMD64' }
            Arm64 { 'ARM64' }
            default {
                throw "Tradebird CLI requires x64 or Arm64 Windows. Detected Windows architecture '$windowsArchitecture' and .NET architecture '$runtimeArchitecture'."
            }
        }
    }
    $architecture = $windowsArchitecture.ToLowerInvariant()

    $repository = 'https://github.com/tradebird-ai/tradebird-cli/releases'
    $versionPattern = '[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]+)?'
    $version = $env:TRADEBIRD_VERSION -creplace '^v', ''
    if ($version -and $version -cnotmatch "^$versionPattern$") {
        throw 'Set TRADEBIRD_VERSION to a release version such as 0.1.0.'
    }
    $release = if ($version) { "download/v$version" } else { 'latest/download' }
    $response = Invoke-WebRequest -UseBasicParsing -Uri "$repository/$release/SHA256SUMS"
    $checksums = if ($response.Content -is [byte[]]) {
        [System.Text.Encoding]::UTF8.GetString($response.Content)
    } else {
        $response.Content
    }
    $recordPattern = "^([A-Fa-f0-9]{64})\s+(tradebird_($versionPattern)_windows_$architecture\.zip)$"
    $records = @(foreach ($line in ($checksums -split '\r?\n')) {
        if ($line -cmatch $recordPattern -and (!$version -or $Matches[3] -ceq $version)) {
            [PSCustomObject]@{ Hash = $Matches[1]; Asset = $Matches[2]; Version = $Matches[3] }
        }
    })
    if ($records.Count -ne 1) {
        throw "Could not find one release archive for windows/$architecture."
    }
    $package = $records[0]

    $installDir = $env:TRADEBIRD_INSTALL_DIR
    if (!$installDir) {
        $installDir = Join-Path $env:LOCALAPPDATA 'Programs\Tradebird\bin'
    }
    $installDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($installDir)
    [void][System.IO.Directory]::CreateDirectory($installDir)
    $target = Join-Path $installDir 'tradebird.exe'
    if (Test-Path -LiteralPath $target -PathType Container) {
        throw 'Choose an install directory without a tradebird.exe subdirectory.'
    }
    $temporary = Join-Path $installDir ('.tradebird-install-' + [Guid]::NewGuid().ToString('N'))
    [void][System.IO.Directory]::CreateDirectory($temporary)
    try {
        $download = Join-Path $temporary $package.Asset
        Invoke-WebRequest -UseBasicParsing -Uri "$repository/download/v$($package.Version)/$($package.Asset)" -OutFile $download
        if ((Get-FileHash -LiteralPath $download -Algorithm SHA256).Hash -ne $package.Hash) {
            throw 'The download failed SHA-256 verification.'
        }

        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $archive = [System.IO.Compression.ZipFile]::OpenRead($download)
        try {
            foreach ($name in @('tradebird.exe', 'LICENSE', 'THIRD_PARTY_NOTICES')) {
                $entry = $archive.GetEntry($name)
                if ($null -eq $entry) { throw "The release archive is missing $name." }
                [System.IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $temporary $name))
            }
        } finally {
            $archive.Dispose()
        }

        $licenses = Join-Path $installDir 'tradebird-licenses'
        [void][System.IO.Directory]::CreateDirectory($licenses)
        foreach ($name in @('LICENSE', 'THIRD_PARTY_NOTICES')) {
            [System.IO.File]::Copy((Join-Path $temporary $name), (Join-Path $licenses $name), $true)
        }
        $binary = Join-Path $temporary 'tradebird.exe'
        if ([System.IO.File]::Exists($target)) {
            [System.IO.File]::Replace($binary, $target, (Join-Path $temporary 'previous.exe'))
        } else {
            [System.IO.File]::Move($binary, $target)
        }
    } finally {
        foreach ($name in @($package.Asset, 'tradebird.exe', 'LICENSE', 'THIRD_PARTY_NOTICES', 'previous.exe')) {
            [System.IO.File]::Delete((Join-Path $temporary $name))
        }
        [System.IO.Directory]::Delete($temporary)
    }
    Write-Output "Installed Tradebird CLI $($package.Version) to $target"

    if ($env:TRADEBIRD_NO_MODIFY_PATH -eq '1') { return }
    try {
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if (($userPath -split ';') -notcontains $installDir) {
            $updatedPath = (@($installDir, $userPath) | Where-Object { $_ }) -join ';'
            [Environment]::SetEnvironmentVariable('Path', $updatedPath, 'User')
        }
        if (($env:Path -split ';') -notcontains $installDir) {
            $env:Path = "$installDir;$env:Path"
        }
    } catch {
        Write-Warning "Could not update your PATH. Run the installed CLI at $target."
    }
}
