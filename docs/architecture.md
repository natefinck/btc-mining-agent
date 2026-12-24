# Architecture

[Configuration](configuration.md) · [Hardware monitoring](hardware-monitoring.md) · [Telemetry API](api.md)

Each computer runs a Go agent and a separate cpuminer-opt process. The miner connects directly to a Stratum V1 pool. The agent supervises the process, reads local sensors, parses miner output, and serves telemetry. No central service is required.

```mermaid
flowchart LR
    CLI["Local CLI"] <-->|Authenticated loopback| Agent["Go agent"]
    Sensor["CPU sensors and optional helper"] --> Agent
    Agent -->|Start and stop| Miner["cpuminer-opt"]
    Miner -->|Output| Agent
    Miner <-->|Stratum V1| Pool["Mining pool"]
    Agent -->|mDNS advertisement| LAN["Local network"]
    Dashboard["Optional dashboard"] -->|HTTP GET| Agent
```

## Startup and control

1. The [launchers](../mine) and [PowerShell wrapper](../mine.ps1) run the executable from the repository root. The [CLI](../cmd/mining-agent/cli.go) parses options. [Configuration](../internal/config/) merges overrides with the YAML and validates the result.
2. The [instance manager](../internal/instance/) locks one installation using Unix file locking or Windows file locks. A crash releases the OS lock. The saved session record identifies a private loopback port and a random per-run token. Local commands authenticate with that token. The CLI never sends a termination signal to a PID from a file.
3. [Preflight](../cmd/mining-agent/commands.go) validates the pool, extra arguments, executable, and temperature. It checks the API bind and port before launching. The agent creates a persistent device ID beside the YAML and registers discovery when requested.
4. The [supervisor](../internal/miner/supervisor.go) launches the miner in its own Unix process group or a Windows Job Object. Background startup reports success after the first child launches. An unexpected exit after launch triggers bounded retry delays. The agent handles normal shutdown and thermal shutdown separately.

Keep `.mining-agent-session` private. It contains a local control credential. The public HTTP server exposes only GET telemetry. `status`, `config`, and `stop` use the local control channel even when the session overrides the public API address.

## Monitoring and telemetry

The [hardware monitor](../internal/hardware/) polls every two seconds. The [thermal package](../internal/thermal/) evaluates readings and persists trips. A missing reading pauses the child. A cutoff cancels the agent and creates a latch requiring manual reset.

The [log parser](../internal/mininglog/parser.go) converts miner output to decimal GH/s, tracks shares, and calculates the one-minute rate. The [terminal](../internal/terminal/ui.go) refreshes every five seconds. The [HTTP handlers](../internal/api/api.go) and local status command read the same live state.

[Discovery](../internal/discovery/) advertises a non-loopback API via mDNS when enabled. It is independent of the pool connection. The [log writer](../internal/logfile/rotate.go) keeps rotating JSON logs next to the configuration.

## Local files

| File | Purpose |
| --- | --- |
| `bin/` | Agent and locally installed miner binaries. |
| `config.yaml` | Saved settings. An alternate file may be selected with `--config`. |
| `.mining-agent-id` | Persistent identity beside the YAML. |
| `mining-agent.log` | Rotating log beside the YAML. |
| `.mining-agent.lock` | Installation lock file. The OS lock, not file existence, determines ownership. |
| `.mining-agent-session` | Private session record, removed on normal cleanup. |
| `.mining-agent-thermal` | Persistent shutdown record at the installation root. |
