# Security policy

Please report suspected vulnerabilities privately. This includes thermal protection failures, unauthorized process control, exposure of local credentials, and unsafe handling of miner downloads.

## Reporting a vulnerability

1. Open the repository's **Security** tab. If **Report a vulnerability** is available, submit a private advisory. [GitHub's private reporting guide](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately)
2. If private reporting is unavailable, open a [GitHub issue](https://github.com/natefinck/btc-mining-agent/issues) titled **Request for a private security contact**. Ask the maintainer for a private channel. Keep all vulnerability details and attachments out of the public issue.
3. In the private report, include the affected commit or version, platform, impact, steps to reproduce safely, and any suggested mitigation. Use redacted logs or a small test fixture. Coordinate disclosure with the maintainer before publishing technical details.

Never send wallet keys, seed phrases, control tokens, or unredacted configuration files. Use only systems you own or have permission to test.

## Operating safely

- Use trusted miners and sensor helpers. The agent executes both as your user.
- Keep telemetry on localhost unless you need a trusted LAN dashboard. The HTTP API is read-only and unencrypted. It includes the public payout address in the pool username.
- Keep `.mining-agent-session` private. It holds the credential for local commands. Avoid sharing logs, configuration, or screenshots without redaction.
- Check the [installation pins](docs/installation.md#miner-selection-and-verification) before using manually obtained binaries. Review [thermal protection](docs/hardware-monitoring.md#shutdown-and-recovery) before sustained workloads.
