package hardware

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func cpuModel() string {
	data, _ := os.ReadFile("/proc/cpuinfo")
	for _, line := range strings.Split(string(data), "\n") {
		field, value, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(field) {
		case "model name", "Hardware":
			if model := strings.TrimSpace(value); model != "" {
				return model
			}
		}
	}
	for _, file := range []string{"/sys/devices/soc0/machine", "/proc/device-tree/model"} {
		if data, err := os.ReadFile(file); err == nil {
			return strings.Trim(string(data), "\x00\n ")
		}
	}
	return ""
}

func linuxTimes() counters {
	data, _ := os.ReadFile("/proc/stat")
	first, _, _ := strings.Cut(string(data), "\n")
	f := strings.Fields(first)
	if len(f) < 9 || f[0] != "cpu" {
		return counters{}
	}
	var total, idle uint64
	for i, text := range f[1:9] {
		v, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return counters{}
		}
		total += v
		if i == 3 || i == 4 {
			idle += v
		}
	}
	return counters{total - idle, total}
}

func (p *platform) Sample(context.Context) Metrics {
	next := linuxTimes()
	m := Metrics{Utilization: utilization(p.ticks, next), Temperature: linuxTemperature(), PackagePower: p.packagePower(time.Now())}
	if m.Temperature != nil {
		m.TemperatureSource = "Linux CPU sensor"
	}
	p.ticks = next
	return m
}

func readNumber(path string) (int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
}

func linuxTemperature() *float64 {
	var hottest *float64
	consider := func(file string) {
		n, err := readNumber(file)
		if err == nil {
			v := float64(n) / 1000
			if validTemperature(&v) && (hottest == nil || v > *hottest) {
				hottest = &v
			}
		}
	}
	devices, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, dir := range devices {
		name, _ := os.ReadFile(filepath.Join(dir, "name"))
		switch strings.TrimSpace(string(name)) {
		case "coretemp", "k10temp", "zenpower", "cpu_thermal", "cpu-thermal", "soc_thermal":
			inputs, _ := filepath.Glob(filepath.Join(dir, "temp*_input"))
			for _, file := range inputs {
				consider(file)
			}
		}
	}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, dir := range zones {
		kind, _ := os.ReadFile(filepath.Join(dir, "type"))
		switch strings.TrimSpace(string(kind)) {
		case "x86_pkg_temp", "cpu-thermal", "cpu_thermal", "soc_thermal":
			consider(filepath.Join(dir, "temp"))
		}
	}
	return hottest
}

func (p *platform) packagePower(now time.Time) *float64 {
	zones, _ := filepath.Glob("/sys/class/powercap/*rapl:*")
	seen := make(map[string]energyReading)
	detected := make(map[string]bool)
	previous := p.energy
	p.energy = seen
	var watts float64
	complete := true
	for _, zone := range zones {
		name, _ := os.ReadFile(filepath.Join(zone, "name"))
		if !strings.HasPrefix(string(name), "package-") {
			continue
		}
		// Multiple kernel interfaces can expose the same package. Prefer the first readable one.
		key := strings.TrimSpace(string(name))
		detected[key] = true
		if _, ok := seen[key]; ok {
			continue
		}
		energy, err := readNumber(filepath.Join(zone, "energy_uj"))
		if err != nil || energy < 0 {
			continue
		}
		seen[key] = energyReading{energy, now}
		last, ok := previous[key]
		if elapsed := now.Sub(last.at); !ok || elapsed <= 0 || elapsed > 30*time.Second {
			complete = false
			continue
		}
		delta := energy - last.value
		if delta < 0 {
			maximum, err := readNumber(filepath.Join(zone, "max_energy_range_uj"))
			if err != nil || maximum <= last.value {
				complete = false
				continue
			}
			delta += maximum
		}
		watts += float64(delta) / 1e6 / now.Sub(last.at).Seconds()
	}
	if len(seen) == 0 || len(seen) != len(detected) || !complete {
		return nil
	}
	return &watts
}
