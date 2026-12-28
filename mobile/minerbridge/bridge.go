package minerbridge

import (
	"sync"

	"github.com/etclabscore/open-etc-pool/internal/miner"
)

var (
	mu     sync.Mutex
	engine = miner.NewEngine()
)

// Start starts the native MIDNIGHT CPU miner.
func Start(host, port, wallet, password string) error {
	mu.Lock()
	defer mu.Unlock()

	return engine.Start(miner.Config{
		Host:     host,
		Port:     port,
		Wallet:   wallet,
		Password: password,
	})
}

// Stop cleanly stops the active mining session.
func Stop() error {
	mu.Lock()
	defer mu.Unlock()

	return engine.Stop()
}

// Snapshot returns the latest device-miner telemetry as JSON.
func Snapshot() string {
	return miner.MinerTelemetryJSON()
}
