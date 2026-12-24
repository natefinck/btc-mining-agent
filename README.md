# mining-agent

A lightweight Go agent that supervises cpuminer-opt and exposes a read-only AxeOS telemetry endpoint. The miner connects directly to its Stratum pool and keeps running without a dashboard. The interactive terminal refreshes every five seconds. The agent defaults to one mining thread and a localhost-only API.

## Start the app

After [setup](#installation), use the launcher in the repository root. Both launchers work from any directory if you give the path to the launcher. Relative `--config` paths resolve from the repository root. Run `./mine` or `.\mine.ps1` without arguments for help.

**macOS** — Use Terminal as your regular user. Setup detects Apple Silicon or Intel and enables CPU monitoring automatically.

```sh
./setup.sh --no-start
./mine check
./mine start
```

**Linux** — Install a compatible miner first or pass its path to setup. Use `sensor_command` if the built-in Linux monitor cannot read CPU temperature.

```sh
./setup.sh --miner /absolute/path/to/cpuminer --no-start
./mine check
./mine start --threads 2 --local
```

**Windows PowerShell** — After setup, set `sensor_command` in `config.yaml` to a trusted CPU temperature helper before starting.

```powershell
.\setup.ps1 -NoStart
.\mine.ps1 check
.\mine.ps1 start --background
.\mine.ps1 status
.\mine.ps1 stop
```

Setup prompts for your public Bitcoin receiving address when creating `config.yaml`. Without `--no-start` or `-NoStart`, setup also tries to start mining. The agent validates the configuration, miner, CPU temperature and API port first.

## Commands

Foreground mode shows a live dashboard with temperature, utilization, pool connection, shares, uptime and hashrate in MH/s, GH/s or TH/s. Press **Ctrl+C** to stop. For a detached session, use `--background`. It prints the startup summary after the miner launches and writes rotating logs to `mining-agent.log` beside the configuration.

```sh
./mine check
./mine start --threads 4 --background
./mine status
./mine config
./mine restart --background --local
./mine stop
./mine devices
./mine version
./mine help
```

Use `.\mine.ps1` in place of `./mine` on Windows. `restart` uses the saved YAML and defaults to foreground mode. Pass `--background` again to detach. `status` shows the current session even when the API port or bind address was overridden. `config` shows the running settings or, when stopped, the saved settings with defaults. `devices` searches for other agents advertising on the LAN for three seconds.

One agent can run per installation. The agent holds an OS file lock and authenticates local commands on a separate loopback connection. `stop` asks that agent to shut down its miner and waits for cleanup. The public telemetry API stays read-only.

### Session overrides

`start` and `restart` accept the following options. `check` and `config` accept the YAML overrides for previewing settings without mining or saving.

| Option | Effect |
| --- | --- |
| `--threads N` | Use 1 to the number of logical CPUs. |
| `--temp-limit C` | Set a shutdown limit from 20 to 75 °C. |
| `--pool URL` | Use `stratum+tcp://host[:port]` and replace any saved pool port override. |
| `--address ADDRESS` | Use a public Bitcoin mainnet address with a valid checksum. |
| `--worker NAME` | Set a worker name of 1–48 letters, digits, underscores or hyphens. |
| `--port N` | Set the API port from 1 to 65535. |
| `--bind IP`, `--lan`, `--local` | Choose one. Bind to a specific IP, all IPv4 interfaces, or localhost respectively. |
| `--no-discovery` | Disable mDNS advertising. |
| `--config PATH` | Select a YAML file instead of `config.yaml`. |
| `--verbose`, `--headless`, `--background` | Show raw miner output, emit JSON logs, or detach with persistent logs. |
| `--save` | Write supplied YAML overrides to the selected file, preserving comments where possible. |

Overrides last for one session unless you pass `--save`. Runtime flags such as `--background` are never saved. For example, `./mine config --threads 2 --local` previews those settings and `./mine start --threads 2 --local --save` saves them and starts mining. The default API listens on `127.0.0.1:4028`. Choose `--lan` only on a trusted network.

### Thermal shutdown

At the configured limit, the agent force-stops the miner, records the shutdown in `.mining-agent-thermal` and exits. The latch applies to the installation even if you choose another configuration. Cooling alone cannot restart mining. After cooling, explicitly clear the latch and then start a new session.

```sh
./mine reset-thermal
./mine check
./mine start
```

Reset requires a valid reading below both the recorded and current limits. It never starts mining. On Windows use `.\mine.ps1 reset-thermal`.

## Installation

Install [Go 1.24 or later](https://go.dev/dl/) and have a public mainnet Bitcoin receiving address ready. Setup checks for a compatible cpuminer-opt in the project's `bin/` directory and on PATH. It installs the selected executable under `bin/`, which Git ignores. An explicit `mining_executable` in an existing `config.yaml` takes precedence. Clear that setting to let setup install a replacement.

| Platform | Automatic installation when a compatible miner is absent |
| --- | --- |
| macOS Apple Silicon and Intel | Builds the official v26.1 source from commit `b34565bfaca5da9ed894a326e3ba0dfe459550a4`. |
| Windows x64 | Downloads the official v26.1 ZIP, verifies its pinned SHA-256 digest, and installs the baseline SSE2 executable with its DLLs. |
| Windows ARM64 and Linux | Supply a compatible binary or follow the manual build instructions below. |

See the [v26.1 release and published checksums](https://github.com/JayDDee/cpuminer-opt/releases/expanded_assets/v26.1) and the [upstream build instructions](https://github.com/JayDDee/cpuminer-opt/wiki/Compiling-from-source).

### macOS and Linux

On macOS, install the build dependencies if setup needs to compile the miner. Run `xcode-select --install` if you do not already have the Apple command-line tools. The build uses the macOS SDK's libcurl and zlib.

```sh
brew install autoconf automake pkgconf gmp jansson
# On Intel Macs, also install GNU GCC.
brew install gcc
```

Setup uses Clang on Apple Silicon and Homebrew GNU GCC on Intel. If GNU GCC is installed elsewhere, set `CC` and `CXX` to the matching compiler executables before running setup.

On macOS, setup uses the built-in AppleSMC reader on Apple Silicon and Intel Macs. It runs as your regular user and reads a CPU die or package temperature before enabling mining. Linux uses its built-in CPU sensors where available.

```sh
./setup.sh --no-start
```

This prepares the installation without mining. On macOS, setup also runs the preflight and prints the CPU sensor key and temperature. If validation fails, setup keeps the installation and prints the error. Run `./mine check` again before using the [start command](#start-the-app).

For a manual installation, point setup at a trusted binary with `./setup.sh --miner /absolute/path/to/cpuminer --no-start`. To build from a reviewed local checkout, use the pinned release and install the development packages first. On Linux, the build needs a C and C++ compiler, Make, Autoconf, Automake, and the libcurl, zlib, Jansson and GMP headers and libraries.

```sh
git clone --branch v26.1 --depth 1 https://github.com/JayDDee/cpuminer-opt.git ../cpuminer-opt
git -C ../cpuminer-opt rev-parse HEAD
# Compare the output with the pinned commit above.
./setup.sh --miner-source ../cpuminer-opt --no-start
```

### Windows PowerShell

```powershell
.\setup.ps1 -NoStart
```

Set `sensor_command` in `config.yaml` to a Windows CPU temperature helper, then use the [start command](#start-the-app).

For a manual x64 installation, download the ZIP from the [v26.1 release](https://github.com/JayDDee/cpuminer-opt/releases/tag/v26.1). Before extracting it, compare the hash below with the [published digest](https://github.com/JayDDee/cpuminer-opt/releases/expanded_assets/v26.1). Keep the release DLLs next to the executable. You can select a faster CPU variant by supplying its path after checking the [upstream CPU requirements](https://github.com/JayDDee/cpuminer-opt/wiki/Requirements).

```powershell
Get-FileHash -Algorithm SHA256 .\cpuminer-opt-26.1-windows.zip
.\setup.ps1 -MinerPath 'C:\Miners\cpuminer-opt\cpuminer-sse2.exe' -NoStart
```

For Windows ARM64, follow the [upstream Windows build instructions](https://github.com/JayDDee/cpuminer-opt/wiki/Compiling-from-source) with the v26.1 source, then pass the compatible executable to `-MinerPath`. The upstream native ARM64 build is best effort.

### Build the agent manually

Copy [config.example.yaml](config.example.yaml) to `config.yaml` and set the payout address. Place a compatible miner at `bin/cpuminer-opt` on macOS or Linux, or at `bin\cpuminer-opt\cpuminer-opt.exe` on Windows with its DLLs. You can also set `mining_executable` to its path.

```sh
CGO_ENABLED=0 go build -trimpath -o bin/mining-agent ./cmd/mining-agent
./mine check
./mine start
```

Set `GOOS` and `GOARCH` to cross-compile. Use an `.exe` output name for Windows. On PowerShell, set `$env:CGO_ENABLED = '0'` before building. The target computer can run the resulting executable without a Go installation. Existing direct invocations such as `./bin/mining-agent --config config.yaml --headless` and `./bin/mining-agent --check` still work.

## Configuration

Setup creates the file with your public address. The miner path and other settings have defaults. A complete reference is available in [config.example.yaml](config.example.yaml).

```yaml
payout_address: "YOUR_PUBLIC_MAINNET_BITCOIN_ADDRESS"
worker_name: ""
pool:
  url: stratum+tcp://solo.ckpool.org:3333
  port: 0
mining_executable: "/path/to/cpuminer"
cpu_threads: 1
mining_args:
  - "--cpu-priority=0"
temperature_limit_c: 75
api:
  bind: "127.0.0.1"
  port: 4028
discovery:
  enabled: true
sensor_command: []
```

- A blank `worker_name` generates a pool-safe suffix from the hostname and a persistent random ID. The pool username is `<payout_address>.<worker_name>` and the password is `x`. The ID is in `.mining-agent-id` beside your configuration. Preserve it when moving the same installation and generate a separate one for each miner. The configured default is `solo.ckpool.org:3333`. Solo CKPool also documents a geographically routed endpoint, `stratum.ckpool.org:3333`. [Solo CKPool configuration](https://solo.ckpool.org/)
- A nonzero `pool.port` overrides the URL's port. Pool URLs use `stratum+tcp://host[:port]`. Use bracket notation for IPv6 pool addresses.
- A blank `mining_executable` checks `bin/` beside the configuration, then the installation’s `bin/` and PATH. A bare executable name is looked up on PATH. Relative paths containing directories are relative to the YAML file. Use an absolute path when running as a service.
- Pass each additional argument as a YAML list entry. Supported tuning options are `--cpu-affinity`, `--cpu-priority`, `--retry-pause`, `--retries`, `--timeout`, `--scantime`, `--no-redirect`, `--no-extranonce`, `--debug`, and `--protocol-dump`. Prefer `--option=value` for options with values. The agent owns the algorithm, connection, process lifecycle, and output format. [cpuminer-opt CLI options](https://github.com/JayDDee/cpuminer-opt/wiki/CLI-and-config-options)
- The agent polls the CPU temperature every two seconds. A reading at or above the cutoff triggers a [latched shutdown](#thermal-shutdown). Set `temperature_limit_c` between 20 and 75 for a lower shutdown limit. Legacy settings of `0` or above 75 use the 75 °C ceiling.
- macOS reads the AppleSMC CPU-die maximum (`TCMz`) on Apple Silicon. On Intel, it uses the hottest supported die, package or CPU core reading. The reader is built into the agent, automatically selects the CPU architecture, and polls the controller directly. It discards failed reads and values outside 15–125 °C. AppleSMC's key protocol is private and availability can vary by model or macOS version. [Apple IOKit interface](https://developer.apple.com/documentation/iokit/1514515-ioserviceopen) · [Apple Silicon die-sensor measurements](https://github.com/vladkens/macmon/issues/12) · [OSHI SMC implementation](https://www.oshi.ooo/xref/oshi/util/platform/mac/SmcUtil.html) · [Intel SMC key reference](https://github.com/acidanthera/VirtualSMC/blob/master/Docs/SMCSensorKeys.txt)
- Windows requires a temperature helper. Use `sensor_command` on any platform to supply a CPU die or package reading from a trusted absolute executable path. The agent invokes it directly on each poll. Return one JSON object with `cpuTemperatureC`, and optionally `cpuTemperatureSampledAt` as an RFC 3339 timestamp, `cpuPackagePowerW`, or `devicePowerW`. The helper must obtain a fresh reading each time it runs. The agent discards supplied temperature timestamps more than three seconds old or in the future. If the native sensor and helper both return a valid reading, the hotter one governs shutdown.
- A missing temperature pauses mining until a valid reading returns. If a hardware poll itself exceeds its three-second deadline, the agent exits. The agent also samples host-wide CPU utilization, and Linux can report package power from readable RAPL counters.

## Dashboard and discovery

For requests from the miner itself, use `http://127.0.0.1:4028` with the default configuration. For requests from another device, `MINER_LAN_IP` means the miner computer's IP address on your local network.

1. On the miner Mac, run `ipconfig getifaddr en0`. If it returns nothing, look up the IP address for the active Wi-Fi or Ethernet connection in System Settings under Network. On Linux use `ip -4 addr` and on Windows use `ipconfig`.
2. In the miner's `config.yaml`, set `api.bind` to that address on your trusted LAN. For example, if the miner's address is `192.168.1.50`, use:

   ```yaml
   api:
     bind: "192.168.1.50"
     port: 4028
   ```

3. [Restart the agent](#start-the-app). From another device on the same LAN, open `http://192.168.1.50:4028/api/system/info` or `http://192.168.1.50:4028/api/agent/health`, using your miner's actual IP address. Both endpoints return JSON. If the host firewall blocks the request, allow TCP port 4028 from your dashboard or trusted local subnet.
4. Add an AxeOS/Bitaxe-compatible device using **the miner's address and API port**. If the dashboard supports generic read-only devices, use that mode. Dashboards that require the entire firmware schema, historical endpoints, or a specific ASIC model may require an adapter. Browser-only dashboards may need a same-origin server-side integration.
5. Discovery-capable dashboards can browse `_bitcoin-miner._tcp.local.` and read the SRV target and port. The TXT keys are `deviceId`, `hostname`, `apiPort`, and `version`. Try `dns-sd -B _bitcoin-miner._tcp local` on macOS or `avahi-browse -rt _bitcoin-miner._tcp` on Linux. Discovery requires LAN binding, enabled discovery, and multicast on the local network. Manual IP entry also works.

For a single session, use `./mine start --lan` to listen on every IPv4 interface or `./mine start --bind ::` for IPv6. Use `./mine devices` from another computer to find advertised agents.

### GET /api/system/info

The endpoint implements an AxeOS read-only telemetry subset. The types and units below follow the official schema and serializer for corresponding fields. [ESP-Miner OpenAPI](https://github.com/bitaxeorg/ESP-Miner/blob/master/main/http_server/openapi.yaml) · [System info serializer](https://github.com/bitaxeorg/ESP-Miner/blob/master/main/http_server/system_api_json.c)

| Fields | Value |
| --- | --- |
| `hostname`, `version` | Hostname and agent version strings. |
| `hashRate`, `hashRate_1m` | Number in decimal GH/s, or `null` until a rate is available. Current rate sums fresh per-thread rates. The average uses up to one aggregate sample per second from the past minute. Live rates expire after 45 seconds without a usable sample. |
| `sharesAccepted`, `sharesRejected` | Integer miner-process counters. Rejected includes stale shares reported separately by the miner. |
| `bestDiff`, `bestSessionDiff` | Integer best accepted share difficulty for this child process when reported by cpuminer-opt. Fractional precision remains in `agent.bestShareDifficulty`. |
| `cpuUsage` | Host CPU percent, omitted if unavailable. The first sample needs a second counter reading. |
| `power` | Whole-device power in watts, omitted if unavailable. |
| `uptimeSeconds` | Agent uptime in whole seconds. |
| `stratumURL`, `stratumPort`, `stratumUser`, `stratumProtocol`, `pools` | Pool host, integer port, address and worker, `SV1`, and the configured pool entry. |
| `poolConnectionInfo`, `miningPaused`, `overheat_mode` | Pool connection text, thermal pause boolean, and numeric overheat indicator. |
| `agent` | Device identity, `deviceType`, `cpuModel`, `os`, `architecture`, `cpuThreads`, `miningThreads`, nullable `cpuTemperatureC`, `cpuPackagePowerW`, and `bestShareDifficulty`, plus `workerName`, `poolURL`, `minerUptimeSeconds`, `miningStatus`, `poolStatus`, and `thermalStatus`. |

For unit conversion, divide H/s by 1,000,000,000, kH/s by 1,000,000, or MH/s by 1,000. Multiply TH/s by 1,000. For example, 25 MH/s is **0.025 GH/s**. Avoid rounding the API's value to whole GH/s in the dashboard.

The agent does not persist counters or hashrate history. At restart, the share counters reset with the miner process. CPU package power and temperature stay in the `agent` object. ASIC-specific fields such as fan RPM, ASIC chip temperature, and voltage are omitted.

### GET /api/agent/health

Returns HTTP 200 while the agent is serving, including during a pool outage or thermal pause. Use `miningStatus` for process readiness (`starting`, `running`, `retrying`, `thermal_paused`, or `stopped`). Check `poolStatus` separately (`disconnected`, `connecting`, or `connected`). Health also reports `version`, `uptimeSeconds`, `thermalStatus`, `discoveryStatus`, and `restartCount` for unexpected exits and failed launches.

## Operation and troubleshooting

- **Terminal.** Ctrl+C stops the miner and agent. `--verbose` shows raw child output with periodic status. `--headless` emits JSON events to stderr and is suitable for a service supervisor. All modes write rotating JSON logs next to the configuration. Each file rotates at 2 MiB and up to three prior files are retained. Headless verbose mode can produce substantially more output.
- **Miner fails to launch.** Run the exact executable with `--version`. Check the architecture and supported CPU instruction set, file permissions, and any required DLLs. The agent retries after an unexpected exit with delays between one second and one minute.
- **Process running, pool still connecting.** Check DNS, outbound TCP port 3333, and the public payout address. The process can run while connecting. Even after the pool is connected it may take considerable time for a CPU miner to produce an accepted share.
- **Temperature or power is N/A.** If you see `AppleSMC access denied (0xe00002e2)`, open macOS Terminal, change to the repository directory and run `./mine check` as your regular user. A restricted runner can block AppleSMC access. If the Mac lacks a supported CPU sensor, configure a trusted `sensor_command` that reads the CPU package or die. During a sensor dropout, the API reports the pause as long as the agent is running.
- **LAN API unreachable.** Verify the bind address and firewall on the miner, then check the correct port from another device. Guest network client isolation can block both HTTP and multicast discovery. Use the LAN IP manually if only multicast is blocked.
- **Shutdown.** Unix sends a signal to the child process group. Windows tracks the child in a Job Object and uses a console break where available. A timed force-stop covers unresponsive children during normal shutdown. Thermal cutoff force-stops the child immediately and exits with an error.

The read-only API uses plain HTTP and exposes the pool username, which contains the public receiving address. Keep it on a trusted local network. Avoid forwarding its port to the internet. Run the agent as a regular user and use only a trusted miner and sensor helper. Wallet keys and seed phrases are unrelated to device setup and should stay in your wallet. Stratum V1 in this MVP is plain TCP.

## Tests and licenses

Run `go test ./...` from the repo root. The tests cover CLI flags, YAML precedence and saving, instance locking, thermal shutdown and reset, hashrate conversion, and read-only API responses. The lifecycle test uses a local test process and requires loopback access. [Sample miner log](internal/mininglog/testdata/cpuminer-opt.log)

The agent is [MIT licensed](LICENSE). cpuminer-opt is distributed separately under GPL-2.0-or-later. If you redistribute cpuminer-opt binaries, preserve upstream copyright and license notices and comply with the GPL's corresponding-source provisions, including for any of your modifications. Check the licenses and distribution requirements of any bundled DLLs or other dependencies. [cpuminer-opt COPYING](https://github.com/JayDDee/cpuminer-opt/blob/master/COPYING)
