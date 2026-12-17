package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/etclabscore/open-etc-pool/api"
	"github.com/etclabscore/open-etc-pool/metrics"
	"github.com/etclabscore/open-etc-pool/payouts"
	"github.com/etclabscore/open-etc-pool/proxy"
	"github.com/etclabscore/open-etc-pool/storage"
)

// version is stamped at build time via -ldflags "-X main.version=...".
// It stays "dev" for a plain `go build`.
var version = "dev"

var cfg proxy.Config
var backend *storage.RedisClient
var publicWorkerSecret []byte

func loadPublicWorkerSecret() ([]byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".midnight-pool")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}

	path := filepath.Join(dir, "public-worker-hmac.key")
	readKey := func() ([]byte, error) {
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return nil, fmt.Errorf("worker HMAC key must be a regular private file")
		}
		key, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("worker HMAC key must contain exactly 32 bytes")
		}
		return key, nil
	}

	if _, err := os.Lstat(path); err == nil {
		return readKey()
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if os.IsExist(err) {
			return readKey()
		}
		return nil, err
	}
	n, writeErr := f.Write(key)
	if writeErr == nil && n != len(key) {
		writeErr = fmt.Errorf("incomplete worker HMAC key write")
	}
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil {
		return nil, writeErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return key, nil
}

func startProxy() {
	s := proxy.NewProxy(&cfg, backend)
	s.Start()
}

func startApi() {
	publicConfig := api.PublicConfig{
		Network:         cfg.Network,
		PoolFee:         cfg.BlockUnlocker.PoolFee / 100,
		PayoutThreshold: float64(cfg.Payouts.Threshold) / 1e9,
		UnlockerEnabled: cfg.BlockUnlocker.Enabled,
		PayoutsEnabled:  cfg.Payouts.Enabled,
	}
	s := api.NewApiServer(&cfg.Api, backend, publicConfig)
	s.SetPublicWorkerSecret(publicWorkerSecret)
	s.Start()
}

func startBlockUnlocker(ctx context.Context) {
	u := payouts.NewBlockUnlocker(&cfg.BlockUnlocker, backend, &cfg.Network)
	u.Start(ctx)
}

func startPayoutsProcessor(ctx context.Context) {
	u := payouts.NewPayoutsProcessor(&cfg.Payouts, backend)
	u.Start(ctx)
}

// metricsHandler serves Prometheus metrics. The default registry already
// exposes Go runtime and process telemetry (goroutines, heap, GC, ...) — the
// process-level monitoring the old New Relic agent used to provide.
func metricsHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	return mux
}

func startMetrics() {
	log.Printf("Starting metrics server on %v", cfg.Metrics.Listen)
	srv := &http.Server{Addr: cfg.Metrics.Listen, Handler: metricsHandler()}
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("Metrics server error: %v", err)
	}
}

func readConfig(cfg *proxy.Config) {
	configFileName := "config.json"
	if len(os.Args) > 1 {
		configFileName = os.Args[1]
	}
	configFileName, _ = filepath.Abs(configFileName)
	log.Printf("Loading config: %v", configFileName)

	configFile, err := os.Open(configFileName)
	if err != nil {
		log.Fatal("File error: ", err.Error())
	}
	defer configFile.Close()
	jsonParser := json.NewDecoder(configFile)
	if err := jsonParser.Decode(&cfg); err != nil {
		log.Fatal("Config error: ", err.Error())
	}
}

func main() {
	log.Printf("open-etc-pool %s", version)
	metrics.SetBuildInfo(version)

	readConfig(&cfg)
	if err := cfg.Members.Validate(); err != nil {
		log.Fatalf("Invalid members configuration: %v", err)
	}
	if cfg.BlockUnlocker.Enabled {
		if err := cfg.BlockUnlocker.Validate(); err != nil {
			log.Fatalf("Invalid block unlocker configuration: %v", err)
		}
	}
	if cfg.Payouts.Enabled {
		if err := cfg.Payouts.Validate(); err != nil {
			log.Fatalf("Invalid payouts configuration: %v", err)
		}
	}
	if err := verifyConfiguredNetworks(); err != nil {
		log.Fatalf("RPC network preflight failed: %v", err)
	}

	if cfg.Threads > 0 {
		runtime.GOMAXPROCS(cfg.Threads)
		log.Printf("Running with %v threads", cfg.Threads)
	}

	backend = storage.NewRedisClient(&cfg.Redis, cfg.Coin)
	pong, err := backend.Check()
	if err != nil {
		log.Printf("Can't establish connection to backend: %v", err)
	} else {
		log.Printf("Backend check reply: %v", pong)
	}

	if cfg.Api.Enabled {
		key, err := loadPublicWorkerSecret()
		if err != nil {
			log.Printf("Public worker telemetry unavailable: %v", err)
		} else {
			publicWorkerSecret = key
		}
	}

	// Shut down cleanly on SIGINT/SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// The proxy and API are network servers, torn down when the process exits.
	// The block unlocker and payouts processor mutate balances, so we wait for
	// them to finish the current cycle before exiting.
	var wg sync.WaitGroup

	if cfg.Metrics.Enabled {
		go startMetrics()
	}
	if cfg.Proxy.Enabled {
		go startProxy()
	}
	if cfg.Api.Enabled {
		go startApi()
	}
	if cfg.BlockUnlocker.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			startBlockUnlocker(ctx)
		}()
	}
	if cfg.Payouts.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			startPayoutsProcessor(ctx)
		}()
	}

	<-ctx.Done()
	stop() // a second signal terminates immediately
	log.Println("Shutting down; waiting for unlocker/payouts to finish the current cycle...")
	wg.Wait()
	log.Println("Shutdown complete")
}
