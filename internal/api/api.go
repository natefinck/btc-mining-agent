package api

import (
	"encoding/json"
	"net/http"
	"time"

	"mining-agent/internal/hardware"
	"mining-agent/internal/miner"
	"mining-agent/internal/mininglog"
	"mining-agent/internal/thermal"
)

type Device struct {
	Hostname         string
	ID               string
	Version          string
	Host             hardware.Host
	Threads          int
	TemperatureLimit float64
	ConfigPath       string
	PoolHost         string
	PoolPort         int
	PoolURL          string
	Worker           string
	StratumUser      string
	Started          time.Time
}

type Live struct {
	Miner     miner.Snapshot
	Hardware  hardware.Metrics
	Thermal   thermal.Status
	Discovery string
}

type info struct {
	Hostname       string      `json:"hostname"`
	Version        string      `json:"version"`
	Hashrate       *float64    `json:"hashRate"`
	Average        *float64    `json:"hashRate_1m"`
	Accepted       uint64      `json:"sharesAccepted"`
	Rejected       uint64      `json:"sharesRejected"`
	Best           *uint64     `json:"bestDiff,omitempty"`
	BestSession    *uint64     `json:"bestSessionDiff,omitempty"`
	CPUUsage       *float64    `json:"cpuUsage,omitempty"`
	Power          *float64    `json:"power,omitempty"`
	Uptime         uint64      `json:"uptimeSeconds"`
	PoolHost       string      `json:"stratumURL"`
	PoolPort       int         `json:"stratumPort"`
	StratumUser    string      `json:"stratumUser"`
	PoolProtocol   string      `json:"stratumProtocol"`
	Pools          [1]poolInfo `json:"pools"`
	PoolConnection string      `json:"poolConnectionInfo"`
	MiningPaused   bool        `json:"miningPaused"`
	Overheat       int         `json:"overheat_mode"`
	Agent          agentInfo   `json:"agent"`
}

type poolInfo struct {
	ID       int    `json:"id"`
	Host     string `json:"stratumURL"`
	Port     int    `json:"stratumPort"`
	User     string `json:"stratumUser"`
	Protocol string `json:"stratumProtocol"`
}

type agentInfo struct {
	DeviceID        string              `json:"deviceId"`
	DeviceType      string              `json:"deviceType"`
	CPUModel        *string             `json:"cpuModel"`
	OS              string              `json:"os"`
	Architecture    string              `json:"architecture"`
	CPUThreads      int                 `json:"cpuThreads"`
	MiningThreads   int                 `json:"miningThreads"`
	CPUTemperature  *float64            `json:"cpuTemperatureC"`
	CPUPackagePower *float64            `json:"cpuPackagePowerW"`
	BestShare       *float64            `json:"bestShareDifficulty"`
	MinerUptime     uint64              `json:"minerUptimeSeconds"`
	WorkerName      string              `json:"workerName"`
	PoolURL         string              `json:"poolURL"`
	Status          miner.State         `json:"miningStatus"`
	PoolStatus      mininglog.PoolState `json:"poolStatus"`
	Thermal         thermal.Status      `json:"thermalStatus"`
}

func Handler(device Device, get func(time.Time) Live) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/system/info", onlyGet(func(now time.Time, s Live) any {
		m, h := s.Miner, s.Hardware
		var model *string
		if device.Host.CPUModel != "" {
			model = &device.Host.CPUModel
		}
		var best *uint64
		if m.Best != nil {
			integer := uint64(*m.Best)
			best = &integer
		}
		connection := "Not Connected"
		switch m.Pool {
		case mininglog.Connected:
			connection = "Connected"
		case mininglog.Connecting:
			connection = "Connecting"
		}
		paused := m.State == miner.Paused
		overheat := 0
		if paused {
			overheat = 1
		}
		return info{
			Hostname: device.Hostname, Version: device.Version, Hashrate: m.Hashrate, Average: m.Average,
			Accepted: m.Accepted, Rejected: m.Rejected, Best: best, BestSession: best, CPUUsage: h.Utilization,
			Power: h.DevicePower, Uptime: uptime(now, device.Started), PoolHost: device.PoolHost, PoolPort: device.PoolPort,
			StratumUser: device.StratumUser, PoolProtocol: "SV1",
			Pools:          [1]poolInfo{{ID: 0, Host: device.PoolHost, Port: device.PoolPort, User: device.StratumUser, Protocol: "SV1"}},
			PoolConnection: connection, MiningPaused: paused, Overheat: overheat,
			Agent: agentInfo{
				DeviceID: device.ID, DeviceType: "cpu-miner", CPUModel: model, OS: device.Host.OS, Architecture: device.Host.Architecture,
				CPUThreads: device.Host.Threads, MiningThreads: device.Threads, CPUTemperature: h.Temperature, CPUPackagePower: h.PackagePower,
				BestShare: m.Best, MinerUptime: m.Uptime, WorkerName: device.Worker, PoolURL: device.PoolURL,
				Status: m.State, PoolStatus: m.Pool, Thermal: s.Thermal,
			},
		}
	}, get))
	mux.HandleFunc("/api/agent/health", onlyGet(func(now time.Time, s Live) any {
		return struct {
			Status    string              `json:"status"`
			Version   string              `json:"version"`
			Uptime    uint64              `json:"uptimeSeconds"`
			Mining    miner.State         `json:"miningStatus"`
			Pool      mininglog.PoolState `json:"poolStatus"`
			Thermal   thermal.Status      `json:"thermalStatus"`
			Discovery string              `json:"discoveryStatus"`
			Restarts  uint64              `json:"restartCount"`
		}{"running", device.Version, uptime(now, device.Started), s.Miner.State, s.Miner.Pool, s.Thermal, s.Discovery, s.Miner.Restarts}
	}, get))
	return mux
}

func uptime(now, start time.Time) uint64 { return uint64(max(0, now.Sub(start)/time.Second)) }

func onlyGet(body func(time.Time, Live) any, get func(time.Time) Live) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		now := time.Now()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(body(now, get(now)))
	}
}
