package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/etclabscore/open-etc-pool/rpc"
)

type retentionMockState struct {
	mu     sync.Mutex
	height uint64
}

func newRetentionMock(t *testing.T, name string, state *retentionMockState) *rpc.RPCClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		state.mu.Lock()
		height := state.height
		state.mu.Unlock()

		var result interface{}
		switch req.Method {
		case "eth_getBlockByNumber":
			result = map[string]string{
				"number":     fmt.Sprintf("0x%x", height),
				"difficulty": "0x1",
			}
		case "eth_getWork":
			header := fmt.Sprintf("0x%064x", height)
			seed := fmt.Sprintf("0x%064x", height+1000)
			target := "0x" + fmt.Sprintf("%064x", 1)
			result = []string{header, seed, target, fmt.Sprintf("0x%x", height)}
		default:
			http.Error(w, "unexpected method", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      0,
			"result":  result,
		})
	}))
	t.Cleanup(server.Close)
	return rpc.NewRPCClient(name, server.URL, "5s")
}

func TestFetchBlockTemplateRetainsRecentHeaders(t *testing.T) {
	firstState := &retentionMockState{height: 100}
	secondState := &retentionMockState{height: 103}

	first := newRetentionMock(t, "first", firstState)
	second := newRetentionMock(t, "second", secondState)

	s := &ProxyServer{
		config:    &Config{Proxy: Proxy{Difficulty: 1}},
		upstreams: []*rpc.RPCClient{first, second},
	}
	atomic.StoreInt32(&s.upstream, 0)

	for height := uint64(100); height <= 103; height++ {
		firstState.mu.Lock()
		firstState.height = height
		firstState.mu.Unlock()

		s.fetchBlockTemplate()
		template := s.currentBlockTemplate()
		if template == nil {
			t.Fatalf("no template at height %d", height)
		}
		if template.Height != height {
			t.Fatalf("template height = %d, want %d", template.Height, height)
		}
	}

	template := s.currentBlockTemplate()
	for _, height := range []uint64{101, 102, 103} {
		header := fmt.Sprintf("0x%064x", height)
		if _, ok := template.headers[header]; !ok {
			t.Errorf("expected header at height %d to be retained", height)
		}
	}
	oldHeader := fmt.Sprintf("0x%064x", 100)
	if _, ok := template.headers[oldHeader]; ok {
		t.Errorf("header at height 100 was retained at height 103; want it discarded")
	}

	atomic.StoreInt32(&s.upstream, 1)
	s.fetchBlockTemplate()
	template = s.currentBlockTemplate()
	if template == nil || template.upstream != second {
		t.Fatal("template did not switch to the second upstream")
	}
	if len(template.headers) != 1 {
		t.Fatalf("after upstream switch, retained %d headers; want only the new header", len(template.headers))
	}
	if _, ok := template.headers[fmt.Sprintf("0x%064x", 103)]; !ok {
		t.Fatal("new upstream's current header is missing")
	}
}
