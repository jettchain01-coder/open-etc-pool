package payouts

import (
	"errors"
	"testing"

	"github.com/etclabscore/open-etc-pool/rpc"
)

func TestFinalizedPayoutOutcome(t *testing.T) {
	depth := int64(12)
	tests := []struct {
		name       string
		receipt    *rpc.TxReceipt
		head       uint64
		block      *rpc.GetBlockReply
		receiptErr error
		headErr    error
		blockErr   error
		want       rpc.TxReceiptOutcome
		finalized  bool
		wantErr    bool
	}{
		{
			name:    "successful receipt at twelve confirmations",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x64", Status: "0x1"},
			head:    111, block: &rpc.GetBlockReply{Number: "0x64", Hash: "0xblock"},
			want: rpc.TxReceiptSucceeded, finalized: true,
		},
		{
			name:    "only eleven confirmations",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x64", Status: "0x1"},
			head:    110, block: &rpc.GetBlockReply{Number: "0x64", Hash: "0xblock"},
			want: rpc.TxReceiptUnknown, finalized: false,
		},
		{
			name:    "canonical block hash mismatch after reorganization",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xold", BlockNumber: "0x64", Status: "0x1"},
			head:    111, block: &rpc.GetBlockReply{Number: "0x64", Hash: "0xnew"},
			want: rpc.TxReceiptUnknown, finalized: false,
		},
		{
			name:    "canonical failed receipt at twelve confirmations",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x64", Status: "0x0"},
			head:    111, block: &rpc.GetBlockReply{Number: "0x64", Hash: "0xblock"},
			want: rpc.TxReceiptFailed, finalized: true,
		},
		{
			name: "missing receipt", receipt: nil,
			want: rpc.TxReceiptUnknown, finalized: false,
		},
		{
			name:    "receipt transaction hash mismatch",
			receipt: &rpc.TxReceipt{TxHash: "0xother", BlockHash: "0xblock", BlockNumber: "0x64", Status: "0x1"},
			head:    111, block: &rpc.GetBlockReply{Number: "0x64", Hash: "0xblock"},
			want: rpc.TxReceiptUnknown, finalized: false,
		},
		{
			name:    "unknown receipt status",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x64", Status: "pending"},
			head:    111, block: &rpc.GetBlockReply{Number: "0x64", Hash: "0xblock"},
			want: rpc.TxReceiptUnknown, finalized: false,
		},
		{
			name: "receipt RPC error", receiptErr: errors.New("receipt RPC unavailable"),
			want: rpc.TxReceiptUnknown, finalized: false, wantErr: true,
		},
		{
			name:    "head RPC error",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x64", Status: "0x1"},
			headErr: errors.New("head RPC unavailable"),
			want:    rpc.TxReceiptUnknown, finalized: false, wantErr: true,
		},
		{
			name:    "canonical block RPC error",
			receipt: &rpc.TxReceipt{TxHash: "0xtx", BlockHash: "0xblock", BlockNumber: "0x64", Status: "0x1"},
			head:    111, blockErr: errors.New("block RPC unavailable"),
			want: rpc.TxReceiptUnknown, finalized: false, wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakePayerRPC{
				receipt: tt.receipt, receiptErr: tt.receiptErr,
				blockNumber: tt.head, blockNumberErr: tt.headErr,
				block: tt.block, blockErr: tt.blockErr,
			}
			proc := &PayoutsProcessor{
				config: &PayoutsConfig{ConfirmationDepth: &depth},
				rpc:    fake,
			}
			got, finalized, err := proc.finalizedPayoutOutcome("0xtx")
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("outcome = %v, want %v", got, tt.want)
			}
			if finalized != tt.finalized {
				t.Fatalf("finalized = %v, want %v", finalized, tt.finalized)
			}
		})
	}
}
