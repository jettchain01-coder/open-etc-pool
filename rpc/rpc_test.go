package rpc

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// mockNode returns an RPCClient pointed at a server that always replies with the
// given JSON-RPC body.
func mockNode(t *testing.T, body string) *RPCClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewRPCClient("test", srv.URL, "5s")
}

// A node reply with a null result must return an error, not panic on the nil
// *json.RawMessage dereference (an unrecovered panic would kill the pool).
func TestNullResultReturnsErrorNotPanic(t *testing.T) {
	const nullResult = `{"jsonrpc":"2.0","id":0,"result":null}`

	if _, err := mockNode(t, nullResult).GetWork(); err == nil {
		t.Error("GetWork: expected an error for a null result")
	}
	if _, err := mockNode(t, nullResult).SubmitBlock([]string{"0x0", "0x0", "0x0"}); err == nil {
		t.Error("SubmitBlock: expected an error for a null result")
	}
	if _, err := mockNode(t, nullResult).GetBalance("0x0"); err == nil {
		t.Error("GetBalance: expected an error for a null result")
	}
	if _, err := mockNode(t, nullResult).GetPeerCount(); err == nil {
		t.Error("GetPeerCount: expected an error for a null result")
	}
	if _, err := mockNode(t, nullResult).SendTransaction("0x0", "0x1", "", "", "0x0", true); err == nil {
		t.Error("SendTransaction: expected an error for a null result")
	}
}

// An error object without a string "message" field must not panic the type
// assertion in doPost.
func TestErrorWithoutMessageReturnsErrorNotPanic(t *testing.T) {
	c := mockNode(t, `{"jsonrpc":"2.0","id":0,"error":{"code":-1}}`)
	if _, err := c.GetWork(); err == nil {
		t.Error("expected an error for a node error reply without a message")
	}
}

// A whole-body JSON null response is valid JSON that decodes to a nil struct;
// it must return an error, not panic dereferencing it in doPost.
func TestNullBodyReturnsErrorNotPanic(t *testing.T) {
	c := mockNode(t, `null`)
	if _, err := c.GetWork(); err == nil {
		t.Fatal("expected an error for a null response body")
	}
}

func TestGetBlockNumber(t *testing.T) {
	tests := []struct {
		name    string
		reply   string
		want    uint64
		wantErr bool
	}{
		{"valid height", `{"jsonrpc":"2.0","id":0,"result":"0x2a"}`, 42, false},
		{"zero height", `{"jsonrpc":"2.0","id":0,"result":"0x0"}`, 0, false},
		{"null result", `{"jsonrpc":"2.0","id":0,"result":null}`, 0, true},
		{"malformed quantity", `{"jsonrpc":"2.0","id":0,"result":"not-hex"}`, 0, true},
		{"missing prefix", `{"jsonrpc":"2.0","id":0,"result":"2a"}`, 0, true},
		{"empty quantity", `{"jsonrpc":"2.0","id":0,"result":"0x"}`, 0, true},
		{"RPC error", `{"jsonrpc":"2.0","id":0,"error":{"code":-1,"message":"unavailable"}}`, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mockNode(t, tt.reply).GetBlockNumber()
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetBlockNumber() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Fatalf("GetBlockNumber() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGetTxCount(t *testing.T) {
	c := mockNode(t, `{"jsonrpc":"2.0","id":0,"result":"0x2a"}`)
	n, err := c.GetTxCount("0x0", "pending")
	if err != nil {
		t.Fatalf("GetTxCount: %v", err)
	}
	if n != 42 {
		t.Fatalf("nonce = %d, want 42", n)
	}
}

func TestGetWorkValid(t *testing.T) {
	c := mockNode(t, `{"jsonrpc":"2.0","id":0,"result":["0x1111111111111111111111111111111111111111111111111111111111111111","0x2222222222222222222222222222222222222222222222222222222222222222","0x3333333333333333333333333333333333333333333333333333333333333333"]}`)
	work, err := c.GetWork()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(work) != 3 || work[0] != "0x1111111111111111111111111111111111111111111111111111111111111111" {
		t.Fatalf("unexpected work: %v", work)
	}
}

// TestVerifyNetwork checks the expected Ethereum Classic network identities.
func TestVerifyNetwork(t *testing.T) {
	tests := []struct {
		name    string
		network string
		reply   string
		wantErr bool
	}{
		{"ETC Mainnet", "classic", `{"jsonrpc":"2.0","id":0,"result":"0x3d"}`, false},
		{"Mordor", "mordor", `{"jsonrpc":"2.0","id":0,"result":"0x3f"}`, false},
		{"Wrong chain", "classic", `{"jsonrpc":"2.0","id":0,"result":"0x1"}`, true},
		{"Unknown network", "unknown", `{"jsonrpc":"2.0","id":0,"result":"0x3d"}`, true},
		{"Null chain ID", "classic", `{"jsonrpc":"2.0","id":0,"result":null}`, true},
		{"Malformed chain ID", "classic", `{"jsonrpc":"2.0","id":0,"result":"not-hex"}`, true},
		{"RPC error", "classic", `{"jsonrpc":"2.0","id":0,"error":{"code":-1,"message":"unavailable"}}`, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := mockNode(t, tt.reply).VerifyNetwork(tt.network)
			if (err != nil) != tt.wantErr {
				t.Fatalf("VerifyNetwork() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestTxReceiptOutcome(t *testing.T) {
	tests := []struct {
		name    string
		receipt *TxReceipt
		want    TxReceiptOutcome
	}{
		{"nil receipt", nil, TxReceiptUnknown},
		{"successful receipt", &TxReceipt{
			TxHash: "0xtx", BlockHash: "0xblock",
			BlockNumber: "0x10", Status: "0x1",
		}, TxReceiptSucceeded},
		{"reverted receipt", &TxReceipt{
			TxHash: "0xtx", BlockHash: "0xblock",
			BlockNumber: "0x10", Status: "0x0",
		}, TxReceiptFailed},
		{"missing status", &TxReceipt{
			TxHash: "0xtx", BlockHash: "0xblock",
			BlockNumber: "0x10",
		}, TxReceiptUnknown},
		{"missing transaction hash", &TxReceipt{
			BlockHash: "0xblock", BlockNumber: "0x10", Status: "0x1",
		}, TxReceiptUnknown},
		{"missing block hash", &TxReceipt{
			TxHash: "0xtx", BlockNumber: "0x10", Status: "0x1",
		}, TxReceiptUnknown},
		{"missing block number", &TxReceipt{
			TxHash: "0xtx", BlockHash: "0xblock", Status: "0x1",
		}, TxReceiptUnknown},
		{"unknown status", &TxReceipt{
			TxHash: "0xtx", BlockHash: "0xblock",
			BlockNumber: "0x10", Status: "pending",
		}, TxReceiptUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.receipt.Outcome(); got != tt.want {
				t.Fatalf("Outcome() = %v, want %v", got, tt.want)
			}
		})
	}
}
