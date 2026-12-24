# Hardware monitoring and safety

[Quick Start](../README.md#quick-start) · [Configuration](configuration.md) · [Troubleshooting](troubleshooting.md)

Mining keeps CPU cores busy. Expect more heat, electricity use, and fan activity. Sustained workloads can increase wear. Start with one or two threads, keep vents clear, and increase gradually only after observing temperatures under load. The cutoff is a project setting. It cannot guarantee hardware safety or replace the computer's own protection. [Apple temperature guidance](https://support.apple.com/en-us/102336) · [Intel processor thermal limits](https://www.intel.com/content/www/us/en/support/articles/000005597/processors.html)

## Hardware compatibility

These are project checks, not a certification of every model. A cross-compiled binary only demonstrates that the agent builds for the target.

| Hardware | Monitoring path | Evidence |
| --- | --- | --- |
| Apple M1 Pro, macOS 13.3.1, arm64 | AppleSMC `TCMz` | Verified a live CPU-die reading and SHA-256d preflight as a regular user. Lifecycle and cutoff tested with a fixture. |
| Other Apple Silicon Macs | AppleSMC `TCMz` | Supported by the reader. Additional models and OS releases need testing. |
| Intel Macs, amd64 | AppleSMC CPU die, package and core keys | Cross-compiled. Fixed-point decoding tested with fixtures. Native readings unverified. |
| Linux, amd64 and arm64 | Kernel hardware monitors or a helper | Cross-compiled. Sensor coverage and runtime behavior need hardware reports. |
| Windows, amd64 | External temperature helper | Cross-compiled. ZIP digest, setup and launcher fixtures checked. Native execution unverified. |
| Windows, arm64 | External temperature helper | Cross-compiled agent. Experimental upstream miner. Native execution unverified. |

The M1 Pro check used an existing miner. It does not establish a hashrate benchmark or verify a fresh upstream build. [Report your hardware](../CONTRIBUTING.md#hardware-reports) to help expand this table.

## What the agent measures

The agent detects the operating system, architecture, CPU model when available, and logical CPU count. CPU utilization is host-wide and requires two samples. The first dashboard screen may display `N/A`.

- **macOS** uses Mach CPU counters and a read-only AppleSMC client through IOKit. Apple Silicon uses the firmware's maximum CPU-die reading, `TCMz`. Intel checks `TCMz`, `TC0D`, `TC0d`, `TCAD`, `TCBD`, and `TC0C` through `TC9C`, taking the highest valid reading. The reader handles floating-point and signed 8.8 fixed-point formats. AppleSMC keys are private and can vary by machine. [Apple IOKit](https://developer.apple.com/documentation/iokit/1514515-ioserviceopen) · [Apple Silicon measurements](https://github.com/vladkens/macmon/issues/12) · [OSHI implementation](https://www.oshi.ooo/xref/oshi/util/platform/mac/SmcUtil.html) · [Intel key reference](https://github.com/acidanthera/VirtualSMC/blob/master/Docs/SMCSensorKeys.txt)
- **Linux** reads recognized CPU sensors under `/sys/class/hwmon` and `/sys/class/thermal`. Supported names include `coretemp`, `k10temp`, `zenpower`, `x86_pkg_temp`, and CPU or SoC thermal zones. It takes the highest valid reading. Readable package RAPL energy counters can also supply CPU package power.
- **Windows** uses system CPU time counters for utilization. Supply a temperature helper before starting.

## Sensor helpers

A helper is a trusted program that reads a CPU package or die sensor on each invocation. The agent does not bundle a Windows temperature provider. Choose a helper that supports your hardware and the JSON contract below. Use a CPU sensor rather than an ambient, battery, or case reading.

In `config.yaml`, set `sensor_command` to a list with the absolute executable path first, followed by any arguments. Replace the example path with the actual helper. Single quotes preserve Windows backslashes.

```yaml
sensor_command:
  - 'C:\path\to\cpu-sensor.exe'
```

For macOS or Linux, use an absolute path such as `/path/to/cpu-sensor`. Run the helper separately and inspect its output before running `./mine check` or `.\mine.ps1 check`. The agent invokes it directly without a shell.

| JSON field | Meaning |
| --- | --- |
| `cpuTemperatureC` | Fresh CPU temperature in Celsius. Required when this is the only temperature source. |
| `cpuTemperatureSampledAt` | Optional RFC 3339 measurement timestamp. Readings dated in the future or more than three seconds old are rejected. |
| `cpuPackagePowerW` | Optional CPU package power in watts. |
| `devicePowerW` | Optional whole-device power in watts. |

Return one JSON object on stdout, at most 4 KiB, with a successful exit status. Omit unavailable measurements. Never return a constant or cached temperature. The agent accepts temperatures from 15 to 125 °C and power values from 0 to 10,000 W. Helpers without timestamps must still take a fresh measurement every time. When both sources are valid, the hotter temperature governs. Failed, malformed, or timed-out helper output leaves native readings available.

## Shutdown and recovery

The agent polls every two seconds. The default and maximum limit is 75 °C. Choose a lower limit between 20 and 75 °C with `--temp-limit` or `temperature_limit_c`. For compatibility, a YAML limit of zero or a value above 75 through 110 °C resolves to 75 °C. Other out-of-range values fail validation. The CLI rejects values outside the current range.

| Condition | Behavior |
| --- | --- |
| Missing temperature at startup | Startup fails before mining. |
| Valid reading at or above the limit during startup or mining | The agent records a shutdown, force-stops the miner if running, and exits. |
| Missing or invalid reading during operation | The child stops and the agent stays available with `thermalStatus: unavailable`. A valid reading below the limit can resume mining. |
| Hardware poll exceeds three seconds | The agent exits. A helper has its own two-second execution timeout within the overall deadline. |

A thermal shutdown persists in `.mining-agent-thermal` at the installation root. A different YAML file, higher limit, or cooler reading cannot clear it automatically. Investigate the cause, allow the computer to cool, and run the following commands separately.

```sh
./mine reset-thermal
./mine check
./mine start
```

Use `.\mine.ps1` on Windows. Reset requires a valid reading below both the recorded limit and the current limit. It only clears the latch. If you used a different configuration, supply `--config PATH` again.
