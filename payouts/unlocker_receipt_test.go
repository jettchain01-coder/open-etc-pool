package payouts

import (
	"errors"
	"math/big"
	"testing"

	"github.com/etclabscore/open-etc-pool/rpc"
)

type receiptTestRPC struct {
	receipt *rpc.TxReceipt
	err     error
}

func (f receiptTestRPC) GetPendingBlock() (*rpc.GetBlockReplyPart, error) {
	return nil, errors.New("unused")
}
func (f receiptTestRPC) GetBlockByHeight(int64) (*rpc.GetBlockReply, error) {
	return nil, errors.New("unused")
}
func (f receiptTestRPC) GetUncleByBlockNumberAndIndex(int64, int) (*rpc.GetBlockReply, error) {
	return nil, errors.New("unused")
}
func (f receiptTestRPC) GetTxReceipt(string) (*rpc.TxReceipt, error) { return f.receipt, f.err }

func TestGetExtraRewardForTxRequiresCanonicalReceipt(t *testing.T) {
	block := &rpc.GetBlockReply{
		Hash: "0xblock", Number: "0x10",
		Transactions: []rpc.Tx{{Hash: "0xtx", GasPrice: "0x2"}},
	}
	tests := []struct {
		name    string
		receipt *rpc.TxReceipt
		wantErr bool
	}{
		{name: "missing receipt", receipt: nil, wantErr: true},
		{name: "wrong block", receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xother", BlockNumber: "0x10", GasUsed: "0x5"}, wantErr: true},
		{name: "malformed gas", receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x10", GasUsed: "not-hex"}, wantErr: true},
		{name: "valid failed tx still pays gas", receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x10", GasUsed: "0x5", Status: "0x0"}, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &BlockUnlocker{rpc: receiptTestRPC{receipt: tt.receipt}}
			got, err := u.getExtraRewardForTx(block)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got.Cmp(big.NewInt(10)) != 0 {
				t.Fatalf("fee = %s, want 10", got)
			}
		})
	}
}
