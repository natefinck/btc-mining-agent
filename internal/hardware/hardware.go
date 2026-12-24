package hardware

import (
	"context"
	"runtime"
	"time"
)

type Host struct {
	CPUModel     string
	Threads      int
	OS           string
	Architecture string
}

type Metrics struct {
	Utilization       *float64
	Temperature       *float64
	TemperatureSource string
	TemperatureError  error `json:"-"`
	PackagePower      *float64
	DevicePower       *float64
}

type Monitor interface {
	Host() Host
	Sample(context.Context) Metrics
}

const sampleTimeout = 3 * time.Second

// SampleFresh bounds a poll even if a native sensor call stalls. The caller
// stops after a timeout, so it never polls a blocked monitor concurrently.
func SampleFresh(ctx context.Context, monitor Monitor) (Metrics, error) {
	ctx, cancel := context.WithTimeout(ctx, sampleTimeout)
	defer cancel()
	samples := make(chan Metrics, 1)
	go func() { samples <- monitor.Sample(ctx) }()
	select {
	case sample := <-samples:
		if !validTemperature(sample.Temperature) {
			sample.Temperature = nil
		}
		return sample, ctx.Err()
	case <-ctx.Done():
		return Metrics{}, ctx.Err()
	}
}

func validTemperature(value *float64) bool {
	return value != nil && *value >= 15 && *value <= 125
}

type platform struct {
	host   Host
	ticks  counters
	energy map[string]energyReading
}

type counters struct{ busy, total uint64 }
type energyReading struct {
	value int64
	at    time.Time
}

func New() Monitor {
	return &platform{host: Host{cpuModel(), runtime.NumCPU(), runtime.GOOS, runtime.GOARCH}}
}

func (p *platform) Host() Host { return p.host }

func utilization(previous, current counters) *float64 {
	if previous.total == 0 || current.total <= previous.total || current.busy < previous.busy {
		return nil
	}
	total, busy := current.total-previous.total, current.busy-previous.busy
	if busy > total {
		return nil
	}
	percent := 100 * float64(busy) / float64(total)
	return &percent
}
