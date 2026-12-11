package rpc

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRPCRejectsHTTPErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":0,"result":["0x01","0x02","0x03"]}`))
	}))
	defer srv.Close()

	if _, err := NewRPCClient("http-error", srv.URL, "5s").GetWork(); err == nil {
		t.Fatal("expected HTTP 500 response to be rejected")
	}
}

func TestRPCRejectsInvalidResponseID(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"mismatched ID", `{"jsonrpc":"2.0","id":99,"result":"0x3d"}`},
		{"missing ID", `{"jsonrpc":"2.0","result":"0x3d"}`},
		{"null ID", `{"jsonrpc":"2.0","id":null,"result":"0x3d"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := mockNode(t, tt.body)
			if _, err := c.GetChainID(); err == nil {
				t.Fatal("expected invalid response ID to be rejected")
			}
		})
	}
}

func TestRPCAcceptsMatchingResponseID(t *testing.T) {
	c := mockNode(t, `{"jsonrpc":"2.0","id":0,"result":"0x3d"}`)
	id, err := c.GetChainID()
	if err != nil {
		t.Fatalf("matching response ID rejected: %v", err)
	}
	if id != 61 {
		t.Fatalf("chain ID = %d, want 61", id)
	}
}

func TestMiningWorkRejectsInvalidFields(t *testing.T) {
	tests := []struct {
		name string
		work string
	}{
		{"empty header", fmt.Sprintf("[\"\",\"0x%064x\",\"0x%064x\"]", 1, 2)},
		{"empty seed", fmt.Sprintf("[\"0x%064x\",\"\",\"0x%064x\"]", 1, 2)},
		{"empty target", fmt.Sprintf("[\"0x%064x\",\"0x%064x\",\"\"]", 1, 2)},
		{"malformed header", fmt.Sprintf("[\"0xzz\",\"0x%064x\",\"0x%064x\"]", 1, 2)},
		{"short work", "[\"0x01\",\"0x02\"]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Method string `json:"method"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Errorf("decode request: %v", err)
					return
				}

				w.Header().Set("Content-Type", "application/json")
				switch req.Method {
				case "eth_getWork":
					fmt.Fprintf(w, "{\"jsonrpc\":\"2.0\",\"id\":0,\"result\":%s}", tt.work)
				case "eth_getBlockByNumber":
					fmt.Fprint(w, "{\"jsonrpc\":\"2.0\",\"id\":0,\"result\":{\"number\":\"0x1\",\"difficulty\":\"0x2\"}}")
				default:
					t.Errorf("unexpected RPC method: %s", req.Method)
				}
			}))
			defer srv.Close()

			c := NewRPCClient("invalid-work", srv.URL, "5s")
			if c.Check() {
				t.Fatal("invalid mining work passed Check()")
			}
		})
	}
}
