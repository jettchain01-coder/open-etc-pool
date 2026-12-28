package miner

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrAlreadyRunning = errors.New("MIDNIGHT miner is already running")
	ErrNotRunning     = errors.New("MIDNIGHT miner is not running")
)

type Config struct {
	Host     string
	Port     string
	Wallet   string
	Password string
}

func (c Config) Validate() error {
	if c.Host == "" {
		return errors.New("Stratum host is required")
	}
	if c.Port == "" {
		return errors.New("Stratum port is required")
	}
	if c.Wallet == "" {
		return errors.New("mining wallet is required")
	}
	return nil
}

type Engine struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	running bool
}

func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) Start(cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.running {
		return ErrAlreadyRunning
	}

	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	e.done = make(chan struct{})
	e.running = true

	go func() {
		defer func() {
			e.mu.Lock()
			updateMinerState("stopped")
			e.running = false
			e.cancel = nil
			close(e.done)
			e.mu.Unlock()
		}()
		e.run(ctx, cfg)
	}()

	return nil
}

func (e *Engine) Stop() error {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return ErrNotRunning
	}
	cancel := e.cancel
	done := e.done
	e.mu.Unlock()

	cancel()
	<-done
	return nil
}
