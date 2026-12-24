package hardware

import (
	"context"
	"encoding/binary"
	"math"
	"testing"
)

func TestSMCCPURead(t *testing.T) {
	api := smcAPI{
		match:   func(string) uintptr { return 1 },
		service: func(uint32, uintptr) uint32 { return 2 },
		task:    func() uint32 { return 3 },
		open: func(_, _, _ uint32, connection *uint32) int32 {
			*connection = 4
			return 0
		},
		release: func(uint32) int32 { return 0 },
		close:   func(uint32) int32 { return 0 },
		call: func(_, _ uint32, request *smcMessage, _ uintptr, reply *smcMessage, _ *uintptr) int32 {
			key := binary.LittleEndian.Uint32(request[:4])
			switch key {
			case 0x54433044, 0x54433143: // TC0D, TC1C
			default:
				reply[smcResult] = 0x84
				return 0
			}
			switch request[smcCommand] {
			case smcReadInfo:
				binary.LittleEndian.PutUint32(reply[smcKeySize:], 2)
				binary.LittleEndian.PutUint32(reply[smcKeyType:], smcFixed)
			case smcReadValue:
				if binary.LittleEndian.Uint32(request[smcKeySize:]) != 2 {
					t.Fatal("incorrect requested size")
				}
				reply[smcData] = 62
				if key == 0x54433143 {
					reply[smcData] = 75
				}
			default:
				t.Fatal("unexpected SMC command")
			}
			return 0
		},
	}
	var metrics Metrics
	err := api.readCPU(context.Background(), []string{"TCMz", "TC0D", "TC1C"}, &metrics)
	if err != nil || metrics.Temperature == nil || *metrics.Temperature != 75 || metrics.TemperatureSource != "AppleSMC TC1C" {
		t.Fatalf("expected the hottest valid CPU sensor, got %+v, %v", metrics, err)
	}
	metrics = Metrics{}
	if err := api.readCPU(context.Background(), []string{"TCMz"}, &metrics); err == nil || metrics.Temperature != nil {
		t.Fatal("missing CPU sensor should fail without a reading")
	}
}

func TestSMCTemperatureFormats(t *testing.T) {
	for _, test := range []struct {
		name string
		kind uint32
		data []byte
		want float64
		ok   bool
	}{
		{"Apple Silicon float", smcFloat, binary.LittleEndian.AppendUint32(nil, math.Float32bits(75.5)), 75.5, true},
		{"Intel fixed point", smcFixed, []byte{75, 128}, 75.5, true},
		{"negative adjustment", smcFixed, []byte{255, 128}, -0.5, false},
		{"inactive sensor", smcFloat, binary.LittleEndian.AppendUint32(nil, math.Float32bits(6.7)), 0, false},
		{"unknown format", 0, []byte{75, 0}, 0, false},
		{"truncated float", smcFloat, []byte{0, 0, 128}, 0, false},
		{"nonfinite", smcFloat, binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(math.Inf(1)))), 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, ok := decodeSMCTemperature(test.kind, test.data)
			if ok != test.ok || (ok && value != test.want) {
				t.Fatalf("decode = (%v, %t), want (%v, %t)", value, ok, test.want, test.ok)
			}
		})
	}
}
