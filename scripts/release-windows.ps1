# Build the asagao browser binary natively on Windows (CGO required) and
# upload it to the GitHub Release for a given version.
#
#   just release-windows v0.0.1
#   powershell -File scripts/release-windows.ps1 v0.0.1 [-DryRun]
#
# Requirements: Go, a C compiler (gcc, e.g. MinGW-w64) in PATH, and the
# GitHub CLI (gh) signed in with access to kujirahand/asagao-browser.
#
# The script builds only the browser archive for this machine's
# architecture (asagao_<version>_windows_<arch>.zip), uploads it
# with `gh release upload --clobber` (creating the release first when it
# does not exist yet), and refreshes the release's checksums.txt entry
# for that archive so the SHA-256 stays correct.
param(
    [Parameter(Mandatory = $true, Position = 0)]
    [string]$Version,
    [switch]$DryRun
)

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = 'kujirahand/asagao-browser'

# Accept both "0.0.1" and "v0.0.1"; release tags carry the leading v.
$tag = if ($Version -match '^v') { $Version } else { "v$Version" }
# build-release.sh replaces '/' with '-' in archive names.
$fileTag = $tag -replace '/', '-'

switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "release-windows.ps1: unsupported architecture: $($env:PROCESSOR_ARCHITECTURE)" }
}

function Require-Command($name, $hint) {
    if (-not (Get-Command $name -ErrorAction SilentlyContinue)) {
        throw "release-windows.ps1: '$name' not found in PATH. $hint"
    }
}
Require-Command 'go' 'Install Go from https://go.dev/dl/'
Require-Command 'gcc' 'The browser build uses CGO; install MinGW-w64 gcc (e.g. via MSYS2) and put it in PATH.'
Require-Command 'gh' 'Install the GitHub CLI from https://cli.github.com/ and run `gh auth login`.'

$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Set-Location $root

# The embedded version must match the release, so build from the tag's
# commit when the tag is available locally.
$tagCommit = $null
try { $tagCommit = (git rev-parse "$tag^{commit}" 2>$null) } catch { }
if ($tagCommit) {
    $head = (git rev-parse HEAD).Trim()
    if ($head -ne $tagCommit.Trim()) {
        throw "release-windows.ps1: HEAD does not match tag $tag. Run: git checkout $tag"
    }
} else {
    Write-Host "release-windows.ps1: warning: tag $tag not found locally (run `git fetch --tags`); building from HEAD as-is"
}
$dirty = git status --porcelain
if ($dirty) {
    Write-Host 'release-windows.ps1: warning: working tree has uncommitted changes; they are not part of the build inputs check'
}

$archive = "asagao_${fileTag}_windows_${arch}.zip"
$dist = Join-Path $root 'dist'
New-Item -ItemType Directory -Path $dist -Force | Out-Null
$zipPath = Join-Path $dist $archive

$stage = Join-Path ([IO.Path]::GetTempPath()) ("asagao-release-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    Write-Host "release-windows.ps1: building asagao (browser, windows/$arch) for $tag"
    $env:CGO_ENABLED = '1'
    & go build -trimpath -tags 'novulkan browser asagao_js asagao_websocket' -ldflags "-s -w -X main.version=$tag" -o (Join-Path $stage 'asagao.exe') ./cmd/asagao
    if ($LASTEXITCODE -ne 0) { throw 'release-windows.ps1: go build failed' }

    $ver = & (Join-Path $stage 'asagao.exe') version
    Write-Host "release-windows.ps1: built binary reports: $ver"
    if ($ver -notmatch [regex]::Escape($tag)) {
        throw "release-windows.ps1: built binary version '$ver' does not contain $tag"
    }

    Copy-Item (Join-Path $root 'README.md'), (Join-Path $root 'README-ja.md'), (Join-Path $root 'LICENSE') $stage
    if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
    Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zipPath
    $hash = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLower()
    Write-Host "release-windows.ps1: packaged $archive (sha256 $hash)"

    if ($DryRun) {
        Write-Host 'release-windows.ps1: -DryRun: skipping upload'
        return
    }

    & gh auth status --hostname github.com *> $null
    if ($LASTEXITCODE -ne 0) { throw 'release-windows.ps1: gh is not signed in. Run `gh auth login`.' }

    $releaseExists = $true
    & gh release view $tag --repo $repo *> $null
    if ($LASTEXITCODE -ne 0) { $releaseExists = $false }

    if (-not $releaseExists) {
        Write-Host "release-windows.ps1: creating release $tag"
        & gh release create $tag --repo $repo --title $tag --generate-notes $zipPath
        if ($LASTEXITCODE -ne 0) { throw 'release-windows.ps1: gh release create failed' }
    } else {
        Write-Host "release-windows.ps1: uploading $archive to release $tag"
        & gh release upload $tag --repo $repo --clobber $zipPath
        if ($LASTEXITCODE -ne 0) { throw 'release-windows.ps1: gh release upload failed' }
    }

    # Refresh checksums.txt: replace (or add) this archive's line, keeping
    # the entries for the other platforms' archives untouched.
    $sumPath = Join-Path $stage 'checksums.txt'
    $lines = @()
    & gh release download $tag --repo $repo --pattern 'checksums.txt' --dir $stage *> $null
    if (($LASTEXITCODE -eq 0) -and (Test-Path $sumPath)) {
        $lines = Get-Content $sumPath | Where-Object { $_ -and ($_ -notmatch [regex]::Escape($archive)) }
    }
    $lines += "$hash  $archive"
    [IO.File]::WriteAllLines((Join-Path $dist 'checksums.txt'), $lines)
    & gh release upload $tag --repo $repo --clobber (Join-Path $dist 'checksums.txt')
    if ($LASTEXITCODE -ne 0) { throw 'release-windows.ps1: uploading checksums.txt failed' }

    Write-Host "release-windows.ps1: done: https://github.com/$repo/releases/tag/$tag"
} finally {
    Remove-Item -Path $stage -Recurse -Force -ErrorAction SilentlyContinue
}
