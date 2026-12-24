package hardware

import (
	"context"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func cpuModel() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	model, _, _ := key.GetStringValue("ProcessorNameString")
	return model
}

var systemTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")

func (p *platform) Sample(context.Context) Metrics {
	var idle, kernel, user windows.Filetime
	ok, _, _ := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return Metrics{}
	}
	ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
	total := ticks(kernel) + ticks(user)
	if ticks(idle) > total {
		return Metrics{}
	}
	next := counters{total - ticks(idle), total}
	m := Metrics{Utilization: utilization(p.ticks, next)}
	p.ticks = next
	return m
}
