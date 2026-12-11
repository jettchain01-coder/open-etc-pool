package payouts

import "testing"

func TestUnlockerConfigValidation(t *testing.T) {
	valid := UnlockerConfig{
		PoolFee:        1.0,
		PoolFeeAddress: "0xd9bE5a4bAcbebC791806dCf276088d3642506f42",
	}

	if err := valid.Validate(); err != nil {
		t.Fatalf("valid unlocker config rejected: %v", err)
	}

	tests := []struct {
		name string
		edit func(*UnlockerConfig)
	}{
		{"zero fee", func(c *UnlockerConfig) { c.PoolFee = 0 }},
		{"negative fee", func(c *UnlockerConfig) { c.PoolFee = -1 }},
		{"fee above one percent", func(c *UnlockerConfig) { c.PoolFee = 2 }},
		{"missing fee address", func(c *UnlockerConfig) { c.PoolFeeAddress = "" }},
		{"invalid fee address", func(c *UnlockerConfig) { c.PoolFeeAddress = "0x1234" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.edit(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
