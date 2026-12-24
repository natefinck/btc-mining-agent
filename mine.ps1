$agent = Join-Path $PSScriptRoot 'bin\mining-agent.exe'
if ($args.Count -eq 0) { $args = @('help') }
if (-not (Test-Path -LiteralPath $agent -PathType Leaf)) {
    if ($args.Count -eq 1 -and $args[0] -ceq 'help') {
        Get-Content -LiteralPath (Join-Path $PSScriptRoot 'cmd\mining-agent\help.txt') -Encoding UTF8 -Raw
        return
    }
    throw 'Run .\setup.ps1 -NoStart to build the mining agent first.'
}
Push-Location -LiteralPath $PSScriptRoot
try {
    & $agent @args
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
