package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/etclabscore/go-etchash"
	"github.com/ethereum/go-ethereum/common"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/etclabscore/open-etc-pool/metrics"
	"github.com/etclabscore/open-etc-pool/storage"
)

// These tests drive processShare through each outcome and assert the Prometheus
// counters move by exactly one. They need the Redis service (they skip without
// it). Counters are global, so the assertions use before/after deltas.
//
// The mock reports height 8: it stays in Etchash epoch 0 (small, fast cache),
// but avoids checkPoWExist's height-8 sweep underflowing at tiny heights, which
// would otherwise drop the entry and hide duplicates.

const metricsHeight = uint64(8)

func shareCount(status string) float64 {
	return testutil.ToFloat64(metrics.ShareOutcomes.WithLabelValues(status))
}

func assertShareDelta(t *testing.T, status string, want float64, fn func()) {
	t.Helper()
	before := shareCount(status)
	fn()
	if got := shareCount(status) - before; got != want {
		t.Fatalf("shares{status=%q} delta = %v, want %v", status, got, want)
	}
}

func flushKeys(b *storage.RedisClient, prefix string) {
	ctx := context.Background()
	if keys, _ := b.Client().Keys(ctx, prefix+":*").Result(); len(keys) > 0 {
		b.Client().Del(ctx, keys...)
	}
}

func mineShare(t *testing.T, nonce uint64) (nonceHex, mixHex string) {
	t.Helper()
	m := etchash.New(func() *uint64 { f := e2eFBlock; return &f }(), nil)
	mix, _ := m.Compute(metricsHeight, common.HexToHash(e2eHeader), nonce)
	return fmt.Sprintf("0x%016x", nonce), strings.ToLower(mix.Hex())
}

// startMetricsMock serves fixed work at height 8 with the given getWork target.
// A huge target (e2eWorkTarget) yields shares only; a tiny difficulty (0xff..ff
// target) makes a valid share also a valid block.
func startMetricsMock(target string, submitMode ...string) *httptest.Server {
	return startMetricsMockWithHook(target, nil, submitMode...)
}

func startMetricsMockWithHook(target string, onSubmit func(), submitMode ...string) *httptest.Server {
	mode := "accepted"
	if len(submitMode) > 0 {
		mode = submitMode[0]
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)

		if req.Method == "eth_submitWork" && onSubmit != nil {
			onSubmit()
		}

		if req.Method == "eth_submitWork" && mode == "error" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"id":      0,
				"jsonrpc": "2.0",
				"error": map[string]interface{}{
					"code":    -32000,
					"message": "mock submit failure",
				},
			})
			return
		}

		var result interface{}
		switch req.Method {
		case "eth_getWork":
			result = []string{e2eHeader, e2eSeed, target}
		case "eth_getBlockByNumber":
			result = map[string]string{"number": "0x8", "difficulty": "0x1"}
		case "eth_submitWork":
			result = mode != "rejected"
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"id": 0, "jsonrpc": "2.0", "result": result})
	}))
}
func newMetricsProxy(t *testing.T, coin, target string, submitMode ...string) (*ProxyServer, *BlockTemplate) {
	return newMetricsProxyWithHook(t, coin, target, nil, submitMode...)
}

func newMetricsProxyWithHook(t *testing.T, coin, target string, onSubmit func(), submitMode ...string) (*ProxyServer, *BlockTemplate) {
	t.Helper()
	backend := storage.NewRedisClient(&storage.Config{Endpoint: "127.0.0.1:6379"}, coin)
	if _, err := backend.Check(); err != nil {
		t.Skipf("Redis not available, skipping: %v", err)
	}
	flushKeys(backend, coin)

	node := startMetricsMockWithHook(target, onSubmit, submitMode...)
	t.Cleanup(node.Close)

	cfg := e2eConfig(node.URL)
	cfg.BlockJournalPath = filepath.Join(t.TempDir(), "block-journal.jsonl")
	cfg.Coin = coin
	cfg.Proxy.Stratum.Enabled = false // no listeners needed; call processShare directly
	proxy := NewProxy(cfg, backend)
	tpl := proxy.currentBlockTemplate()
	if tpl == nil || tpl.Header != e2eHeader {
		t.Fatalf("unexpected block template: %+v", tpl)
	}
	return proxy, tpl
}

func TestShareOutcomeMetrics(t *testing.T) {
	proxy, tpl := newMetricsProxy(t, "testmetrics", e2eWorkTarget)
	const ip = "127.0.0.1"

	// Valid share.
	n0, m0 := mineShare(t, 0)
	assertShareDelta(t, metrics.ShareValid, 1, func() {
		proxy.processShare(e2eLogin, "rig1", ip, tpl, []string{n0, e2eHeader, m0})
	})

	// Duplicate — the same nonce again.
	assertShareDelta(t, metrics.ShareDuplicate, 1, func() {
		proxy.processShare(e2eLogin, "rig1", ip, tpl, []string{n0, e2eHeader, m0})
	})

	// Stale — a header the template doesn't know.
	n1, m1 := mineShare(t, 1)
	otherHeader := "0x" + strings.Repeat("cd", 32)
	assertShareDelta(t, metrics.ShareStale, 1, func() {
		proxy.processShare(e2eLogin, "rig1", ip, tpl, []string{n1, otherHeader, m1})
	})

	// Invalid — right header, wrong mix digest.
	zeroMix := "0x" + strings.Repeat("00", 32)
	assertShareDelta(t, metrics.ShareInvalid, 1, func() {
		proxy.processShare(e2eLogin, "rig1", ip, tpl, []string{"0x0000000000000009", e2eHeader, zeroMix})
	})
}

func TestBlockFoundMetrics(t *testing.T) {
	easyTarget := "0x" + strings.Repeat("f", 64) // network difficulty ~1
	proxy, tpl := newMetricsProxy(t, "testmetricsblk", easyTarget)

	beforeBlocks := testutil.ToFloat64(metrics.BlocksFound)
	beforeAccepted := testutil.ToFloat64(metrics.BlockSubmissions.WithLabelValues(metrics.SubmitAccepted))

	n0, m0 := mineShare(t, 0)
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, []string{n0, e2eHeader, m0})
	if exist || !valid {
		t.Fatalf("processShare = (exist=%v, valid=%v), want (false, true)", exist, valid)
	}
	if got := testutil.ToFloat64(metrics.BlocksFound) - beforeBlocks; got != 1 {
		t.Fatalf("blocks_found delta = %v, want 1", got)
	}
	if got := testutil.ToFloat64(metrics.BlockSubmissions.WithLabelValues(metrics.SubmitAccepted)) - beforeAccepted; got != 1 {
		t.Fatalf("block_submissions{accepted} delta = %v, want 1", got)
	}
}

func assertFailedBlockSubmissionCreditsShare(t *testing.T, coin, mode, status string) {
	t.Helper()

	easyTarget := "0x" + strings.Repeat("f", 64)
	proxy, tpl := newMetricsProxy(t, coin, easyTarget, mode)

	beforeValid := shareCount(metrics.ShareValid)
	beforeSubmission := testutil.ToFloat64(metrics.BlockSubmissions.WithLabelValues(status))

	nonce, mix := mineShare(t, 0)
	exist, valid := proxy.processShare(
		e2eLogin, "rig1", "127.0.0.1", tpl,
		[]string{nonce, e2eHeader, mix},
	)

	wantValid := mode == "rejected"
	if exist || valid != wantValid {
		t.Fatalf("processShare = (exist=%v, valid=%v), want (false, %v)", exist, valid, wantValid)
	}
	wantValidDelta := float64(0)
	if wantValid {
		wantValidDelta = 1
	}
	if got := shareCount(metrics.ShareValid) - beforeValid; got != wantValidDelta {
		t.Fatalf("valid share counter delta = %v, want %v", got, wantValidDelta)
	}

	if got := testutil.ToFloat64(metrics.BlockSubmissions.WithLabelValues(status)) - beforeSubmission; got != 1 {
		t.Fatalf("block submission %q counter delta = %v, want 1", status, got)
	}

	credited, err := proxy.backend.Client().HGet(
		context.Background(), coin+":shares:roundCurrent", e2eLogin,
	).Int64()
	if wantValid {
		if err != nil || credited != 1 {
			t.Fatalf("credited round shares = %d, err=%v; want 1", credited, err)
		}
	} else if err == nil || credited != 0 {
		t.Fatalf("ambiguous submission must not enter round accounting: shares=%d err=%v", credited, err)
	}
}

func TestRejectedBlockSubmissionStillCreditsShare(t *testing.T) {
	assertFailedBlockSubmissionCreditsShare(
		t, "testmetricsreject", "rejected", metrics.SubmitRejected,
	)
}

func TestAmbiguousBlockSubmissionIsNotCreditedAsShare(t *testing.T) {
	assertFailedBlockSubmissionCreditsShare(
		t, "testmetricserror", "error", metrics.SubmitError,
	)
}

func TestRejectedBlockJournalFailureFailsClosed(t *testing.T) {
	const coin = "testrejectjournalfailure"
	var proxy *ProxyServer

	onSubmit := func() {
		if proxy == nil || proxy.blockJournal == nil || proxy.blockJournal.file == nil {
			panic("block journal was not initialized before submission")
		}
		if err := proxy.blockJournal.file.Close(); err != nil {
			panic(err)
		}
	}

	easyTarget := "0x" + strings.Repeat("f", 64)
	proxy, tpl := newMetricsProxyWithHook(t, coin, easyTarget, onSubmit, "rejected")

	beforeValid := shareCount(metrics.ShareValid)
	beforeBackendError := shareCount(metrics.ShareBackendError)
	beforeRejected := testutil.ToFloat64(metrics.BlockSubmissions.WithLabelValues(metrics.SubmitRejected))

	nonce, mix := mineShare(t, 23)
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, []string{nonce, e2eHeader, mix})
	if exist || valid {
		t.Fatalf("processShare = (%v, %v), want (false, false)", exist, valid)
	}
	if got := shareCount(metrics.ShareValid) - beforeValid; got != 0 {
		t.Fatalf("valid share delta = %v, want 0", got)
	}
	if got := shareCount(metrics.ShareBackendError) - beforeBackendError; got != 1 {
		t.Fatalf("backend error delta = %v, want 1", got)
	}
	if got := testutil.ToFloat64(metrics.BlockSubmissions.WithLabelValues(metrics.SubmitRejected)) - beforeRejected; got != 1 {
		t.Fatalf("rejected submission delta = %v, want 1", got)
	}
	if !proxy.blockRecoveryBlocked.Load() {
		t.Fatal("recovery lock was not activated after rejected-state journal failure")
	}

	_, err := proxy.backend.Client().HGet(context.Background(), coin+":shares:roundCurrent", e2eLogin).Int64()
	if err == nil {
		t.Fatal("share was incorrectly credited to roundCurrent")
	}
}

func TestShareBackendFailureIsRejected(t *testing.T) {
	proxy, tpl := newMetricsProxy(t, "testbackendfail", e2eWorkTarget)
	proxy.backend = storage.NewRedisClient(&storage.Config{Endpoint: "127.0.0.1:1"}, "testbackendfail")

	before := shareCount(metrics.ShareBackendError)
	nonce, mix := mineShare(t, 20)
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, []string{nonce, e2eHeader, mix})

	if exist || valid {
		t.Fatalf("processShare = (%v, %v), want (false, false)", exist, valid)
	}
	if got := shareCount(metrics.ShareBackendError) - before; got != 1 {
		t.Fatalf("backend error delta = %v, want 1", got)
	}
}

func TestAcceptedBlockBackendFailureIsNotCounted(t *testing.T) {
	easyTarget := "0x" + strings.Repeat("f", 64)
	proxy, tpl := newMetricsProxy(t, "testblockbackendfail", easyTarget)
	proxy.backend = storage.NewRedisClient(&storage.Config{Endpoint: "127.0.0.1:1"}, "testblockbackendfail")

	beforeErrors := shareCount(metrics.ShareBackendError)
	beforeBlocks := testutil.ToFloat64(metrics.BlocksFound)

	nonce, mix := mineShare(t, 21)
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, []string{nonce, e2eHeader, mix})

	if exist || valid {
		t.Fatalf("processShare = (%v, %v), want (false, false)", exist, valid)
	}
	if got := shareCount(metrics.ShareBackendError) - beforeErrors; got != 1 {
		t.Fatalf("backend error delta = %v, want 1", got)
	}
	if got := testutil.ToFloat64(metrics.BlocksFound) - beforeBlocks; got != 0 {
		t.Fatalf("blocks found delta = %v, want 0", got)
	}
}

func TestRecoveryLockRejectsShareWithoutCredit(t *testing.T) {
	const coin = "testrecoverylock"
	proxy, tpl := newMetricsProxy(t, coin, e2eWorkTarget)
	proxy.blockRecoveryBlocked.Store(true)
	beforeErrors := shareCount(metrics.ShareBackendError)
	beforeValid := shareCount(metrics.ShareValid)
	nonce, mix := mineShare(t, 22)
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, []string{nonce, e2eHeader, mix})
	if exist || valid {
		t.Fatalf("processShare = (%v, %v), want (false, false)", exist, valid)
	}
	if got := shareCount(metrics.ShareBackendError) - beforeErrors; got != 1 {
		t.Fatalf("backend error delta = %v, want 1", got)
	}
	if got := shareCount(metrics.ShareValid) - beforeValid; got != 0 {
		t.Fatalf("valid share delta = %v, want 0", got)
	}
	_, err := proxy.backend.Client().HGet(context.Background(), coin+":shares:roundCurrent", e2eLogin).Int64()
	if err == nil {
		t.Fatal("recovery-locked share was incorrectly credited")
	}
}

func failAccountedAppend(proxy *ProxyServer) {
	proxy.blockJournal.appendHook = func(record blockJournalRecord) error {
		if record.State == blockStateAccounted {
			return fmt.Errorf("injected accounted append failure")
		}
		return nil
	}
}

func TestAcceptedBlockFinalizationJournalFailureFailsClosed(t *testing.T) {
	proxy, tpl := newMetricsProxy(t, "testacceptedfinalize", "0x"+strings.Repeat("f", 64))
	failAccountedAppend(proxy)
	beforeErrors := shareCount(metrics.ShareBackendError)
	beforeValid := shareCount(metrics.ShareValid)
	nonce, mix := mineShare(t, 23)
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, []string{nonce, e2eHeader, mix})
	if exist || valid {
		t.Fatalf("processShare = (%v, %v), want (false, false)", exist, valid)
	}
	if got := shareCount(metrics.ShareBackendError) - beforeErrors; got != 1 {
		t.Fatalf("backend error delta = %v, want 1", got)
	}
	if got := shareCount(metrics.ShareValid) - beforeValid; got != 0 {
		t.Fatalf("valid share delta = %v, want 0", got)
	}
	if !proxy.blockRecoveryBlocked.Load() {
		t.Fatal("recovery lock was not set")
	}
}

func TestDuplicateBlockFinalizationJournalFailureFailsClosed(t *testing.T) {
	proxy, tpl := newMetricsProxy(t, "testduplicatefinalize", "0x"+strings.Repeat("f", 64))
	nonce, mix := mineShare(t, 24)
	params := []string{nonce, e2eHeader, mix}
	exist, valid := proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, params)
	if exist || !valid {
		t.Fatalf("initial processShare = (%v, %v), want (false, true)", exist, valid)
	}
	failAccountedAppend(proxy)
	beforeErrors := shareCount(metrics.ShareBackendError)
	beforeDuplicates := shareCount(metrics.ShareDuplicate)
	exist, valid = proxy.processShare(e2eLogin, "rig1", "127.0.0.1", tpl, params)
	if exist || valid {
		t.Fatalf("duplicate processShare = (%v, %v), want (false, false)", exist, valid)
	}
	if got := shareCount(metrics.ShareBackendError) - beforeErrors; got != 1 {
		t.Fatalf("backend error delta = %v, want 1", got)
	}
	if got := shareCount(metrics.ShareDuplicate) - beforeDuplicates; got != 0 {
		t.Fatalf("duplicate share delta = %v, want 0", got)
	}
	if !proxy.blockRecoveryBlocked.Load() {
		t.Fatal("recovery lock was not set")
	}
}
