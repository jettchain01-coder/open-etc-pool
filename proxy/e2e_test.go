package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/etclabscore/go-etchash"
	"github.com/ethereum/go-ethereum/common"

	"github.com/etclabscore/open-etc-pool/policy"
	"github.com/etclabscore/open-etc-pool/storage"
)

// End-to-end mining test: a mock node serves fixed low-difficulty work, the real
// pool runs against it over real sockets, and a test-miner computes a valid
// Etchash share (with the same go-etchash library the pool verifies with) and
// submits it through HTTP getwork, legacy EthProxy Stratum, and standard
// Ethereum Stratum. It asserts each share is accepted and lands in Redis.
//
// It fits GitHub Actions because there is no real node (mocked) and the PoW is
// trivial: block height 1 → epoch 0 (~small cache), pool difficulty 1 → any
// nonce is a valid share. Requires the Redis service (skips if unavailable).

const (
	e2eHeader      = "0x" + "abababababababababababababababababababababababababababababababab"
	e2eSeed        = "0x" + "0000000000000000000000000000000000000000000000000000000000000000"
	e2eWorkTarget  = "0x0000000000000000000000000000000000000000000000000000000000000001" // huge network difficulty -> shares, never blocks
	e2eBlockNumber = "0x1"                                                                // height 1 => epoch 0
	e2eLogin       = "0x00000000000000000000000000000000000000aa"
	e2eHTTPAddr    = "127.0.0.1:39888"
	e2eStratumAddr = "127.0.0.1:39008"
	e2eFBlock      = uint64(11700000) // ecip1099FBlockClassic
	e2ePrefix      = "teste2e"
)

// startMockNode serves just enough JSON-RPC for the pool: getWork (also the
// health check), the pending block, and submitWork.
func startMockNode() (*httptest.Server, *atomic.Int32) {
	var blockSubmissions atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)

		var result interface{}
		switch req.Method {
		case "eth_getWork":
			result = []string{e2eHeader, e2eSeed, e2eWorkTarget}
		case "eth_blockNumber":
			result = "0x0" // miner calculates height 1; pending block is height 1
		case "eth_getBlockByNumber":
			result = map[string]string{"number": e2eBlockNumber, "difficulty": "0x1"}
		case "eth_submitWork":
			blockSubmissions.Add(1)
			result = false // this test must never accept or create a block
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"id": 0, "jsonrpc": "2.0", "result": result})
	}))
	return server, &blockSubmissions
}

func e2eConfig(upstreamURL string) *Config {
	return &Config{
		Name:    "test",
		Network: "classic",
		Coin:    e2ePrefix,
		Redis:   storage.Config{Endpoint: "127.0.0.1:6379"},
		Upstream: []Upstream{
			{Name: "mock", Url: upstreamURL, Timeout: "10s"},
		},
		UpstreamCheckInterval: "5s",
		Proxy: Proxy{
			Enabled:              true,
			Listen:               e2eHTTPAddr,
			LimitHeadersSize:     1 << 10,
			LimitBodySize:        1 << 20,
			BlockRefreshInterval: "1s",
			StateUpdateInterval:  "3s",
			Difficulty:           1, // any nonce is a valid share
			HashrateExpiration:   "3h",
			HealthCheck:          true,
			MaxFails:             100,
			Stratum: Stratum{
				Enabled: true,
				Listen:  e2eStratumAddr,
				Timeout: "60s",
				MaxConn: 128,
			},
			Policy: policy.Config{
				Workers:         8,
				ResetInterval:   "60m",
				RefreshInterval: "60m",
				Banning:         policy.Banning{Enabled: false},
				Limits:          policy.Limits{Enabled: false, Grace: "5m"},
			},
		},
	}
}

func waitForPort(t *testing.T, addr string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("listener %s never came up", addr)
}

func TestEndToEndMining(t *testing.T) {
	backend := storage.NewRedisClient(&storage.Config{Endpoint: "127.0.0.1:6379"}, e2ePrefix)
	if _, err := backend.Check(); err != nil {
		t.Skipf("Redis not available, skipping e2e: %v", err)
	}
	ctx := context.Background()
	if keys, _ := backend.Client().Keys(ctx, e2ePrefix+":*").Result(); len(keys) > 0 {
		backend.Client().Del(ctx, keys...)
	}

	node, blockSubmissions := startMockNode()
	defer node.Close()

	cfg := e2eConfig(node.URL)
	cfg.Proxy.VarDiff = VarDiffConfig{Enabled: true, InitialDifficulty: 1, MinDifficulty: 1, MaxDifficulty: 8, TargetShareTime: "1h", RetargetWindow: 2}
	cfg.BlockJournalPath = filepath.Join(t.TempDir(), "block-journal.jsonl")
	proxy := NewProxy(cfg, backend) // fetches template + starts stratum listener
	go proxy.Start()                // HTTP listener
	waitForPort(t, e2eHTTPAddr)
	waitForPort(t, e2eStratumAddr)

	// The test-miner uses the same library and epoch the pool verifies with.
	miner := etchash.New(func() *uint64 { f := e2eFBlock; return &f }(), nil)
	compute := func(nonce uint64) (nonceHex, mixHex string) {
		mix, _ := miner.Compute(1, common.HexToHash(e2eHeader), nonce)
		return fmt.Sprintf("0x%016x", nonce), strings.ToLower(mix.Hex())
	}

	// --- Ingress 1: HTTP getwork ---
	httpURL := "http://" + e2eHTTPAddr + "/" + e2eLogin + "/rig1"
	work := httpGetWork(t, httpURL)
	if len(work) < 3 || work[0] != e2eHeader {
		t.Fatalf("HTTP getwork returned unexpected work: %v", work)
	}
	nonceHex, mixHex := compute(0)
	if !httpSubmit(t, httpURL, nonceHex, e2eHeader, mixHex) {
		t.Fatal("HTTP getwork share was rejected")
	}
	t.Log("HTTP getwork share accepted")

	// --- Ingress 2: Stratum ---
	nonceHex, mixHex = compute(1) // a different nonce so it isn't a duplicate
	if !stratumMine(t, e2eStratumAddr, nonceHex, mixHex) {
		t.Fatal("Stratum share was rejected")
	}
	t.Log("Stratum share accepted")

	// --- Ingress 3: standard Ethereum Stratum ---
	if !standardStratumMine(t, e2eStratumAddr, e2eLogin) {
		t.Fatal("standard Stratum share was rejected")
	}

	t.Log("standard Stratum share accepted")

	// --- Ingress 4: actual compiled CPU miner ---
	minerPath := filepath.Join(t.TempDir(), "midnight-cpu-miner")
	build := exec.Command("go", "build", "-o", minerPath, "../cmd/midnight-cpu-miner")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build actual CPU miner: %v\n%s", err, output)
	}

	minerCtx, cancelMiner := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancelMiner()

	minerCmd := exec.CommandContext(minerCtx, minerPath)
	minerCmd.Env = append(os.Environ(),
		"MIDNIGHT_STRATUM_HOST=127.0.0.1",
		"MIDNIGHT_STRATUM_PORT="+strings.Split(e2eStratumAddr, ":")[1],
		"MIDNIGHT_WALLET="+e2eLogin+".rigcpu",
		"MIDNIGHT_PASSWORD=x",
		"MIDNIGHT_RPC="+node.URL,
	)
	minerOutput, minerErr := minerCmd.CombinedOutput()
	if !strings.Contains(string(minerOutput), "SHARE ACCEPTED by MIDNIGHT POOL") {
		t.Fatalf("actual CPU miner did not get an accepted share (err=%v):\n%s",
			minerErr, minerOutput)
	}
	t.Log("actual CPU miner share accepted")

	if got := blockSubmissions.Load(); got != 0 {
		t.Fatalf("mock node received %d block submissions; want zero", got)
	}

	// --- All six shares must have reached Redis ---
	stats, err := backend.GetMinerStats(e2eLogin, 30)
	if err != nil {
		t.Fatalf("GetMinerStats: %v", err)
	}
	if rs, _ := stats["roundShares"].(int64); rs != 6 {
		t.Fatalf("round shares in Redis = %v, want 6 (HTTP, legacy Stratum, three standard Stratum shares, actual CPU miner)", stats["roundShares"])
	}
}

func httpGetWork(t *testing.T, url string) []string {
	t.Helper()
	raw := httpRPC(t, url, "eth_getWork", []string{})
	var work []string
	if err := json.Unmarshal(raw, &work); err != nil {
		t.Fatalf("decode getWork result %s: %v", raw, err)
	}
	return work
}

func httpSubmit(t *testing.T, url, nonce, header, mix string) bool {
	t.Helper()
	raw := httpRPC(t, url, "eth_submitWork", []string{nonce, header, mix})
	var ok bool
	_ = json.Unmarshal(raw, &ok)
	return ok
}

func httpRPC(t *testing.T, url, method string, params interface{}) json.RawMessage {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", method, err)
	}
	defer resp.Body.Close()
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  interface{}     `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode %s response: %v", method, err)
	}
	if out.Error != nil {
		t.Fatalf("%s returned error: %v", method, out.Error)
	}
	return out.Result
}

func stratumMine(t *testing.T, addr, nonce, mix string) bool {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("stratum dial: %v", err)
	}
	defer conn.Close()
	br := bufio.NewReader(conn)

	call := func(id int, method string, params []string) json.RawMessage {
		req, _ := json.Marshal(map[string]interface{}{"id": id, "method": method, "params": params, "worker": "rig1"})
		conn.SetDeadline(time.Now().Add(60 * time.Second))
		if _, err := conn.Write(append(req, '\n')); err != nil {
			t.Fatalf("stratum write %s: %v", method, err)
		}
		line, err := br.ReadBytes('\n')
		if err != nil {
			t.Fatalf("stratum read %s: %v", method, err)
		}
		var out struct {
			Result json.RawMessage `json:"result"`
			Error  interface{}     `json:"error"`
		}
		_ = json.Unmarshal(line, &out)
		if out.Error != nil {
			t.Fatalf("stratum %s error: %v", method, out.Error)
		}
		return out.Result
	}

	var loggedIn bool
	_ = json.Unmarshal(call(1, "eth_submitLogin", []string{e2eLogin, "x"}), &loggedIn)
	if !loggedIn {
		t.Fatal("stratum login failed")
	}
	work := call(2, "eth_getWork", nil)
	var w []string
	if err := json.Unmarshal(work, &w); err != nil || len(w) < 3 || w[0] != e2eHeader {
		t.Fatalf("stratum getWork unexpected: %s", work)
	}
	var ok bool
	_ = json.Unmarshal(call(3, "eth_submitWork", []string{nonce, e2eHeader, mix}), &ok)
	return ok
}

// standardStratumMine exercises subscribe -> authorize -> difficulty/job
// notifications -> mining.submit using the server-issued extranonce.
func standardStratumMine(t *testing.T, addr, login string) bool {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("standard Stratum dial: %v", err)
	}
	defer conn.Close()
	br := bufio.NewReader(conn)

	type message struct {
		ID     json.RawMessage   `json:"id"`
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
		Result json.RawMessage   `json:"result"`
		Error  interface{}       `json:"error"`
	}
	readMessage := func(method string, id int) message {
		t.Helper()
		_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
		line, err := br.ReadBytes('\n')
		if err != nil {
			t.Fatalf("standard Stratum read %s: %v", method, err)
		}
		var out message
		if err := json.Unmarshal(line, &out); err != nil {
			t.Fatalf("decode standard Stratum %s response %q: %v", method, line, err)
		}
		if out.Error != nil {
			t.Fatalf("standard Stratum %s returned error: %v", method, out.Error)
		}
		return out
	}
	call := func(id int, method string, params []string) message {
		t.Helper()
		req, _ := json.Marshal(map[string]interface{}{
			"jsonrpc": "2.0", "id": id, "method": method, "params": params,
		})
		if _, err := conn.Write(append(req, '\n')); err != nil {
			t.Fatalf("standard Stratum write %s: %v", method, err)
		}
		return readMessage(method, id)
	}

	subscription := call(1, "mining.subscribe", nil)
	var subscriptionResult []json.RawMessage
	if err := json.Unmarshal(subscription.Result, &subscriptionResult); err != nil || len(subscriptionResult) != 2 {
		t.Fatalf("unexpected standard Stratum subscription result: %s", subscription.Result)
	}
	var extraNonce string
	if err := json.Unmarshal(subscriptionResult[1], &extraNonce); err != nil || len(extraNonce) != 6 {
		t.Fatalf("invalid standard Stratum extranonce: %s", subscriptionResult[1])
	}

	authorization := call(2, "mining.authorize", []string{login + ".rig2", "x"})
	var authorized bool
	if err := json.Unmarshal(authorization.Result, &authorized); err != nil || !authorized {
		t.Fatalf("standard Stratum authorization failed: %s", authorization.Result)
	}
	initialDifficulty := readMessage("mining.set_difficulty", 0)
	if initialDifficulty.Method != "mining.set_difficulty" || len(initialDifficulty.Params) != 1 {
		t.Fatalf("unexpected initial difficulty: %+v", initialDifficulty)
	}
	var initialDiff float64
	if err := json.Unmarshal(initialDifficulty.Params[0], &initialDiff); err != nil || initialDiff != 1 {
		t.Fatalf("initial difficulty = %v, want 1", initialDifficulty.Params)
	}
	notify := readMessage("mining.notify", 0)
	if notify.Method != "mining.notify" || len(notify.Params) != 5 {
		t.Fatalf("unexpected standard Stratum job notification: method=%s params=%v", notify.Method, notify.Params)
	}
	var jobID string
	if err := json.Unmarshal(notify.Params[0], &jobID); err != nil {
		t.Fatalf("decode standard Stratum job ID: %v", err)
	}
	for i := 0; i < 3; i++ {
		minerNonce := fmt.Sprintf("%010x", i+1)
		submission := call(3+i, "mining.submit", []string{login + ".rig2", jobID, minerNonce})
		var accepted bool
		if err := json.Unmarshal(submission.Result, &accepted); err != nil {
			t.Fatalf("decode standard Stratum submit result %s: %v", submission.Result, err)
		}
		if !accepted {
			t.Fatalf("Standard Stratum share %d rejected", i+1)
		}
	}

	retarget := readMessage("mining.set_difficulty", 0)
	if retarget.Method != "mining.set_difficulty" || len(retarget.Params) != 1 {
		t.Fatalf("missing retarget difficulty: %+v", retarget)
	}
	var retargetDiff float64
	if err := json.Unmarshal(retarget.Params[0], &retargetDiff); err != nil || retargetDiff != 2 {
		t.Fatalf("retarget difficulty = %v, want 2", retarget.Params)
	}

	replacement := readMessage("mining.notify", 0)
	if replacement.Method != "mining.notify" || len(replacement.Params) != 5 {
		t.Fatalf("missing replacement job: %+v", replacement)
	}
	var replacementJobID string
	if err := json.Unmarshal(replacement.Params[0], &replacementJobID); err != nil {
		t.Fatalf("decode replacement job ID: %v", err)
	}
	if replacementJobID == jobID {
		t.Fatal("retarget did not issue a new job ID")
	}
	return true
}
