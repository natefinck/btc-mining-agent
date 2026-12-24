package hardware

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// AppleSMC's user-client message is the same 80-byte layout on arm64 and x86_64.
const (
	smcSelector  = 2
	smcReadValue = 5
	smcReadInfo  = 9
	smcFloat     = 0x666c7420 // "flt "
	smcFixed     = 0x73703738 // "sp78"

	smcKeySize = 28
	smcKeyType = 32
	smcResult  = 40
	smcCommand = 42
	smcData    = 48
)

type smcMessage [80]byte

type smcAPI struct {
	match   func(string) uintptr
	service func(uint32, uintptr) uint32
	open    func(uint32, uint32, uint32, *uint32) int32
	release func(uint32) int32
	close   func(uint32) int32
	call    func(uint32, uint32, *smcMessage, uintptr, *smcMessage, *uintptr) int32
	task    func() uint32
}

var macSMC = loadSMC()

func loadSMC() *smcAPI {
	const flags = purego.RTLD_LAZY | purego.RTLD_LOCAL
	io, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", flags)
	if err != nil {
		return nil
	}
	system, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", flags)
	if err != nil {
		_ = purego.Dlclose(io)
		return nil
	}
	var api smcAPI
	for _, binding := range []struct {
		lib    uintptr
		symbol string
		target any
	}{
		{io, "IOServiceMatching", &api.match},
		{io, "IOServiceGetMatchingService", &api.service},
		{io, "IOServiceOpen", &api.open},
		{io, "IOObjectRelease", &api.release},
		{io, "IOServiceClose", &api.close},
		{io, "IOConnectCallStructMethod", &api.call},
		{system, "mach_task_self", &api.task},
	} {
		address, err := purego.Dlsym(binding.lib, binding.symbol)
		if err != nil {
			_ = purego.Dlclose(system)
			_ = purego.Dlclose(io)
			return nil
		}
		purego.RegisterFunc(binding.target, address)
	}
	return &api
}

var macCPUKeys = func() []string {
	translated, _ := unix.SysctlUint32("sysctl.proc_translated")
	if runtime.GOARCH == "arm64" || translated == 1 {
		// Firmware maximum across CPU die sensors, including both core types.
		// Individual Apple Silicon cluster keys vary and may report idle sentinels.
		return []string{"TCMz"}
	}
	// T2 Macs may have the die maximum. Older Intel models expose die diodes
	// or separate package sensors. TC0P and TC0H are proximity and heatsink.
	return []string{"TCMz", "TC0D", "TC0d", "TCAD", "TCBD",
		"TC0C", "TC1C", "TC2C", "TC3C", "TC4C", "TC5C", "TC6C", "TC7C", "TC8C", "TC9C"}
}()

func (api *smcAPI) readCPU(ctx context.Context, keys []string, m *Metrics) error {
	if api == nil {
		return errors.New("could not load the AppleSMC IOKit interface")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	matching := api.match("AppleSMC")
	if matching == 0 {
		return errors.New("could not create the AppleSMC service query")
	}
	service := api.service(0, matching) // The matching dictionary is consumed.
	if service == 0 {
		return errors.New("AppleSMC service unavailable")
	}
	var connection uint32
	result := api.open(service, api.task(), 0, &connection)
	_ = api.release(service)
	switch uint32(result) {
	case 0xe00002e2, 0xe00002c1: // kIOReturnNotPermitted, kIOReturnNotPrivileged
		return fmt.Errorf("AppleSMC access denied (%#x). Run the agent directly in macOS Terminal outside a restricted runner", uint32(result))
	}
	if result != 0 || connection == 0 {
		return fmt.Errorf("could not open AppleSMC (IOKit status %#x)", uint32(result))
	}
	defer api.close(connection)

	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		if value, ok := api.readTemperature(connection, key); ok && (m.Temperature == nil || value > *m.Temperature) {
			m.Temperature = &value
			m.TemperatureSource = "AppleSMC " + key
		}
	}
	if m.Temperature == nil {
		return fmt.Errorf("AppleSMC returned no valid CPU die or package temperature for %s", strings.Join(keys, ", "))
	}
	return nil
}

func (api *smcAPI) readTemperature(connection uint32, key string) (float64, bool) {
	var request smcMessage
	// SMC treats the four-character key as a big-endian code in a native UInt32.
	binary.LittleEndian.PutUint32(request[:4], binary.BigEndian.Uint32([]byte(key)))
	request[smcCommand] = smcReadInfo
	info, ok := api.exchange(connection, &request)
	if !ok {
		return 0, false
	}
	size := binary.LittleEndian.Uint32(info[smcKeySize:])
	kind := binary.LittleEndian.Uint32(info[smcKeyType:])
	if !(kind == smcFloat && size == 4 || kind == smcFixed && size == 2) {
		return 0, false
	}

	request[smcCommand] = smcReadValue
	binary.LittleEndian.PutUint32(request[smcKeySize:], size)
	value, ok := api.exchange(connection, &request)
	if !ok {
		return 0, false
	}
	return decodeSMCTemperature(kind, value[smcData:smcData+size])
}

func (api *smcAPI) exchange(connection uint32, request *smcMessage) (smcMessage, bool) {
	var reply smcMessage
	size := uintptr(len(reply))
	result := api.call(connection, smcSelector, request, uintptr(len(*request)), &reply, &size)
	return reply, result == 0 && size == uintptr(len(reply)) && reply[smcResult] == 0
}

func decodeSMCTemperature(kind uint32, data []byte) (float64, bool) {
	var value float64
	switch {
	case kind == smcFloat && len(data) == 4:
		value = float64(math.Float32frombits(binary.LittleEndian.Uint32(data)))
	case kind == smcFixed && len(data) == 2: // Signed 8.8 fixed point.
		value = float64(int16(binary.BigEndian.Uint16(data))) / 256
	default:
		return 0, false
	}
	// Reject inactive sensor sentinels, including zero and single-digit values.
	return value, validTemperature(&value)
}
