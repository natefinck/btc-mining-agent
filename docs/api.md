# Read-only telemetry API

[Dashboard overview](../README.md#dashboard-integration) · [Architecture](architecture.md) · [Troubleshooting](troubleshooting.md)

The agent serves a subset of AxeOS-style telemetry. A compatible dashboard can display CPU miners alongside dedicated ASICs. The API has no write methods, authentication, or TLS. It exposes the public receiving address as part of the pool username. Keep it on a trusted network and never forward it to the public internet.

## Local access

The default address is `127.0.0.1:4028`. While the agent is running, request either endpoint from the same computer.

```sh
curl http://127.0.0.1:4028/api/system/info
curl http://127.0.0.1:4028/api/agent/health
```

In Windows PowerShell, use `curl.exe` or `Invoke-RestMethod -Uri http://127.0.0.1:4028/api/system/info`. Both endpoints return JSON with `Cache-Control: no-store`. Other HTTP methods return 405 on these paths.

## LAN access

For a single session, use `./mine start --lan` to bind all IPv4 interfaces. Use `--bind IP` for a particular interface or `--bind ::` for all IPv6 interfaces. For a persistent setting, edit `api.bind` or add `--save` at startup. Use `--local` to return to a loopback-only session.

1. Find the miner's LAN address with `ipconfig getifaddr en0` on macOS, `ip -4 addr` on Linux, or `ipconfig` on Windows. On a Mac, use **System Settings → Network** if the active interface is different.
2. Allow the chosen TCP port from the trusted dashboard or subnet if required by the host firewall.
3. On the dashboard machine, open `http://MINER_LAN_IP:4028/api/system/info` with the miner's actual address and port. For IPv6, put the address in brackets.
4. Add the miner's address and port as a read-only device. A browser-only dashboard may require a same-origin server integration. The agent does not set cross-origin access headers.

The public API supports telemetry only. Dashboards that require the full firmware schema, historical endpoints, fan controls, or ASIC-specific data may need an adapter. See the [ESP-Miner OpenAPI schema](https://github.com/bitaxeorg/ESP-Miner/blob/master/main/http_server/openapi.yaml) and [system info serializer](https://github.com/bitaxeorg/ESP-Miner/blob/master/main/http_server/system_api_json.c).

## Discovery

The agent advertises `_bitcoin-miner._tcp.local.` when the API binds to a non-loopback address and discovery is enabled. A compatible browser can use the SRV target and port, address records, and TXT keys `deviceId`, `hostname`, `apiPort`, and `version`. The service instance uses a prefix of the device ID.

Run `./mine devices` or `.\mine.ps1 devices` to browse for other agents for three seconds. This command looks for the agent's service type. It does not enumerate arbitrary ASICs. For a lower-level check, use `dns-sd -B _bitcoin-miner._tcp local` on macOS or `avahi-browse -rt _bitcoin-miner._tcp` on Linux.

The ID is a random 128-bit value stored in `.mining-agent-id` beside the YAML. Preserve it when moving the same installation. Give each new computer its own ID. Use `--no-discovery` to keep the API reachable without advertising it. Manual IP entry works when multicast is unavailable.

## GET /api/system/info

| Field | Meaning |
| --- | --- |
| `hostname`, `version` | Hostname and agent version. |
| `hashRate`, `hashRate_1m` | Current and one-minute average rate in decimal GH/s, or `null` when unavailable. |
| `sharesAccepted`, `sharesRejected` | Child process counters. The rejected count includes stale shares reported separately. |
| `bestDiff`, `bestSessionDiff` | Best accepted share difficulty for this child, truncated to an integer. Omitted until reported. |
| `cpuUsage` | Host-wide CPU percentage. Omitted until a valid second sample. |
| `power` | Whole-device watts. Omitted when unavailable. |
| `uptimeSeconds` | Agent uptime in whole seconds. |
| `stratumURL`, `stratumPort`, `stratumUser`, `stratumProtocol` | Pool host, port, address with worker name, and `SV1`. |
| `pools` | One pool entry with `id: 0` and the same Stratum fields. |
| `poolConnectionInfo` | `Connected`, `Connecting`, or `Not Connected`. |
| `miningPaused`, `overheat_mode` | Pause boolean and numeric pause indicator (1 or 0). A missing sensor can cause this pause. Check `agent.thermalStatus` for the reason. |
| `agent` | CPU-specific extensions described below. |

The agent sums fresh per-thread samples or accepts a miner-reported total. Current rates expire after 45 seconds without a usable sample. The average uses up to one aggregate per second from the last minute. For GH/s, divide H/s by 1,000,000,000, kH/s by 1,000,000, or MH/s by 1,000. Multiply TH/s by 1,000. A CPU producing 25 MH/s reports **0.025 GH/s**. Keep fractional precision.

### Agent fields

| Field under `agent` | Meaning |
| --- | --- |
| `deviceId`, `deviceType` | Persistent identifier and `cpu-miner`. |
| `cpuModel`, `os`, `architecture` | CPU model (nullable), OS, and architecture. |
| `cpuThreads`, `miningThreads` | Logical CPU count and requested mining threads. |
| `cpuTemperatureC`, `cpuPackagePowerW` | CPU temperature in Celsius and package power in watts. Either may be `null`. |
| `bestShareDifficulty` | Best share with fractional precision, or `null`. |
| `minerUptimeSeconds` | Uptime of the current child process. |
| `workerName`, `poolURL` | Worker suffix and full Stratum endpoint. |
| `miningStatus`, `poolStatus`, `thermalStatus` | Current states, also returned by the health endpoint. |

Share counters and hashrate history reset with the child. The agent does not persist them. ASIC chip temperature, fan RPM, and voltage are omitted.

## GET /api/agent/health

HTTP 200 means the agent is serving, including during a pool outage or sensor pause. Inspect the individual states before treating a device as mining.

| Field | Meaning |
| --- | --- |
| `status`, `version`, `uptimeSeconds` | `running`, agent version, and uptime. |
| `miningStatus` | `starting`, `running`, `retrying`, `thermal_paused`, or `stopped`. |
| `poolStatus` | `disconnected`, `connecting`, or `connected`. |
| `thermalStatus` | `monitoring`, `unavailable`, or `cutoff` during shutdown. |
| `discoveryStatus` | `disabled`, `localhost-only`, `unavailable`, or `advertising`. |
| `restartCount` | Child retries after unexpected exits. |

After a thermal shutdown the HTTP server also exits. Use `./mine status` locally to see the saved shutdown reason.
