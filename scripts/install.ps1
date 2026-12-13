# Install the latest (or a given) asagao release for Windows.
# This installs the browser build (the asagao_* archives): the binary
# includes the Gio browser and JavaScript, so `asagao browser` works.
#
#   irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1 | iex
#
# Uninstall (Issue #798): remove what this script installed. Settings,
# cookies, bookmarks and caches are kept unless -Purge is also given.
# `irm | iex` cannot pass parameters, so run the script as a script block:
#
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1))) -Uninstall
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/kujirahand/asagao-browser/main/scripts/install.ps1))) -Uninstall -Purge
#
# Environment:
#   ASAGAO_VERSION      version tag to install (default: latest)
#   ASAGAO_INSTALL_DIR  install directory (default: %LOCALAPPDATA%\Programs\asagao)
# The old HTML2PDF_VERSION / HTML2PDF_INSTALL_DIR names are still
# accepted as a fallback when the ASAGAO_* ones are not set.
param(
    [string]$Version = $env:ASAGAO_VERSION,
    [switch]$Uninstall,
    [switch]$Purge
)

$ErrorActionPreference = 'Stop'

if ($Purge -and -not $Uninstall) { throw 'install.ps1: -Purge can only be used together with -Uninstall' }

# The install directory; the uninstaller looks in the same place.
$dir = $env:ASAGAO_INSTALL_DIR
if (-not $dir) { $dir = $env:HTML2PDF_INSTALL_DIR }
if (-not $dir) { $dir = Join-Path $env:LOCALAPPDATA 'Programs\asagao' }

# Uninstall removes asagao.exe (and the install directory once it is
# empty). The browser's own data (config.toml, cookies, bookmarks,
# localStorage under %APPDATA%\asagao-browser, and the HTTP and font
# caches under %LOCALAPPDATA%\asagao-browser) is listed and kept, and
# removed only with -Purge. The user PATH is not edited: the installer
# never adds to it, and rewriting it here could expand %VAR% entries.
function Invoke-AsagaoUninstall {
    $exe = Join-Path $dir 'asagao.exe'
    if (Test-Path -LiteralPath $exe -PathType Leaf) {
        try {
            Remove-Item -LiteralPath $exe -Force
        } catch {
            throw "install.ps1: cannot remove $exe (close asagao and try again): $($_.Exception.Message)"
        }
        Write-Host "install.ps1: removed $exe"
    } else {
        Write-Host "install.ps1: asagao.exe was not found in $dir (nothing to remove)"
    }
    if ((Test-Path -LiteralPath $dir -PathType Container) -and -not (Get-ChildItem -LiteralPath $dir -Force)) {
        Remove-Item -LiteralPath $dir -Force
        Write-Host "install.ps1: removed the empty folder $dir"
    }

    $kept = $false
    foreach ($base in @($env:APPDATA, $env:LOCALAPPDATA)) {
        if (-not $base) { continue }
        $data = Join-Path $base 'asagao-browser'
        if (-not (Test-Path -LiteralPath $data -PathType Container)) { continue }
        if ($Purge) {
            Remove-Item -LiteralPath $data -Recurse -Force
            Write-Host "install.ps1: removed $data"
        } else {
            Write-Host "install.ps1: kept your settings and data in $data"
            $kept = $true
        }
    }
    if ($kept) { Write-Host 'install.ps1: to remove them too, run the uninstall again with -Purge' }

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @()
    if ($userPath) { $entries = $userPath -split ';' | ForEach-Object { $_.TrimEnd('\') } }
    if ($entries -contains $dir.TrimEnd('\')) {
        Write-Host "install.ps1: $dir is still in your user PATH; remove it in the Environment Variables settings if you no longer need it."
    }
    Write-Host 'install.ps1: uninstall finished'
}

if ($Uninstall) {
    Invoke-AsagaoUninstall
    return
}

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = 'kujirahand/asagao-browser'

if (-not $Version) { $Version = $env:HTML2PDF_VERSION }
if (-not $Version) { $Version = 'latest' }

switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "install.ps1: unsupported architecture: $($env:PROCESSOR_ARCHITECTURE)" }
}

if ($Version -eq 'latest') {
    $tag = $null
    try {
        $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest" -UseBasicParsing
        $tag = $release.tag_name
    } catch {
        # The API is rate-limited for unauthenticated callers; fall back to
        # the /releases/latest redirect, which has no such quota.
        try {
            $resp = Invoke-WebRequest -Uri "https://github.com/$repo/releases/latest" -UseBasicParsing
            $final = $resp.BaseResponse.ResponseUri.AbsoluteUri
            if ($final -match '/tag/(.+)$') { $tag = $Matches[1] }
        } catch { }
    }
    if (-not $tag) { throw 'install.ps1: could not determine the latest release tag' }
} else {
    $tag = $Version
}

# A tag may contain '/' (e.g. release/v1.0.0); build-release.sh replaces
# it with '-' in archive names, while the download URL keeps the raw tag.
$fileTag = $tag -replace '/', '-'
$archive = "asagao_${fileTag}_windows_${arch}.zip"
$base = "https://github.com/$repo/releases/download/$tag"

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("asagao-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null

try {
    Write-Host "install.ps1: downloading $archive"
    $zipPath = Join-Path $tmp $archive
    $sumPath = Join-Path $tmp 'checksums.txt'
    Invoke-WebRequest -Uri "$base/$archive" -OutFile $zipPath -UseBasicParsing
    Invoke-WebRequest -Uri "$base/checksums.txt" -OutFile $sumPath -UseBasicParsing

    $expected = $null
    foreach ($line in Get-Content $sumPath) {
        $parts = $line.Trim() -split '\s+', 2
        if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -eq $archive) {
            $expected = $parts[0]
            break
        }
    }
    if (-not $expected) { throw "install.ps1: $archive not found in checksums.txt" }

    $actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash
    if ($actual.ToLower() -ne $expected.ToLower()) {
        throw "install.ps1: checksum mismatch for $archive (expected $expected, got $actual); nothing was installed"
    }
    Write-Host 'install.ps1: checksum OK'

    $extract = Join-Path $tmp 'extract'
    Expand-Archive -Path $zipPath -DestinationPath $extract -Force

    New-Item -ItemType Directory -Path $dir -Force | Out-Null

    foreach ($name in 'asagao.exe') {
        $src = Get-ChildItem -Path $extract -Recurse -Filter $name | Select-Object -First 1
        if (-not $src) { throw "install.ps1: $name not found in $archive" }
        Copy-Item -Path $src.FullName -Destination (Join-Path $dir $name) -Force
    }

    Write-Host "install.ps1: installed asagao.exe to $dir"
    & (Join-Path $dir 'asagao.exe') version

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $entries = @()
    if ($userPath) { $entries = $userPath -split ';' | ForEach-Object { $_.TrimEnd('\') } }
    if ($entries -notcontains $dir.TrimEnd('\')) {
        Write-Host "install.ps1: $dir is not in your PATH. Add it to the user PATH with:"
        Write-Host "  [Environment]::SetEnvironmentVariable('Path', `$env:Path + ';$dir', 'User')"
        Write-Host '  (then restart the terminal)'
    }
} finally {
    Remove-Item -Path $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
