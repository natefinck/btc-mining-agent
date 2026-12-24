package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mining-agent/internal/hardware"
	"mining-agent/internal/miner"
	"mining-agent/internal/mininglog"
	"mining-agent/internal/thermal"
)

func TestSystemInfo(t *testing.T) {
	device := Device{Hostname: "lab", ID: "test-device", Version: "test-version", PoolHost: "solo.ckpool.org",
		PoolURL: "stratum+tcp://solo.ckpool.org:3333", PoolPort: 3333, Worker: "lab", Started: time.Now().Add(-time.Minute)}
	rate, best, temp, watts := 0.025, 123.5, 64.0, 7.25
	get := func(time.Time) Live {
		return Live{
			Miner: miner.Snapshot{State: miner.Running, Uptime: 42, Stats: mininglog.Stats{
				Pool: mininglog.Connected, Hashrate: &rate, Average: &rate, Accepted: 2, Rejected: 1, Best: &best}},
			Hardware: hardware.Metrics{Temperature: &temp, PackagePower: &watts},
			Thermal:  thermal.Monitoring, Discovery: "advertising",
		}
	}
	handler := Handler(device, get)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/system/info", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]any{
		"hostname": "lab", "hashRate": 0.025, "hashRate_1m": 0.025, "sharesAccepted": float64(2), "sharesRejected": float64(1),
		"bestDiff": float64(123), "stratumURL": "solo.ckpool.org", "stratumPort": float64(3333), "poolConnectionInfo": "Connected",
	} {
		if body[field] != want {
			t.Errorf("%s = %v; want %v", field, body[field], want)
		}
	}
	for _, field := range []string{"power", "temp", "ASICModel"} {
		if _, exists := body[field]; exists {
			t.Errorf("unexpected native field %s", field)
		}
	}
	agent := body["agent"].(map[string]any)
	if agent["cpuPackagePowerW"] != watts || agent["cpuTemperatureC"] != temp || agent["deviceId"] != device.ID ||
		agent["minerUptimeSeconds"] != float64(42) || agent["bestShareDifficulty"] != best {
		t.Fatalf("bad agent info: %v", agent)
	}
}

func TestHealthAndMethods(t *testing.T) {
	handler := Handler(Device{Started: time.Now()}, func(time.Time) Live {
		return Live{Miner: miner.Snapshot{State: miner.Paused}, Thermal: thermal.Unavailable}
	})
	for _, tt := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/api/agent/health", 200}, {"HEAD", "/api/system/info", 405}, {"PATCH", "/api/system/info", 405},
		{"POST", "/api/agent/health", 405}, {"POST", "/api/system/restart", 404},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, nil))
		if w.Code != tt.code {
			t.Errorf("%s %s = %d; want %d", tt.method, tt.path, w.Code, tt.code)
		}
		if tt.code == 405 && w.Header().Get("Allow") != "GET" {
			t.Error("missing Allow: GET")
		}
		if tt.code == 200 {
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["status"] != "running" || body["miningStatus"] != "thermal_paused" || body["thermalStatus"] != "unavailable" {
				t.Fatalf("bad health response: %v", body)
			}
		}
	}
}
