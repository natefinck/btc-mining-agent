# Contributing to Bitcoin Mining Agent

Contributions are welcome, especially hardware compatibility reports, temperature sensor support, performance measurements, platform fixes, documentation, and dashboard integrations.

## Development setup

Install [Git](https://git-scm.com/downloads) and [Go 1.24 or later](https://go.dev/dl/). Fork the repository on GitHub, then clone your fork. Replace `YOUR_USERNAME` with your account name.

```sh
git clone https://github.com/YOUR_USERNAME/btc-mining-agent.git
cd btc-mining-agent
git switch -c describe-your-change
go mod download
go test ./...
go vet ./...
```

These commands also work in PowerShell. The tests use fixtures and a test child process. They need no Bitcoin wallet, live pool, or cpuminer-opt installation. Run tests in an environment with loopback access so the lifecycle test can run. The test may skip when loopback is blocked.

```sh
go test -v ./cmd/mining-agent -run TestAgentLifecycle
go test -race ./...
```

The race detector requires a supported Go target and C toolchain. For manual testing, follow the [installation guide](docs/installation.md) with `--no-start` or `-NoStart`. Use `check` before any live run. The [architecture guide](docs/architecture.md) maps the main packages.

## Hardware reports

Compare your setup with the [compatibility table](docs/hardware-monitoring.md#hardware-compatibility). Open a GitHub issue with the title **Hardware report** and include the following. A report can cover validation alone. Leave unmeasured results marked as untested.

- CPU model, operating system and version, architecture, and logical CPU count
- Agent version or commit, cpuminer-opt version, and build or installation method
- Mining thread count and observed hashrate with units and measurement duration, if tested
- Temperature sensor source or helper, whether `check` passed, and any missing readings
- What you tested on real hardware, what you simulated, and any limitations

Avoid deliberately overheating hardware. Use fixtures for shutdown tests. Remove personal paths, addresses, hostnames, device IDs, and credentials from any output.

## Pull requests

1. Open an issue for a substantial change and describe the user need. Report sensitive issues privately using [SECURITY.md](SECURITY.md).
2. Keep the change focused. Add tests for new behavior and regressions. Format changed Go files with `gofmt`.
3. Preserve the read-only API, localhost default, temperature requirement, and manual reset after a thermal trip. Include compatibility notes for any change affecting dashboards or configuration.
4. Run the tests and vet checks above. For performance work, include the workload, baseline, measurement method, and results.
5. Update the relevant guide and submit a pull request with the platforms tested and remaining limitations.

For a dashboard screenshot, follow the [capture and redaction guide](docs/images/README.md). Keep binaries, local configs, logs, and session files out of commits.
