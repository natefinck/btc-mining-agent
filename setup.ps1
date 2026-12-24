[CmdletBinding()]
param(
    [string] $MinerPath = $env:MINING_EXECUTABLE,
    [string] $PayoutAddress = $env:MINING_PAYOUT_ADDRESS,
    [string] $ReleaseTag,
    [string] $ReleaseAsset,
    [switch] $NoStart
)

$ErrorActionPreference = 'Stop'
$tag = 'v26.1'
$asset = 'cpuminer-opt-26.1-windows.zip'
$sha256 = 'caf59deb12831e40475c5245a76bf42f9ba2ff620065be5386b80ec55c998e9c'
$upstream = 'https://github.com/JayDDee/cpuminer-opt'
$fallback = 'See README.md for manual installation, then rerun with -MinerPath C:\path\to\cpuminer.exe.'

if ($env:OS -ne 'Windows_NT') { throw 'Run setup.ps1 on Windows. Use setup.sh on macOS or Linux.' }
$architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
if ($architecture -notin @('X64', 'Arm64')) {
    throw "cpuminer-opt setup does not support Windows/$architecture."
}
if (-not (Get-Command go -CommandType Application -ErrorAction SilentlyContinue)) {
    throw 'Install Go 1.24 or newer from https://go.dev/dl/ and rerun setup.'
}
$download = [bool]($ReleaseTag -or $ReleaseAsset)
if ($download -and ($ReleaseTag -cne $tag -or $ReleaseAsset -cne $asset)) {
    throw "Automatic downloads are pinned to $tag and $asset. $fallback"
}
if ($download -and $MinerPath) { throw 'Choose either -MinerPath or the release options.' }
if ($MinerPath) {
    if (-not (Test-Path -LiteralPath $MinerPath -PathType Leaf)) {
        throw "Could not find the supplied miner executable at $MinerPath. $fallback"
    }
    $MinerPath = (Get-Item -LiteralPath $MinerPath -ErrorAction Stop).FullName
}

function Find-CompatibleMiner([string] $Candidate, [switch] $Quiet) {
    # Windows PowerShell can surface redirected native stderr as a PowerShell error.
    $ErrorActionPreference = 'Continue'
    if ($Quiet) {
        $resolved = & $agent --check-miner $Candidate 2>$null
    } else {
        $resolved = & $agent --check-miner $Candidate
    }
    if ($LASTEXITCODE -eq 0) { return $resolved }
}

Write-Host "mining-agent setup on Windows/$architecture (upstream $tag)"
Push-Location $PSScriptRoot
try {
    $null = New-Item -ItemType Directory -Path bin -Force
    $agent = Join-Path $PSScriptRoot 'bin\mining-agent.exe'
    $target = Join-Path $PSScriptRoot 'bin\cpuminer-opt'
    $localMiner = Join-Path $target 'cpuminer-opt.exe'
    Write-Host 'Building mining-agent...'
    $previousCGO, $previousOS, $previousArch = $env:CGO_ENABLED, $env:GOOS, $env:GOARCH
    try {
        $env:CGO_ENABLED = '0'
        $env:GOOS = 'windows'
        $env:GOARCH = @{ X64 = 'amd64'; Arm64 = 'arm64' }[$architecture]
        & go build -trimpath -o $agent ./cmd/mining-agent
        if ($LASTEXITCODE -ne 0) { throw "Could not build mining-agent. go build exited with code $LASTEXITCODE." }
    } finally {
        $env:CGO_ENABLED, $env:GOOS, $env:GOARCH = $previousCGO, $previousOS, $previousArch
    }

    $configured = ''
    if (Test-Path -LiteralPath 'config.yaml') {
        $configured = & $agent --configured-miner
        if ($LASTEXITCODE -ne 0) { throw 'Fix config.yaml and rerun setup.' }
    }
    if ($configured) {
        if ($MinerPath -or $download) {
            throw 'config.yaml already sets mining_executable. Clear that setting to install a replacement with setup.'
        }
        if (-not (Find-CompatibleMiner $configured)) {
            throw 'Fix mining_executable in config.yaml or clear it to let setup find or install a miner.'
        }
        Write-Host "Using the miner configured in config.yaml ($configured)."
    } else {
        if (-not ($MinerPath -or $download)) {
            foreach ($candidate in @($localMiner, 'cpuminer-opt.exe', 'cpuminer.exe')) {
                $MinerPath = Find-CompatibleMiner $candidate -Quiet
                if ($MinerPath) {
                    Write-Host "Detected cpuminer-opt at $MinerPath"
                    break
                }
            }
        }

        if ($MinerPath -eq $localMiner) {
            if (-not (Find-CompatibleMiner $localMiner)) {
                throw "The local executable failed the SHA-256d check. $fallback"
            }
        } else {
            $work = Join-Path $PSScriptRoot ("bin\.cpuminer-install-" + [guid]::NewGuid())
            $stage = Join-Path $work 'install'
            $backup = Join-Path $work 'previous'
            $installed = $false
            try {
                $null = New-Item -ItemType Directory -Path $stage -Force
                if (-not $MinerPath) {
                    if ($architecture -ne 'X64') {
                        throw "Upstream $tag has no native Windows/$architecture ZIP. Supply a compatible reviewed build."
                    }
                    $zip = Join-Path $work $asset
                    $extracted = Join-Path $work 'extracted'
                    Write-Host "Downloading the official $asset..."
                    Invoke-WebRequest -UseBasicParsing -Uri "$upstream/releases/download/$tag/$asset" -OutFile $zip -TimeoutSec 120
                    Write-Host 'Verifying the archive against the pinned SHA-256 digest...'
                    if ((Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash -ine $sha256) {
                        throw "SHA-256 verification failed for $asset."
                    }
                    Expand-Archive -LiteralPath $zip -DestinationPath $extracted
                    $baseline = @(Get-ChildItem -LiteralPath $extracted -Recurse -File -Filter 'cpuminer-sse2.exe')
                    if ($baseline.Count -ne 1) { throw 'The verified ZIP did not contain a unique x64 SSE2 executable.' }
                    $MinerPath = $baseline[0].FullName
                } elseif (-not (Find-CompatibleMiner $MinerPath)) {
                    throw 'The selected executable failed the SHA-256d check.'
                }

                Write-Host 'Installing cpuminer-opt and its companion DLLs into bin\cpuminer-opt...'
                $stagedMiner = Join-Path $stage 'cpuminer-opt.exe'
                Copy-Item -LiteralPath $MinerPath -Destination $stagedMiner
                Get-ChildItem -LiteralPath (Split-Path -LiteralPath $MinerPath) -File -Filter '*.dll' |
                    Copy-Item -Destination $stage
                if (-not (Find-CompatibleMiner $stagedMiner)) {
                    throw 'The copied executable failed the SHA-256d check. Check its CPU requirements and runtime DLLs.'
                }
                if (Test-Path -LiteralPath $target) { [IO.Directory]::Move($target, $backup) }
                try {
                    [IO.Directory]::Move($stage, $target)
                    $installed = $true
                } catch {
                    if (Test-Path -LiteralPath $backup) { [IO.Directory]::Move($backup, $target) }
                    throw
                }
            } catch {
                throw "$($_.Exception.Message) $fallback"
            } finally {
                if ((Test-Path -LiteralPath $work) -and
                    ($installed -or -not (Test-Path -LiteralPath $backup))) {
                    Remove-Item -LiteralPath $work -Recurse -Force
                }
            }
        }
    }
    Write-Host 'Verified cpuminer-opt SHA-256d support.'

    if (-not (Test-Path -LiteralPath 'config.yaml')) {
        if (-not $PayoutAddress) { $PayoutAddress = Read-Host 'Public mainnet Bitcoin receiving address' }
        if ($PayoutAddress -notmatch '^[a-zA-Z0-9]+$') { throw 'Enter a public mainnet Bitcoin receiving address.' }
        $stream = [IO.File]::Open((Join-Path $PSScriptRoot 'config.yaml'), [IO.FileMode]::CreateNew)
        try {
            $bytes = [Text.Encoding]::UTF8.GetBytes("payout_address: '$PayoutAddress'`n")
            $stream.Write($bytes, 0, $bytes.Length)
        } finally {
            $stream.Dispose()
        }
        & $agent --configured-miner | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'Fix config.yaml and rerun setup.' }
        Write-Host 'Created config.yaml with localhost API and one mining thread.'
    } else {
        Write-Host 'Using existing config.yaml.'
    }

    Write-Host 'Windows requires a trusted CPU temperature helper in config.yaml (sensor_command).'
    Write-Host 'The agent and miner shut down when a CPU reading reaches the configured limit (at most 75 C).'
    if (-not (Test-Path -LiteralPath '.\mine.ps1' -PathType Leaf)) {
        throw 'Missing mine.ps1. Restore the launcher from the repository.'
    }
    Write-Host @'
Quick start
    .\mine.ps1 check
    .\mine.ps1 start
    .\mine.ps1 start --threads 4
    .\mine.ps1 start --threads 4 --lan
    .\mine.ps1 status
    .\mine.ps1 stop
    .\mine.ps1 help
'@
    if (-not $NoStart) {
        Write-Host 'Checking configuration and CPU temperature before mining...'
        & .\mine.ps1 start
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
} finally {
    Pop-Location
}
