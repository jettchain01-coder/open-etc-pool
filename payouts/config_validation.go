package payouts

import (
	"fmt"
	"math/big"
	"net/url"
	"time"

	"github.com/etclabscore/open-etc-pool/util"
)

func (c PayoutsConfig) Validate() error {
	if c.ConfirmationDepth != nil && *c.ConfirmationDepth <= 0 {
		return fmt.Errorf("confirmation depth must be positive")
	}

	if !util.IsValidHexAddress(c.Address) {
		return fmt.Errorf("invalid payout funding address")
	}

	if c.Threshold <= 0 {
		return fmt.Errorf("payout threshold must be positive")
	}

	if c.RequirePeers <= 0 {
		return fmt.Errorf("minimum peer count must be positive")
	}

	interval, err := time.ParseDuration(c.Interval)
	if err != nil || interval <= 0 {
		return fmt.Errorf("payout interval must be a valid positive duration")
	}

	timeout, err := time.ParseDuration(c.Timeout)
	if err != nil || timeout <= 0 {
		return fmt.Errorf("RPC timeout must be a valid positive duration")
	}

	endpoint, err := url.Parse(c.Daemon)
	if err != nil || endpoint.Host == "" ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return fmt.Errorf("payout RPC endpoint must be a valid HTTP or HTTPS URL")
	}

	if !c.AutoGas {
		gas, ok := new(big.Int).SetString(c.Gas, 0)
		if !ok || gas.Sign() <= 0 {
			return fmt.Errorf("gas limit must be a positive integer")
		}

		gasPrice, ok := new(big.Int).SetString(c.GasPrice, 0)
		if !ok || gasPrice.Sign() <= 0 {
			return fmt.Errorf("gas price must be a positive integer")
		}
	}

	return nil
}
