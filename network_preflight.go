package main

import (
	"fmt"
	"log"

	"github.com/etclabscore/open-etc-pool/rpc"
)

func verifyEndpointNetwork(name, url, timeout, network string) error {
	if timeout == "" {
		timeout = "10s"
	}
	client := rpc.NewRPCClient(name, url, timeout)
	return client.VerifyNetwork(network)
}

func verifyConfiguredNetworks() error {
	if cfg.Proxy.Enabled {
		if len(cfg.Upstream) == 0 {
			return fmt.Errorf("proxy is enabled but no upstream RPC endpoints are configured")
		}

		usable := 0
		for _, upstream := range cfg.Upstream {
			if err := verifyEndpointNetwork(upstream.Name, upstream.Url, upstream.Timeout, cfg.Network); err != nil {
				if rpc.IsTransportError(err) {
					log.Printf("Mining upstream %q is unreachable; checking failover endpoints", upstream.Name)
					continue
				}
				return fmt.Errorf("mining upstream %q: %w", upstream.Name, err)
			}

			timeout := upstream.Timeout
			if timeout == "" {
				timeout = "10s"
			}
			client := rpc.NewRPCClient(upstream.Name, upstream.Url, timeout)
			if !client.Check() {
				log.Printf("Mining upstream %q has the correct chain ID but does not provide usable mining work", upstream.Name)
				continue
			}

			usable++
			log.Printf("Verified mining upstream %q on %s with mining work available", upstream.Name, cfg.Network)
		}

		if usable == 0 {
			return fmt.Errorf("no mining upstream passed ETC network and mining-work checks")
		}
	}

	if cfg.BlockUnlocker.Enabled {
		if err := verifyEndpointNetwork("block unlocker", cfg.BlockUnlocker.Daemon, cfg.BlockUnlocker.Timeout, cfg.Network); err != nil {
			return fmt.Errorf("block unlocker daemon: %w", err)
		}
		log.Printf("Verified block unlocker daemon on %s", cfg.Network)
	}

	if cfg.Payouts.Enabled {
		if err := verifyEndpointNetwork("payout processor", cfg.Payouts.Daemon, cfg.Payouts.Timeout, cfg.Network); err != nil {
			return fmt.Errorf("payout processor daemon: %w", err)
		}
		log.Printf("Verified payout processor daemon on %s", cfg.Network)
	}

	return nil
}
