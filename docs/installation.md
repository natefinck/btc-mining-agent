# Installation

[Quick Start](../README.md#quick-start) · [Configuration](configuration.md) · [Hardware monitoring](hardware-monitoring.md) · [Troubleshooting](troubleshooting.md)

## Before you begin

Use [Git](https://git-scm.com/downloads), [Go 1.24 or later](https://go.dev/dl/), and a public Bitcoin mainnet receiving address. In a wallet you control, select **Receive**, choose Bitcoin on-chain, and copy the address. Check that the pool accepts its format. Keep private keys and recovery phrases in your wallet.

```sh
git clone https://github.com/natefinck/btc-mining-agent.git
cd btc-mining-agent
go version
```

These commands also work in PowerShell. Run the scripts from the repository root. Setup builds the agent with `CGO_ENABLED=0` and prepares the launchers. Binaries live under the Git-ignored `bin/` directory. A separate cpuminer-opt executable may still require runtime libraries.

**Choose whether to start.** Plain `./setup.sh` and `.\setup.ps1` try to start the agent when setup finishes. Use `--no-start` or `-NoStart` to prepare the files first. On macOS, `--no-start` also runs a preflight. A failed preflight leaves the installation in place. On every platform, run `check` before starting.

The first run prompts for the payout address and writes `config.yaml`. Existing settings take precedence. To supply the address noninteractively, use `--address`, `-PayoutAddress`, or `MINING_PAYOUT_ADDRESS` when creating the file. To change an existing address, edit the file or use `start --address ADDRESS --save` with your address.

## Miner selection and verification

An explicit `mining_executable` in the existing YAML takes precedence. Clear that setting if you want setup to select a replacement. Otherwise, setup checks the local binary, then `cpuminer-opt` or `cpuminer` on PATH. The scripts can also install a trusted executable supplied with `--miner`, `-MinerPath`, or `MINING_EXECUTABLE`. Use a dedicated miner directory on Windows because setup copies adjacent DLLs.

The agent probes `--version` and `--algo=sha256d --help` to check the identity and algorithm. These probes execute the supplied program. Only use trusted files. Compatible existing binaries can have different versions. Automatic downloads and source builds use the following pins.

| Item | Pinned value |
| --- | --- |
| Upstream | [JayDDee/cpuminer-opt v26.1](https://github.com/JayDDee/cpuminer-opt/releases/tag/v26.1) |
| Source commit | [`b34565bfaca5da9ed894a326e3ba0dfe459550a4`](https://github.com/JayDDee/cpuminer-opt/commit/b34565bfaca5da9ed894a326e3ba0dfe459550a4) |
| Windows x64 archive | [`cpuminer-opt-26.1-windows.zip`](https://github.com/JayDDee/cpuminer-opt/releases/expanded_assets/v26.1) |
| ZIP SHA-256 | `caf59deb12831e40475c5245a76bf42f9ba2ff620065be5386b80ec55c998e9c` |

## macOS

The v26.1 release has no macOS binary. When a compatible miner is missing, setup checks build dependencies, clones the tag, verifies the commit, and runs the upstream build. It detects Rosetta and relaunches natively on Apple Silicon. Use a regular Terminal session for AppleSMC access.

Install [Homebrew](https://brew.sh/) and the Apple Command Line Tools. If you need the latter, run `xcode-select --install` and finish the installation before continuing. The macOS SDK provides libcurl and zlib.

**Apple Silicon** uses Clang and Clang++.

```sh
brew install autoconf automake pkgconf gmp jansson
./setup.sh --no-start
./mine check
```

**Intel** uses GNU GCC and G++. Setup looks for versioned Homebrew compilers. For another GNU installation, set `CC` and `CXX` to the matching executables.

```sh
brew install autoconf automake pkgconf gmp jansson gcc
./setup.sh --no-start
./mine check
```

A trusted existing binary can be installed with `./setup.sh --miner /path/to/cpuminer --no-start`. See the [upstream build guide](https://github.com/JayDDee/cpuminer-opt/wiki/Compiling-from-source) and [CPU requirements](https://github.com/JayDDee/cpuminer-opt/wiki/Requirements).

## Windows

**x64** setup downloads the pinned ZIP when needed, verifies the digest before extraction, and installs the baseline SSE2 build with its DLLs under `bin\cpuminer-opt\`. The agent requires a [temperature helper](hardware-monitoring.md#sensor-helpers) on Windows.

```powershell
.\setup.ps1 -NoStart
notepad config.yaml
```

Set `sensor_command`, save the file, then run `.\mine.ps1 check`. To explicitly request the pinned archive, use `.\setup.ps1 -ReleaseTag v26.1 -ReleaseAsset cpuminer-opt-26.1-windows.zip -NoStart`.

For a manual download, compare the digest with the table above before extracting. Keep the DLLs next to the executable. Choose a variant supported by your CPU.

```powershell
Get-FileHash -Algorithm SHA256 .\cpuminer-opt-26.1-windows.zip
.\setup.ps1 -MinerPath 'C:\path\to\cpuminer-sse2.exe' -NoStart
```

**ARM64** has no native ZIP in this release. Provide a reviewed compatible build using `-MinerPath`. Upstream describes its Windows ARM64 build as experimental. [Windows build notes](https://github.com/JayDDee/cpuminer-opt/wiki/Compiling-from-source)

## Linux

The setup script recognizes x86-64 and AArch64. It does not fetch miner source automatically on Linux. Use a compatible binary with `--miner`, or build from a local checkout with `--miner-source`. You need a C/C++ compiler, Make, Autoconf, Automake, and development files for libcurl, zlib, Jansson, and GMP.

For Debian or Ubuntu, install the packages and clone the pinned source. Use a fresh checkout outside the agent directory.

```sh
sudo apt-get update
sudo apt-get install build-essential autoconf automake libcurl4-openssl-dev libjansson-dev libgmp-dev zlib1g-dev
git clone --depth 1 --branch v26.1 https://github.com/JayDDee/cpuminer-opt.git ../cpuminer-opt
git -C ../cpuminer-opt rev-parse HEAD
```

Compare the commit with the pin above. The local-source option trusts your checkout. Build and validate as your regular user.

```sh
./setup.sh --miner-source ../cpuminer-opt --no-start
./mine check
```

If Linux cannot read a CPU sensor, configure a [helper](hardware-monitoring.md#sensor-helpers). Use `./mine start` after validation.

## Manual agent build

Copy [config.example.yaml](../config.example.yaml) to `config.yaml` on a new installation and set your payout address. Put cpuminer-opt at `bin/cpuminer-opt` or `bin\cpuminer-opt\cpuminer-opt.exe` with its DLLs, or set `mining_executable` explicitly.

```sh
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/mining-agent ./cmd/mining-agent
./mine check
```

```powershell
New-Item -ItemType Directory -Path bin -Force
$env:CGO_ENABLED = '0'
go build -trimpath -o bin/mining-agent.exe ./cmd/mining-agent
.\mine.ps1 check
```

For cross-compilation, set `GOOS` and `GOARCH` for the target. Use the `.exe` suffix on Windows. A successful build does not verify the target machine's sensors or miner.

## Licenses and dependencies

The agent is [MIT licensed](../LICENSE). It uses [btcutil](https://github.com/btcsuite/btcd/tree/master/btcutil) for address validation, [purego](https://github.com/ebitengine/purego) for macOS calls, [zeroconf](https://github.com/grandcat/zeroconf) for mDNS, Go's `x/sys` and `x/term` packages for OS and terminal integration, and `yaml.v3` for configuration. [go.mod](../go.mod) lists direct and indirect versions. [go.sum](../go.sum) records module checksums.

cpuminer-opt is a separate process. Its [source notice](https://github.com/JayDDee/cpuminer-opt/blob/v26.1/cpu-miner.c) permits GPL version 2 or later. If you redistribute its binary, retain copyright and license notices, include the applicable GPL text, and meet the corresponding-source requirements for the exact build, including modifications and build scripts. For GPLv2, review section 3 before choosing how to provide the source. Check the licenses of bundled DLLs and other components separately. [Upstream COPYING](https://github.com/JayDDee/cpuminer-opt/blob/master/COPYING) · [GPL-2.0-or-later](https://spdx.org/licenses/GPL-2.0-or-later.html)
