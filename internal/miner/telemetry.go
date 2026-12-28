package miner

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"
)

type Telemetry struct {
	State           string  `json:"state"`
	Hashrate        float64 `json:"hashrate"`
	TotalHashes     uint64  `json:"totalHashes"`
	AcceptedShares  uint64  `json:"acceptedShares"`
	RejectedShares  uint64  `json:"rejectedShares"`
	JobHeight       uint64  `json:"jobHeight"`
	Workers         int     `json:"workers"`
	ThermalLimit    int32   `json:"thermalLimit"`
	LastUpdatedUnix int64   `json:"lastUpdatedUnix"`
}

var minerTelemetry struct {
	mu          sync.RWMutex
	state       string
	hashrate    float64
	height      uint64
	lastUpdated int64
	totalHashes atomic.Uint64
	accepted    atomic.Uint64
	rejected    atomic.Uint64
}

func updateMinerState(state string) {
	minerTelemetry.mu.Lock()
	minerTelemetry.state = state
	if state != "mining" {
		minerTelemetry.hashrate = 0
	}
	minerTelemetry.lastUpdated = time.Now().Unix()
	minerTelemetry.mu.Unlock()
}

func updateMinerJob(height uint64) {
	minerTelemetry.mu.Lock()
	minerTelemetry.height = height
	minerTelemetry.lastUpdated = time.Now().Unix()
	minerTelemetry.mu.Unlock()
}

func updateMinerHashrate(rate float64, hashes uint64) {
	minerTelemetry.mu.Lock()
	minerTelemetry.hashrate = rate
	minerTelemetry.lastUpdated = time.Now().Unix()
	minerTelemetry.mu.Unlock()
	minerTelemetry.totalHashes.Add(hashes)
}

func recordMinerShare(accepted bool) {
	if accepted {
		minerTelemetry.accepted.Add(1)
	} else {
		minerTelemetry.rejected.Add(1)
	}
	minerTelemetry.mu.Lock()
	minerTelemetry.lastUpdated = time.Now().Unix()
	minerTelemetry.mu.Unlock()
}

func MinerTelemetrySnapshot() Telemetry {
	minerTelemetry.mu.RLock()
	snapshot := Telemetry{
		State:           minerTelemetry.state,
		Hashrate:        minerTelemetry.hashrate,
		TotalHashes:     minerTelemetry.totalHashes.Load(),
		AcceptedShares:  minerTelemetry.accepted.Load(),
		RejectedShares:  minerTelemetry.rejected.Load(),
		JobHeight:       minerTelemetry.height,
		Workers:         cpuMiningWorkers,
		ThermalLimit:    cpuMinerWorkerLimit.Load(),
		LastUpdatedUnix: minerTelemetry.lastUpdated,
	}
	minerTelemetry.mu.RUnlock()
	return snapshot
}

func MinerTelemetryJSON() string {
	data, err := json.Marshal(MinerTelemetrySnapshot())
	if err != nil {
		return "{}"
	}
	return string(data)
}
