package payouts

import "testing"

func validPayoutConfig() PayoutsConfig {
	return PayoutsConfig{
		Address:      "0x0000000000000000000000000000000000000001",
		Threshold:    500000000,
		RequirePeers: 25,
		Interval:     "120m",
		Daemon:       "http://127.0.0.1:8545",
		Timeout:      "10s",
		Gas:          "21000",
		GasPrice:     "50000000000",
	}
}

func TestPayoutConfigValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*PayoutsConfig)
	}{
		{"invalid funding address", func(c *PayoutsConfig) { c.Address = "0x0" }},
		{"zero threshold", func(c *PayoutsConfig) { c.Threshold = 0 }},
		{"negative threshold", func(c *PayoutsConfig) { c.Threshold = -1 }},
		{"zero peer requirement", func(c *PayoutsConfig) { c.RequirePeers = 0 }},
		{"invalid interval", func(c *PayoutsConfig) { c.Interval = "invalid" }},
		{"invalid timeout", func(c *PayoutsConfig) { c.Timeout = "0s" }},
		{"invalid RPC URL", func(c *PayoutsConfig) { c.Daemon = "not-a-url" }},
		{"invalid gas", func(c *PayoutsConfig) { c.Gas = "invalid" }},
		{"invalid gas price", func(c *PayoutsConfig) { c.GasPrice = "0" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validPayoutConfig()
			tt.change(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestPayoutConfigAcceptsValidSettings(t *testing.T) {
	cfg := validPayoutConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid configuration rejected: %v", err)
	}
}

func TestPayoutConfigAutoGasDoesNotRequireManualGas(t *testing.T) {
	cfg := validPayoutConfig()
	cfg.AutoGas = true
	cfg.Gas = ""
	cfg.GasPrice = ""

	if err := cfg.Validate(); err != nil {
		t.Fatalf("automatic gas configuration rejected: %v", err)
	}
}
