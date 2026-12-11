package proxy

import (
	"github.com/ethereum/go-ethereum/common"
	"math/big"
	"testing"
)

func TestMidnightCurrentEpochFullDAG(t *testing.T) {
	const height uint64 = 25894308
	header := common.HexToHash("0x0f5f7158648d56e65decc4e8249127fbdfb793fe020ec6318bf5239ada6714b0")
	verifier := getHasher("classic")
	if verifier == nil {
		t.Fatal("hasher unavailable")
	}
	block := Block{
		number:      height,
		hashNoNonce: header,
		difficulty:  big.NewInt(1),
	}
	stop := make(chan struct{})
	nonce, mix := verifier.Full.Search(block, stop, 0)
	if len(mix) == 0 {
		t.Fatal("no proof returned")
	}
	block.nonce = nonce
	block.mixDigest = common.BytesToHash(mix)
	if !verifier.Verify(block) {
		t.Fatal("proof verification failed")
	}
	t.Logf("FULL-DAG PROOF VERIFIED: height=%d nonce=%d mix=%s", height, nonce, block.mixDigest.Hex())
}
