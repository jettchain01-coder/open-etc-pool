package proxy

import (
	"github.com/etclabscore/open-etc-pool/api"
	"github.com/etclabscore/open-etc-pool/members"
	"github.com/etclabscore/open-etc-pool/payouts"
	"github.com/etclabscore/open-etc-pool/policy"
	"github.com/etclabscore/open-etc-pool/storage"
)

type Config struct {
	Name                  string        `json:"name"`
	BlockJournalPath      string        `json:"blockJournalPath"`
	Proxy                 Proxy         `json:"proxy"`
	Api                   api.ApiConfig `json:"api"`
	Upstream              []Upstream    `json:"upstream"`
	UpstreamCheckInterval string        `json:"upstreamCheckInterval"`

	Threads int `json:"threads"`

	Network string         `json:"network"`
	Coin    string         `json:"coin"`
	Redis   storage.Config `json:"redis"`

	BlockUnlocker payouts.UnlockerConfig `json:"unlocker"`
	Payouts       payouts.PayoutsConfig  `json:"payouts"`
	Members       members.Config         `json:"members"`
	Metrics       MetricsConfig          `json:"metrics"`
}

type MetricsConfig struct {
	Enabled bool   `json:"enabled"`
	Listen  string `json:"listen"`
}

type Proxy struct {
	Enabled              bool          `json:"enabled"`
	Listen               string        `json:"listen"`
	LimitHeadersSize     int           `json:"limitHeadersSize"`
	LimitBodySize        int64         `json:"limitBodySize"`
	BehindReverseProxy   bool          `json:"behindReverseProxy"`
	BlockRefreshInterval string        `json:"blockRefreshInterval"`
	Difficulty           int64         `json:"difficulty"`
	VarDiff              VarDiffConfig `json:"varDiff"`
	StateUpdateInterval  string        `json:"stateUpdateInterval"`
	HashrateExpiration   string        `json:"hashrateExpiration"`

	Policy policy.Config `json:"policy"`

	MaxFails    int64 `json:"maxFails"`
	HealthCheck bool  `json:"healthCheck"`

	Stratum Stratum `json:"stratum"`

	StratumNiceHash StratumNiceHash `json:"stratum_nice_hash"`
}

type VarDiffConfig struct {
	Enabled           bool   `json:"enabled"`
	InitialDifficulty int64  `json:"initialDifficulty"`
	MinDifficulty     int64  `json:"minDifficulty"`
	MaxDifficulty     int64  `json:"maxDifficulty"`
	TargetShareTime   string `json:"targetShareTime"`
	RetargetWindow    int    `json:"retargetWindow"`
}

type Stratum struct {
	Enabled bool   `json:"enabled"`
	Listen  string `json:"listen"`
	Timeout string `json:"timeout"`
	MaxConn int    `json:"maxConn"`
}

type StratumNiceHash struct {
	Enabled bool   `json:"enabled"`
	Listen  string `json:"listen"`
	Timeout string `json:"timeout"`
	MaxConn int    `json:"maxConn"`
}

type Upstream struct {
	Name    string `json:"name"`
	Url     string `json:"url"`
	Timeout string `json:"timeout"`
}
