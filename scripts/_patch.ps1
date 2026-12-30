function Invoke-Patch {
    param([Parameter(Mandatory = $true)][string]$Content)
    $tmp = Join-Path $env:TEMP ('lemon-patch-' + [guid]::NewGuid().ToString('N') + '.patch')
    $enc = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($tmp, ($Content -replace "`r`n", "`n"), $enc)
    try {
        node E:\superlemon\scripts\apply-patch.js $tmp
        if ($LASTEXITCODE -ne 0) { throw "apply_patch failed with exit code $LASTEXITCODE" }
    } finally {
        Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
    }
}