# Builds the release of lemon-server.
#
# The result is an installer in the directory dist/. The installer is started
# by a double click and puts the release in place. There is also a portable
# zip that holds the same files.
#
#   powershell -ExecutionPolicy Bypass -File scripts\build-release.ps1
#
# The release holds the Node.js runtime, so that the command works on a
# computer that has no Node.js. The runtime makes the release big, it can be
# left out with -NoNode.
param(
    [switch]$NoNode,
    [switch]$Test,
    [string]$Version
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root 'dist'
$payload = Join-Path $dist 'payload'
$binDir = Join-Path $root 'bin'

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'go was not found in PATH, please install Go 1.21 or newer'
}
if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
    throw 'node was not found in PATH, please install Node.js 18 or newer'
}

if (-not $Version) {
    $Version = (Get-Content (Join-Path $root 'VERSION') -Raw).Trim()
}

# The judging core of Lemon.
$judgeDir = Join-Path $root 'judge'
$judgeName = if ($IsWindows -or $env:OS -eq 'Windows_NT') { 'lemon-judge.exe' } else { 'lemon-judge' }
$judge = Join-Path $binDir $judgeName

if (-not (Test-Path $binDir)) {
    New-Item -ItemType Directory -Path $binDir | Out-Null
}

Push-Location $judgeDir
try {
    Write-Host 'running go vet...'
    go vet ./...
    if ($LASTEXITCODE -ne 0) {
        throw 'go vet failed'
    }

    if ($Test) {
        Write-Host 'running go test...'
        go test ./...
        if ($LASTEXITCODE -ne 0) {
            throw 'go test failed'
        }
    }

    Write-Host "building $judge..."
    go build -o $judge .
    if ($LASTEXITCODE -ne 0) {
        throw 'go build failed'
    }
} finally {
    Pop-Location
}

# The files of the release.
if (Test-Path $payload) {
    [System.IO.Directory]::Delete($payload, $true)
}
New-Item -ItemType Directory -Path $payload | Out-Null
New-Item -ItemType Directory -Path (Join-Path $payload 'bin') | Out-Null
New-Item -ItemType Directory -Path (Join-Path $payload 'samples\contest') | Out-Null

Copy-Item $judge (Join-Path $payload 'bin')
Copy-Item (Join-Path $root 'launcher\superlemon.cmd') (Join-Path $payload 'bin')
Copy-Item (Join-Path $root 'launcher\superlemon') (Join-Path $payload 'bin')
Copy-Item (Join-Path $root 'server') (Join-Path $payload 'server') -Recurse
Copy-Item (Join-Path $root 'VERSION') $payload
Copy-Item (Join-Path $root 'README.md') $payload
Copy-Item (Join-Path $root 'LICENSE') $payload

# The demo contest. It has no contestants, so that the ranking of a new
# contest starts empty.
& node (Join-Path $root 'scripts\make-sample.js') (Join-Path $root 'contest\lemon-contest.cdf') (Join-Path $payload 'samples\contest\lemon-contest.cdf')
if ($LASTEXITCODE -ne 0) {
    throw 'the sample contest was not written'
}
Copy-Item (Join-Path $root 'contest\settings.json') (Join-Path $payload 'samples\contest')
Copy-Item (Join-Path $root 'contest\data') (Join-Path $payload 'samples\contest\data') -Recurse

# The runtime of Node.js.
if (-not $NoNode) {
    $node = (Get-Command node).Source
    New-Item -ItemType Directory -Path (Join-Path $payload 'runtime') | Out-Null
    Copy-Item $node (Join-Path $payload 'runtime\node.exe')
    Write-Host "added the runtime of Node.js ($node)"
}

# The information about the release.
$information = [ordered]@{
    name      = 'superlemon'
    version   = $Version
    publisher = 'lemon-server'
    homepage  = 'https://github.com/'
    command   = 'superlemon'
} | ConvertTo-Json
[System.IO.File]::WriteAllText((Join-Path $payload 'install.json'), $information, (New-Object System.Text.UTF8Encoding($false)))

# The installer.
#
# The name of the file must not hold the words "setup", "install" or
# "update". Windows treats such a file as the installer of a program and
# asks for the rights of an administrator, even when the program does not
# need them. The release is installed for the user alone, so the extra
# question is only in the way.
$installerDir = Join-Path $root 'tools\installer'
$stub = Join-Path $dist 'superlemon-release.exe'

Push-Location $installerDir
try {
    Write-Host 'running go vet...'
    go vet ./...
    if ($LASTEXITCODE -ne 0) {
        throw 'go vet failed'
    }

    Write-Host "building $stub..."
    go build -o $stub .
    if ($LASTEXITCODE -ne 0) {
        throw 'go build failed'
    }
} finally {
    Pop-Location
}

# The installer with the files of the release inside of it.
$setup = Join-Path $dist "superlemon-$Version-release.exe"
& $stub pack $payload $setup
if ($LASTEXITCODE -ne 0) {
    throw 'the installer was not written'
}

# The same files in a zip, for the computers that have no installer.
$portable = Join-Path $dist "superlemon-$Version-portable.zip"
& $stub zip $payload $portable
if ($LASTEXITCODE -ne 0) {
    throw 'the portable zip was not written'
}

$hash = (Get-FileHash $setup -Algorithm SHA256).Hash.ToLower()
[System.IO.File]::WriteAllText("$setup.sha256", "$hash  $(Split-Path -Leaf $setup)`n", (New-Object System.Text.UTF8Encoding($false)))

Write-Host ''
Write-Host 'the release is ready:'
Write-Host "  $setup"
Write-Host "  $portable"
Write-Host "  $setup.sha256"