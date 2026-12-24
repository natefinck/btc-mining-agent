package terminal

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"

	"golang.org/x/term"
	"mining-agent/internal/api"
	"mining-agent/internal/miner"
	"mining-agent/internal/mininglog"
	"mining-agent/internal/thermal"
)

func Run(ctx context.Context, out *os.File, device api.Device, listen, executable string, get func(time.Time) api.Live, verbose bool, lines <-chan string) {
	interactive, restore := prepare(out)
	defer restore()
	color := interactive && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	if os.Getenv("TERM") == "dumb" {
		interactive = false
	}
	style := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	banner := Summary(device, listen, executable, get(time.Now()))
	fmt.Fprint(out, banner)
	if !interactive || verbose {
		fmt.Fprintln(out, status(get(time.Now()), device.Started, style))
		if !verbose {
			return
		}
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				fmt.Fprintln(out, status(get(time.Now()), device.Started, style))
			case line := <-lines:
				fmt.Fprintln(out, safe(line))
			}
		}
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	fmt.Fprint(out, "\x1b[?1049h\x1b[?25l")
	defer fmt.Fprint(out, "\x1b[?25h\x1b[?1049l")
	for {
		fmt.Fprint(out, "\x1b[H\x1b[2J", banner, "\n", status(get(time.Now()), device.Started, style), "\n\nCtrl+C to stop\n")
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func IsTerminal(out *os.File) bool { return term.IsTerminal(int(out.Fd())) }

func Summary(device api.Device, listen, executable string, live api.Live) string {
	return fmt.Sprintf("mining-agent %s · %s · %s/%s\nConfig   %s\nCPU      %s · %d logical threads\nMiner    %s · SHA-256d · %d thread(s)\nThermal  %s · %s · shutdown at %g °C\nPool     %s · worker %s\nAPI      http://%s · discovery %s\n",
		safe(device.Version), safe(device.Hostname), device.Host.OS, device.Host.Architecture,
		safe(device.ConfigPath), availableText(device.Host.CPUModel), device.Host.Threads, safe(executable), device.Threads,
		metric(live.Hardware.Temperature, " °C", 1), safe(live.Hardware.TemperatureSource), device.TemperatureLimit,
		safe(device.PoolURL), safe(device.Worker), safe(listen), safe(live.Discovery))
}

func Status(live api.Live, start time.Time) string {
	return status(live, start, func(_ string, text string) string { return text })
}

func status(s api.Live, start time.Time, style func(string, string) string) string {
	statusColor := "33"
	switch s.Miner.State {
	case miner.Running:
		statusColor = "32"
	case miner.Backoff, miner.Paused:
		statusColor = "31"
	}
	poolColor := "33"
	if s.Miner.Pool == mininglog.Connected {
		poolColor = "32"
	}
	if s.Miner.Pool == mininglog.Disconnected {
		poolColor = "31"
	}
	thermalColor := "33"
	if s.Thermal == thermal.Monitoring {
		thermalColor = "32"
	}
	if s.Thermal == thermal.Cutoff {
		thermalColor = "31"
	}
	best := "N/A"
	if s.Miner.Best != nil {
		best = fmt.Sprintf("%.5g", *s.Miner.Best)
	}
	processUptime := "N/A"
	if s.Miner.State == miner.Running {
		processUptime = (time.Duration(s.Miner.Uptime) * time.Second).String()
	}
	message := fmt.Sprintf("Agent    %s   Miner %s   Pool %s\nHash     %s   1m %s\nCPU      %s   Temp %s   Thermal %s\nPower    package %s   device %s\nShares   %s accepted   %d rejected   best %s\nUptime   agent %s   miner %s",
		style("32", "running"), style(statusColor, string(s.Miner.State)), style(poolColor, string(s.Miner.Pool)),
		rate(s.Miner.Hashrate), rate(s.Miner.Average), metric(s.Hardware.Utilization, "%", 1), metric(s.Hardware.Temperature, " °C", 1), style(thermalColor, string(s.Thermal)),
		metric(s.Hardware.PackagePower, " W", 2), metric(s.Hardware.DevicePower, " W", 2), style("32", fmt.Sprint(s.Miner.Accepted)), s.Miner.Rejected, best,
		time.Since(start).Truncate(time.Second), processUptime)
	if s.Miner.LastError != "" {
		message += "\nRetry    " + style("31", safe(s.Miner.LastError))
	}
	return message
}

func rate(value *float64) string {
	if value == nil {
		return "N/A"
	}
	if *value >= 1000 {
		th := *value / 1000
		return metric(&th, " TH/s", 3)
	}
	if *value >= 1 {
		return metric(value, " GH/s", 3)
	}
	mh := *value * 1000
	return metric(&mh, " MH/s", 3)
}

func metric(value *float64, unit string, precision int) string {
	if value == nil {
		return "N/A"
	}
	return fmt.Sprintf("%.*f%s", precision, *value, unit)
}

func availableText(value string) string {
	if value == "" {
		return "N/A"
	}
	return safe(value)
}

func safe(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
}
