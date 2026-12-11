package upstream

import (
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		Address:        "pool.example.com:8118",
		Username:       "account.worker",
		Password:       "x",
		DialTimeout:    5 * time.Second,
		ReadTimeout:    30 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxMessageSize: 64 * 1024,
	}
}

func TestConfigValidate(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestConfigRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Config)
	}{
		{"missing address", func(c *Config) { c.Address = "" }},
		{"invalid address", func(c *Config) { c.Address = "pool.example.com" }},
		{"zero dial timeout", func(c *Config) { c.DialTimeout = 0 }},
		{"negative read timeout", func(c *Config) { c.ReadTimeout = -time.Second }},
		{"zero write timeout", func(c *Config) { c.WriteTimeout = 0 }},
		{"zero message limit", func(c *Config) { c.MaxMessageSize = 0 }},
		{"oversized message limit", func(c *Config) { c.MaxMessageSize = 1024*1024 + 1 }},
		{"username line break", func(c *Config) { c.Username = "account\nworker" }},
		{"password line break", func(c *Config) { c.Password = "secret\rvalue" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.edit(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
