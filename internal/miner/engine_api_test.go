package miner

import (
	"testing"
	"time"
)

func TestEngineStartStop(t *testing.T) {
	engine := NewEngine()
	cfg := Config{
		Host:   "127.0.0.1",
		Port:   "1",
		Wallet: "0x0000000000000000000000000000000000000001",
	}

	if err := engine.Start(cfg); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	if err := engine.Start(cfg); err != ErrAlreadyRunning {
		t.Fatalf("second Start: got %v, want ErrAlreadyRunning", err)
	}

	stopped := make(chan error, 1)
	go func() {
		stopped <- engine.Stop()
	}()

	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not finish within 3 seconds")
	}

	if err := engine.Stop(); err != ErrNotRunning {
		t.Fatalf("second Stop: got %v, want ErrNotRunning", err)
	}
}

func TestEngineRejectsInvalidConfig(t *testing.T) {
	engine := NewEngine()
	if err := engine.Start(Config{}); err == nil {
		t.Fatal("Start accepted an empty configuration")
	}
}
