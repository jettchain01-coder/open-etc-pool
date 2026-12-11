package proxy

import (
	"bytes"
	"encoding/json"
	"net"
	"testing"
)

func TestNiceHashSubscribe(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	var out bytes.Buffer
	cs := &niceHashSession{
		conn:           server,
		enc:            json.NewEncoder(&out),
		extranonce:     "a1b2c3",
		subscriptionID: "test-session",
		jobs:           make(map[string]niceHashJob),
	}
	req := &niceHashRequest{ID: json.RawMessage("1"), Method: "mining.subscribe"}
	if err := (&ProxyServer{}).handleNiceHashRequest(cs, req); err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	var response niceHashResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("invalid response: %v", err)
	}
	if response.JSONRPC != "2.0" || string(response.ID) != "1" || response.Error != nil {
		t.Fatalf("unexpected response: %+v", response)
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if !cs.subscribed || cs.authorized {
		t.Fatalf("unexpected session state: subscribed=%v authorized=%v", cs.subscribed, cs.authorized)
	}
}

func TestNiceHashParams(t *testing.T) {
	req := &niceHashRequest{Params: []json.RawMessage{json.RawMessage(`"wallet.worker"`), json.RawMessage(`"job-1"`)}}
	params, err := niceHashParams(req)
	if err != nil {
		t.Fatalf("parameter parsing failed: %v", err)
	}
	if len(params) != 2 || params[0] != "wallet.worker" || params[1] != "job-1" {
		t.Fatalf("unexpected parameters: %#v", params)
	}
}

func TestNiceHashParamsRejectsNonString(t *testing.T) {
	req := &niceHashRequest{Params: []json.RawMessage{json.RawMessage(`123`)}}
	if _, err := niceHashParams(req); err == nil {
		t.Fatal("expected non-string parameter to be rejected")
	}
}
