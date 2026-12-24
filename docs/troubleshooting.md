# Troubleshooting

[Installation](installation.md) · [Configuration](configuration.md) · [Hardware monitoring](hardware-monitoring.md) · [API](api.md)

Use `./mine` on macOS/Linux or `.\mine.ps1` on Windows. Run `./mine check` before starting. For an active agent use `./mine status` instead, since the running API already occupies its port.

## Setup or validation fails

- **Launcher missing or permission denied.** Run setup from the repository root. On macOS or Linux use `chmod +x setup.sh mine` if executable permissions were lost. On Windows run the PowerShell script in a session that permits trusted local scripts.
- **Go build fails.** Check `go version` and use Go 1.24 or newer. The first build needs access to the pinned modules unless they are already cached.
- **Miner missing or incompatible.** Check `mining_executable` and run the selected executable with `--version`. Use a trusted cpuminer-opt build for your architecture, with its required libraries. See [miner selection](installation.md#miner-selection-and-verification).
- **Address rejected.** Use a public on-chain Bitcoin mainnet receiving address. Remove spaces and any URI prefix. If an incorrect address was saved during setup, correct `payout_address` in `config.yaml` and run `check`.
- **Port unavailable.** An existing agent may already own it. Run `status`, check the configured bind address, or try `./mine check --port 4029 --local`. Use the same overrides on `start` if the check succeeds.
- **Agent already running.** Use `./mine stop` and wait for cleanup. A leftover lock file alone does not indicate a running process. Avoid deleting the lock or session files while the agent is active.

## Temperature and power

- **AppleSMC access denied (0xe00002e2).** Open a regular macOS Terminal session and run `./mine check` as your user. Restricted runners can block access. Check the sensor source displayed by the command.
- **CPU temperature unavailable.** Check the sensor provider and its permissions. Windows needs a helper. On Linux, check whether the kernel exposes a supported CPU sensor. See [sensor helpers](hardware-monitoring.md#sensor-helpers). A missing temperature prevents startup.
- **Mining paused.** A lost reading stops the child while the agent polls for a valid temperature. Check the sensor and the `thermalStatus` field. A valid reading below the limit can restart the child.
- **Thermal shutdown locked.** Stop and investigate the cause. After cooling, use `./mine reset-thermal` followed by `./mine check`. Start a new session manually. See [shutdown and recovery](hardware-monitoring.md#shutdown-and-recovery).
- **Power or utilization shows N/A.** CPU utilization requires two samples. Package power and whole-device power depend on available hardware and helper output. Missing power alone does not block mining.

## Pool and dashboard

- **Pool still connecting.** Check the configured hostname, DNS, outbound TCP access to the pool port, and the payout address. The default port is 3333. Check that the pool accepts the [username format](configuration.md#pools-and-workers).
- **No accepted shares.** Check that the pool is connected and a hashrate appears. Share frequency depends on difficulty and hashrate. CPU mining may take a long time to submit even one share. On [Solo CKPool](https://solo.ckpool.org/) a share is feedback, not a payout.
- **Hashrate is N/A.** Wait for a connection and either a total or samples from every mining thread. Current rates expire after 45 seconds without a sample.
- **API unreachable.** Check the bind address and port with `status`. For another device, use the miner's actual LAN IP. Check the host firewall and guest-network isolation. See [LAN access](api.md#lan-access).
- **No discovered devices.** Confirm LAN binding, discovery enabled, and mDNS on the same network. `devices` excludes the current installation. Add a compatible device by IP if multicast is blocked.

## Logs and shutdown

Logs are JSON lines in `mining-agent.log` beside the selected YAML. Each file rotates at 2 MiB, with up to three older files. Use `--verbose` for raw child output and periodic status in the foreground. `--headless` emits JSON to stderr. Background mode uses persistent logs.

```sh
tail -n 30 mining-agent.log
```

```powershell
Get-Content .\mining-agent.log -Tail 30
```

Unexpected miner exits after startup trigger retries with delays from one second up to one minute. Normal shutdown signals the Unix process group or uses a Windows console break where available. The supervisor force-stops unresponsive children. Thermal shutdown skips the grace period.

Before sharing logs, remove addresses, usernames, hostnames, device IDs, IP addresses, paths, session tokens, and any private configuration. See [Contributing](../CONTRIBUTING.md) for bug reports or the [security policy](../SECURITY.md) for vulnerabilities.
