# Configuration

[Quick Start](../README.md#quick-start) · [Complete YAML example](../config.example.yaml) · [Hardware monitoring](hardware-monitoring.md)

Setup creates `config.yaml` beside the launchers. The only required YAML field is `payout_address`. The agent accepts a single YAML document and rejects unknown keys. Replace the placeholder before use.

```yaml
payout_address: "YOUR_PUBLIC_BITCOIN_ADDRESS"
cpu_threads: 1
```

Use a public mainnet Bitcoin address with a valid checksum. The agent checks Base58Check and SegWit address formats. It cannot verify ownership or whether your chosen pool accepts that address. [Bitcoin address formats](https://github.com/bitcoin/bips/blob/master/bip-0350.mediawiki)

## Command-line options

Use `./mine` or `.\mine.ps1`. The [command list](../README.md#cli-commands) covers every subcommand. All YAML overrides are available on `start`, `restart`, `check`, and `config`. Only `start` and `restart` accept the runtime options and `--save`.

| Flag | YAML field | Effect |
| --- | --- | --- |
| `--threads N` | `cpu_threads` | Whole number from 1 to the logical CPU count. |
| `--temp-limit C` | `temperature_limit_c` | 20–75 °C, including fractional values. |
| `--pool URL` | `pool.url`, `pool.port` | Set the Stratum endpoint and clear the separate port override. |
| `--address ADDRESS` | `payout_address` | Set the public mainnet receiving address. |
| `--worker NAME` | `worker_name` | Set a worker name of 1–48 characters. |
| `--port N` | `api.port` | API port from 1 to 65535. |
| `--bind IP` | `api.bind` | Bind to a specific IPv4 or IPv6 address. |
| `--lan` or `--local` | `api.bind` | Use `0.0.0.0` or `127.0.0.1` respectively. Choose only one of these or `--bind`. |
| `--no-discovery` | `discovery.enabled` | Disable mDNS advertising. |
| `--verbose` | — | Show raw miner output and periodic status in the foreground. |
| `--headless` | — | Print JSON events to stderr instead of the dashboard. |
| `--background` | — | Detach after the first child launches. Use `status` and `stop` to manage the session. |
| `--save` | Supplied overrides | Write the selected YAML fields during startup. Runtime options are never saved. |

`--config PATH` selects a YAML file for any command except `help` and `version`. Relative paths are relative to the launcher directory. Use an absolute path for a file elsewhere. For `status` and `stop`, an explicit path must match the running configuration. Without a path, these commands target the active session in the installation. `restart` loads the selected file, defaulting to `config.yaml`.

```sh
./mine config --threads 2 --local
./mine check --threads 2 --temp-limit 70
./mine start --threads 2 --worker desk --save
```

The first command previews settings. The second checks the proposed session without starting. The last saves the thread count and worker name and starts mining. The agent preserves YAML comments where practical and checks for concurrent edits before replacing the file. A plain start uses temporary overrides.

**Direct executable compatibility.** The original `./bin/mining-agent --config config.yaml --headless` invocation still works. The binary also accepts `--verbose`, `--version`, `--check`, `--check-miner PATH` for a miner probe, and `--configured-miner` to print the configured executable setting. Use `-h` or `--help` for help. The launchers show help with no arguments. The bare binary starts with the default YAML.

## Pools and workers

The default is `stratum+tcp://solo.ckpool.org:3333`. [Solo CKPool](https://solo.ckpool.org/) also documents `stratum.ckpool.org:3333` for automatic routing. Use a Stratum V1 pool that accepts the username `<payout_address>.<worker_name>` and password `x`. The agent uses plain TCP. Pool-specific login schemes, URL credentials, and Stratum V2 are outside this interface.

A nonzero `pool.port` overrides the port in `pool.url`. With `pool.port: 0`, the URL port wins, or the agent uses 3333 if none is given. Enclose IPv6 hosts in brackets. An explicit `--pool` resets `pool.port` to zero.

A blank `worker_name` generates a suffix from the hostname and a persistent random ID. Manual names accept ASCII letters, digits, underscores, and hyphens. Use distinct names for computers that share an address.

## Executable and tuning

A blank `mining_executable` searches `bin/` beside the configuration, the installation's `bin/`, then PATH. A bare executable name uses PATH. A relative path containing a directory is resolved beside the YAML file.

`mining_args` is a list of additional cpuminer-opt arguments. The agent supplies the algorithm, endpoint, credentials, thread count, hash meter, and foreground process settings. Supported extra options are listed below.

- With values, use `--cpu-affinity`, `--cpu-priority`, `--retry-pause`, `--retries`, `--timeout`, or `--scantime`. Prefer `--option=value`.
- Switches include `--no-redirect`, `--no-extranonce`, `--debug`, and `--protocol-dump`. Debug and protocol output may contain sensitive information.

```yaml
mining_args:
  - "--cpu-priority=0"
```

See [upstream CLI options](https://github.com/JayDDee/cpuminer-opt/wiki/CLI-and-config-options) for value ranges and platform details.

## Network and sensors

The default API uses `127.0.0.1:4028`. LAN access requires an explicit bind. `discovery.enabled` defaults to true, but the agent advertises only on a non-loopback bind. See [API and discovery](api.md).

`sensor_command` is an optional list containing an absolute executable path followed by arguments. It is required on Windows and wherever native CPU temperature is unavailable. See [sensor helpers](hardware-monitoring.md#sensor-helpers) for the output format.
