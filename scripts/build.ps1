# Builds the headless judging core of lemon-server.
#
# The result is bin/lemon-judge.exe (or bin/lemon-judge on Unix).
param(
    [switch]$Test
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$judgeDir = Join-Path $root 'judge'
$binDir = Join-Path $root 'bin'

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'go was not found in PATH, please install Go 1.20 or newer'
}

if (-not (Test-Path $binDir)) {
    New-Item -ItemType Directory -Path $binDir | Out-Null
}

$name = if ($IsWindows -or $env:OS -eq 'Windows_NT') { 'lemon-judge.exe' } else { 'lemon-judge' }
$target = Join-Path $binDir $name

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

    Write-Host "building $target..."
    go build -o $target .
    if ($LASTEXITCODE -ne 0) {
        throw 'go build failed'
    }
} finally {
    Pop-Location
}

Write-Host "built $target"
& $target version