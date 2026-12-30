# Starts the lemon-server.
#
# The server is started with the path of the Lemon contest file, or with the
# directory that holds it:
#
#   scripts\start.ps1 E:\contests\mycontest
#   scripts\start.ps1 E:\contests\mycontest\mycontest.cdf
#
# The server listens on http://0.0.0.0:8080 by default, the address can be
# changed with the environment variables LEMON_SERVER_HOST and
# LEMON_SERVER_PORT.
param(
    [Parameter(Position = 0)]
    [string]$Contest,
    [switch]$Background
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

$binDir = Join-Path $root 'bin'
$judge = Join-Path $binDir 'lemon-judge.exe'
if (-not (Test-Path $judge)) {
    $judge = Join-Path $binDir 'lemon-judge'
}
if (-not (Test-Path $judge)) {
    throw 'the judging core is missing, run scripts\build.ps1 first'
}

$arguments = @('server/server.js')
if ($Contest) {
    $arguments += $Contest
}

Push-Location $root
try {
    if ($Background) {
        $out = Join-Path $binDir 'server.log'
        $err = Join-Path $binDir 'server.err.log'

        # The server is started through "cmd /c start" so that it gets its own
        # process group. Otherwise it would be killed together with the shell
        # that started it.
        $quoted = $arguments | ForEach-Object { '"' + $_ + '"' }
        $command = 'node {0} 1>>"{1}" 2>>"{2}"' -f ($quoted -join ' '), $out, $err
        Start-Process -FilePath 'cmd.exe' `
            -ArgumentList '/c', 'start', '""', '/b', 'cmd.exe', '/c', $command `
            -WorkingDirectory $root -WindowStyle Hidden

        Start-Sleep -Seconds 1
        Write-Host 'lemon-server started in the background'
        Write-Host "  log:    $out"
        Write-Host "  errors: $err"
        Write-Host '  stop it with: Get-CimInstance Win32_Process -Filter "Name=''node.exe''" | Where-Object { $_.CommandLine -match ''server/server.js'' } | ForEach-Object { Stop-Process -Id $_.ProcessId }'
    } else {
        & node @arguments
    }
} finally {
    Pop-Location
}