package miner

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

var cpuMinerThermalCache thermalSensorCache
var cpuMinerThermalPause atomic.Int64
var cpuMinerWorkerLimit atomic.Int32

type cpuThermalContextKey struct{}

func init() {
	cpuMinerWorkerLimit.Store(int32(cpuMiningWorkers))
}

func updateCPUThermalWorkers(cpu, gpu, battery float64) {
	current := cpuMinerWorkerLimit.Load()
	next := current

	if cpu >= 67 || gpu >= 60 || battery >= 38 {
		next = 1
	} else if cpu < 65 && gpu < 58 && battery < 36 {
		next = int32(cpuMiningWorkers)
	}

	if next != current {
		cpuMinerWorkerLimit.Store(next)
		log.Printf("CPU thermal worker adjustment: %d -> %d", current, next)
	}
}

func updateCPUThermalPause(cpu, gpu, battery float64) {
	current := time.Duration(cpuMinerThermalPause.Load())
	next := current

	switch {
	case cpu >= 70 || gpu >= 63 || battery >= 40:
		next = time.Second
	case cpu >= 67 || gpu >= 60 || battery >= 38:
		next = 500 * time.Millisecond
	case cpu < 65 && gpu < 58 && battery < 36:
		next = 0
	}

	if next != current {
		cpuMinerThermalPause.Store(int64(next))
		log.Printf("CPU thermal throttle adjustment: %s -> %s", current, next)
	}
}

type cpuThermalSupervisor struct {
	mu        sync.Mutex
	ready     chan struct{}
	blocked   bool
	tripped   bool
	coolSince time.Time
}

func newCPUThermalSupervisor() *cpuThermalSupervisor {
	ready := make(chan struct{})
	close(ready)
	return &cpuThermalSupervisor{ready: ready}
}

func (s *cpuThermalSupervisor) setBlockedLocked(blocked bool) {
	if s.blocked == blocked {
		return
	}

	if blocked {
		s.ready = make(chan struct{})
		s.blocked = true
		return
	}

	close(s.ready)
	s.blocked = false
}

func (s *cpuThermalSupervisor) isBlocked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.blocked
}

func (s *cpuThermalSupervisor) wait(ctx context.Context) bool {
	s.mu.Lock()

	if !s.blocked {
		s.mu.Unlock()
		return ctx.Err() == nil
	}

	ready := s.ready
	s.mu.Unlock()

	select {
	case <-ctx.Done():
		return false
	case <-ready:
		return ctx.Err() == nil
	}
}

// Hard limits: CPU 72 C, GPU 65 C, battery 42 C.
// Recovery requires 60 continuous seconds below CPU 65 C,
// GPU 58 C, and battery 36 C.
func (s *cpuThermalSupervisor) observe(
	cpu, gpu, battery float64,
	valid bool,
	now time.Time,
) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !valid {
		s.tripped = true
		s.coolSince = time.Time{}
		s.setBlockedLocked(true)
		return "invalid"
	}

	if cpu >= 72 || gpu >= 65 || battery >= 42 {
		s.tripped = true
		s.coolSince = time.Time{}
		s.setBlockedLocked(true)
		return "hot"
	}

	if !s.tripped {
		return ""
	}

	if cpu >= 65 || gpu >= 58 || battery >= 36 {
		s.coolSince = time.Time{}
		return ""
	}

	if s.coolSince.IsZero() {
		s.coolSince = now
		return ""
	}

	if now.Sub(s.coolSince) < 60*time.Second {
		return ""
	}

	s.tripped = false
	s.coolSince = time.Time{}
	s.setBlockedLocked(false)
	return "recovered"
}

var cpuMinerThermalSupervisorState = newCPUThermalSupervisor()

func startCPUThermalGuard(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)

	supervisor := cpuMinerThermalSupervisorState
	ctx = context.WithValue(ctx, cpuThermalContextKey{}, supervisor)

	check := func() {
		cpu, gpu, battery, valid := cpuMinerThermalCache.read("/sys/class/thermal")
		event := supervisor.observe(cpu, gpu, battery, valid, time.Now())

		switch event {
		case "invalid":
			log.Printf("CPU MINER THERMAL STOP: sensors unavailable or invalid; mining paused")
		case "hot":
			log.Printf(
				"CPU MINER THERMAL STOP: CPU %.1f C, GPU %.1f C, battery %.1f C; mining paused",
				cpu, gpu, battery,
			)
		case "recovered":
			log.Printf(
				"CPU MINER THERMAL RECOVERY: CPU %.1f C, GPU %.1f C, battery %.1f C; mining resumed",
				cpu, gpu, battery,
			)
		}

		if valid {
			updateCPUThermalWorkers(cpu, gpu, battery)
			updateCPUThermalPause(cpu, gpu, battery)
		}
	}

	check()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				check()
			}
		}
	}()

	log.Printf(
		"CPU thermal protection active: hard limits CPU 72 C, GPU 65 C, battery 42 C; recovery requires 60 seconds below CPU 65 C, GPU 58 C, battery 36 C",
	)

	return ctx, cancel
}

func waitForCPUThermal(ctx context.Context) bool {
	supervisor, ok := ctx.Value(cpuThermalContextKey{}).(*cpuThermalSupervisor)
	if !ok || supervisor == nil {
		return ctx.Err() == nil
	}

	return supervisor.wait(ctx)
}
