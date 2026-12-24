# Bitcoin Mining Agent

[![MIT license](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE) [![Go 1.24+](https://img.shields.io/badge/Go-1.24%2B-00ADD8.svg)](go.mod) [![macOS, Linux and Windows](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-586069.svg)](#supported-platforms)

**Turn your computer into a Bitcoin miner.**

Bitcoin Mining Agent is a lightweight, open-source agent for experimenting with CPU mining on computers you already own. Choose a pool, set a thread count, and watch hashrate and temperature in the terminal.

It supervises [JayDDee's cpuminer-opt](https://github.com/JayDDee/cpuminer-opt), monitors hardware, and serves read-only AxeOS-style telemetry. Each miner connects directly to its pool. A dashboard is optional.

<!-- Add the real, redacted terminal dashboard at docs/images/terminal-dashboard.png. See docs/images/README.md for the Markdown reference. -->

## Features

- **Start small.** Setup checks for a compatible miner, prompts for a public Bitcoin address, and defaults to one CPU thread.
- **See what's happening.** The live dashboard shows hashrate, shares, pool connection, uptime, CPU load, and temperature.
- **Control the workload.** Choose threads, a pool, a worker name, and a temperature limit. Save changes only when you want them.
- **Monitor hardware.** Automatic CPU detection, native temperature readings on supported Macs and Linux systems, and a manual sensor option.
- **Stop at the limit.** A thermal shutdown stops the miner and agent and requires a manual reset.
- **Connect a home dashboard.** Opt into LAN telemetry and automatic discovery via mDNS.

## Quick Start

Install [Git](https://git-scm.com/downloads) and [Go 1.24 or newer](https://go.dev/dl/). In your Bitcoin wallet, choose **Receive** and copy a public Bitcoin mainnet address you control. Use an on-chain address, typically starting with `bc1`, `1`, or `3`. **The agent never needs a seed phrase or private key.**
If you don't have a bitcoin wallet, download [Strike](https://strike.me/) on your phone for quick setup.

Setup builds the agent, checks cpuminer-opt for SHA-256d support, and prompts for your address when creating `config.yaml`. The examples prepare the installation without mining. Run `check` to validate the miner, sensor, and API port before starting.

### macOS

Install [Homebrew](https://brew.sh/) and the Apple Command Line Tools. If needed, run `xcode-select --install` and finish the installer first. Setup can fetch and compile the pinned miner automatically.

```sh
git clone https://github.com/natefinck/btc-mining-agent.git
cd btc-mining-agent
```

Install the build dependencies for **one** architecture. Apple Silicon uses Apple Clang. Intel uses GNU GCC.

```sh
# Apple Silicon
brew install autoconf automake pkgconf gmp jansson
```

```sh
# Intel
brew install autoconf automake pkgconf gmp jansson gcc
```

```sh
./setup.sh --no-start
./mine check
```

### Windows PowerShell

On x64, setup downloads and verifies the official Windows ZIP if needed. Windows requires a [CPU temperature helper](docs/hardware-monitoring.md#sensor-helpers). ARM64 also needs a [compatible miner](docs/installation.md#windows).

```powershell
git clone https://github.com/natefinck/btc-mining-agent.git
cd btc-mining-agent
.\setup.ps1 -NoStart
notepad config.yaml
```

Set `sensor_command` in the file, save it, then run `.\mine.ps1 check`.

### Linux

Linux needs a compatible miner or a local source checkout. This Debian/Ubuntu example builds the pinned release. Other distributions need the [equivalent development packages](docs/installation.md#linux).

```sh
git clone https://github.com/natefinck/btc-mining-agent.git
cd btc-mining-agent
sudo apt-get update
sudo apt-get install build-essential autoconf automake libcurl4-openssl-dev libjansson-dev libgmp-dev zlib1g-dev
git clone --depth 1 --branch v26.1 https://github.com/JayDDee/cpuminer-opt.git ../cpuminer-opt
./setup.sh --miner-source ../cpuminer-opt --no-start
./mine check
```

If Linux cannot read CPU temperature, configure a [sensor helper](docs/hardware-monitoring.md#sensor-helpers).

### Start and stop

After a successful check, run **`./mine start`** on macOS or Linux, or **`.\mine.ps1 start`** on Windows. Press **Ctrl+C** to stop. For a background session, add `--background` and use `./mine stop` or `.\mine.ps1 stop`.

[Installation details, checksums, and manual builds](docs/installation.md)

## CLI Commands

Use `./mine` on macOS/Linux or `.\mine.ps1` on Windows. Both launchers work from any directory. Relative configuration paths start at the repository root.

| Command | What it does |
| --- | --- |
| `start` | Start in the foreground. Add `--background` to detach. |
| `stop` | Stop the running agent and miner. |
| `restart` | Stop and start using saved settings. Add `--background` again to detach. |
| `status` | Show live mining and hardware statistics. |
| `check` | Validate settings, executable, CPU sensor, and API port without mining. |
| `config` | Show running settings or saved settings with defaults. |
| `devices` | Look for other agents advertising on the LAN. |
| `reset-thermal` | Clear a thermal shutdown after a cool reading. |
| `version` | Print the agent version. |
| `help` | Show commands and examples. Running the launcher alone also shows help. |

Choose one example per session. Use a second terminal for `status` or `stop` during foreground mining.

| Goal | Example |
| --- | --- |
| Start with saved settings | `./mine start` |
| Use two threads and name the worker | `./mine start --threads 2 --worker desk` |
| Enable LAN monitoring in the background | `./mine start --lan --background` |
| Select a pool endpoint and see raw logs | `./mine start --pool stratum+tcp://stratum.ckpool.org:3333 --verbose` |
| Check the running miner | `./mine status` |
| Restart in the background on localhost | `./mine restart --background --local` |
| Stop mining | `./mine stop` |
| Show help | `./mine help` |

Overrides last for one session. Add `--save` to `start` or `restart` to persist YAML changes. Preview with `./mine config --threads 2` or validate with `./mine check --threads 2`.

[Full flag reference](docs/configuration.md#command-line-options) covers `--address`, `--temp-limit`, `--port`, `--bind`, `--no-discovery`, `--headless`, `--config`, and the options above.

## Configuration

For a minimal `config.yaml`, replace the placeholder with your own receiving address. The remaining settings have defaults.

```yaml
payout_address: "YOUR_PUBLIC_BITCOIN_ADDRESS"
```

The defaults are one mining thread, a 75 °C shutdown limit, Solo CKPool, and a local API at `127.0.0.1:4028`. A blank worker name generates a unique suffix. See the [complete example](config.example.yaml) and [configuration guide](docs/configuration.md).

## Supported Platforms

| Platform | Miner setup | Verification |
| --- | --- | --- |
| macOS, Apple Silicon | Automatic source build with Clang | M1 Pro on macOS 13.3.1 verified with an existing miner and native temperature readings |
| macOS, Intel | Automatic source build with GNU GCC | Agent cross-compiled. Hardware testing needed. |
| Linux, x86-64 and ARM64 | Local binary or source checkout | Agent cross-compiled. Hardware testing needed. |
| Windows, x64 | Verified ZIP and a manual sensor helper | Archive and setup fixtures checked. Native testing needed. |
| Windows, ARM64 | Manual miner and sensor helper | Experimental. Agent cross-compiled. |

[Hardware compatibility and reporting](docs/hardware-monitoring.md#hardware-compatibility)

## Hardware Monitoring and Safety

Mining increases CPU load, heat, electricity consumption, and potentially hardware wear. Start with **one or two threads** and increase gradually while watching temperatures. Software monitoring cannot guarantee hardware safety.

A valid CPU temperature is required to start. At **75 °C** or a lower configured limit, the agent stops mining, records the shutdown, and exits. Cooling alone cannot restart it. After cooling, run `./mine reset-thermal`, then `./mine check` and `./mine start`.

A missing reading pauses mining until a valid reading returns. A poll that exceeds three seconds stops the agent. [Sensors and shutdown behavior](docs/hardware-monitoring.md)

## Dashboard Integration

Monitor ordinary computers alongside dedicated Bitaxe miners. Each miner connects to its own pool independently. The dashboard reads statistics without controlling mining.

```mermaid
flowchart LR
    A["Computer A · Bitcoin Mining Agent"] -->|Stratum| P["Mining pool A"]
    B["Computer B · Bitcoin Mining Agent"] -->|Stratum| Q["Mining pool B"]
    C["Bitaxe · ASIC"] -->|Stratum| P
    D["Bitaxe · ASIC"] -->|Stratum| Q
    A -->|Telemetry| M["Home monitoring dashboard"]
    B -->|Telemetry| M
    C -->|Telemetry| M
    D -->|Telemetry| M
```

With the default local binding, retrieve statistics on the miner itself.

```sh
curl http://127.0.0.1:4028/api/system/info
```

Use `--lan` or `--bind` on a trusted network. With LAN access and discovery enabled, the agent advertises its persistent device ID via mDNS. Dashboards must support the read-only AxeOS telemetry subset. ASIC-specific sensors and controls are unavailable.

**Keep the plain HTTP API off the public internet.** It exposes the pool username, including the public receiving address. [API reference](docs/api.md) · [Architecture](docs/architecture.md) · [Troubleshooting](docs/troubleshooting.md)

## Frequently Asked Questions

**Can I profitably mine Bitcoin with my CPU?** Usually no. Electricity costs can exceed earnings, and the chance of finding a block with a CPU is extremely small. Treat it as a learning experiment. [Solo CKPool guidance](https://solo.ckpool.org/)

**Do I need a Bitcoin node?** No. The configured Stratum service supplies mining work.

**Do I need a dedicated mining device?** No. A supported computer with a working CPU temperature sensor is enough.

**Why haven't I received any accepted shares?** Check the pool connection. At CPU speeds, finding a share at the pool's difficulty can take a long time. A share is not a block. [How mining shares work](https://developer.bitcoin.org/devguide/mining.html)

**Can I run multiple computers with the same Bitcoin address?** Yes. Use separate installations and distinct worker names or let the agent generate them.

**Can I use a different mining pool?** Yes. Use `--pool` with a compatible Stratum V1 endpoint that accepts the agent's address-based username.

**Does mining continue if my dashboard goes offline?** Yes. The miner talks directly to the pool.

**Can I monitor this alongside my Bitaxe?** Yes, if your dashboard supports the telemetry fields the agent provides.

**What happens if my computer gets too hot?** At the cutoff, the agent stops the miner and exits. You must cool the machine and explicitly reset the shutdown.

**Does the agent need access to my wallet?** No. Supply only a public receiving address.

## Contributing

Hardware reports, sensor support, performance improvements, platform testing, documentation, and dashboard integrations are welcome. Start with the [contribution guide](CONTRIBUTING.md). Follow the [security policy](SECURITY.md) for sensitive reports.

## License and Credits

The agent is [MIT licensed](LICENSE). [cpuminer-opt](https://github.com/JayDDee/cpuminer-opt) is a separate GPL-2.0-or-later executable. See the [dependency and redistribution notes](docs/installation.md#licenses-and-dependencies).

The agent sends your configured payout address to the pool and takes no developer fee. [cpuminer-opt v26.1](https://github.com/JayDDee/cpuminer-opt/blob/v26.1/README.md) also reports no fees. [Solo CKPool](https://solo.ckpool.org/) lists a **2%** service fee on mining rewards. Other pools set their own terms.

This independent project has no official affiliation with Bitcoin Core, Bitaxe, AxeOS, or CKPool.
