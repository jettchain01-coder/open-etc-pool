package payouts

import (
	"fmt"

	"github.com/etclabscore/open-etc-pool/util"
)

// Validate protects the fixed 1% pool fee and 99% miner share.
func (c UnlockerConfig) Validate() error {
	if c.PoolFee != 1.0 {
		return fmt.Errorf("pool fee must be exactly 1%% to protect the 99%% miner share")
	}

	if !util.IsValidHexAddress(c.PoolFeeAddress) {
		return fmt.Errorf("a valid pool fee receiving address is required")
	}

	return nil
}
