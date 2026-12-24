package hardware

import (
	"context"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

func cpuModel() string {
	brand, _ := unix.Sysctl("machdep.cpu.brand_string")
	return brand
}

type hostCPUAPI struct {
	host  uint32
	stats func(uint32, int32, *[4]uint32, *uint32) int32
}

var machCPU = func() hostCPUAPI {
	var api hostCPUAPI
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if err != nil {
		return api
	}
	host, err := purego.Dlsym(lib, "mach_host_self")
	if err != nil {
		return api
	}
	stats, err := purego.Dlsym(lib, "host_statistics")
	if err != nil {
		return api
	}
	var hostSelf func() uint32
	purego.RegisterFunc(&hostSelf, host)
	// Keep one send right for the lifetime of the agent.
	api.host = hostSelf()
	purego.RegisterFunc(&api.stats, stats)
	return api
}()

func (p *platform) Sample(ctx context.Context) Metrics {
	var m Metrics
	m.TemperatureError = macSMC.readCPU(ctx, macCPUKeys, &m)
	if machCPU.host == 0 {
		return m
	}
	const hostCPULoadInfo = 3
	var ticks [4]uint32
	count := uint32(len(ticks))
	if machCPU.stats(machCPU.host, hostCPULoadInfo, &ticks, &count) != 0 || count != uint32(len(ticks)) {
		return m
	}
	busy := uint64(ticks[0]) + uint64(ticks[1]) + uint64(ticks[3])
	next := counters{busy, busy + uint64(ticks[2])}
	m.Utilization = utilization(p.ticks, next)
	p.ticks = next
	return m
}
