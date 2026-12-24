package hardware

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"os/exec"
	"time"
)

// WithSensorHelper augments the platform monitor with an optional local sensor provider.
func WithSensorHelper(base Monitor, command []string) Monitor {
	if len(command) == 0 {
		return base
	}
	return &helper{base, command}
}

type helper struct {
	Monitor
	command []string
}

func (h *helper) Sample(ctx context.Context) Metrics {
	m := h.Monitor.Sample(ctx)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, h.command[0], h.command[1:]...)
	cmd.WaitDelay = time.Second
	var out limitedOutput
	cmd.Stdout = &out
	if cmd.Run() != nil || out.exceeded {
		return m
	}
	var s struct {
		Temperature          *float64   `json:"cpuTemperatureC"`
		TemperatureSampledAt *time.Time `json:"cpuTemperatureSampledAt"`
		PackagePower         *float64   `json:"cpuPackagePowerW"`
		DevicePower          *float64   `json:"devicePowerW"`
	}
	if json.Unmarshal(out.data, &s) != nil {
		return m
	}
	if validTemperature(s.Temperature) && fresh(s.TemperatureSampledAt) {
		if m.Temperature == nil || *s.Temperature > *m.Temperature {
			m.Temperature = s.Temperature
			m.TemperatureSource = "sensor_command"
			m.TemperatureError = nil
		}
	}
	if valid(s.PackagePower, 10000) {
		m.PackagePower = s.PackagePower
	}
	if valid(s.DevicePower, 10000) {
		m.DevicePower = s.DevicePower
	}
	return m
}

func fresh(sampledAt *time.Time) bool {
	if sampledAt == nil {
		return true // Legacy helpers are invoked for each reading.
	}
	age := time.Since(*sampledAt)
	return age >= 0 && age <= sampleTimeout
}

func valid(value *float64, maximum float64) bool {
	return value != nil && !math.IsNaN(*value) && *value >= 0 && *value <= maximum
}

type limitedOutput struct {
	data     []byte
	exceeded bool
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	if len(o.data)+len(p) > 4096 {
		o.exceeded = true
		return 0, io.ErrShortWrite
	}
	o.data = append(o.data, p...)
	return len(p), nil
}
