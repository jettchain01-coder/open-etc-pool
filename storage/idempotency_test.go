package storage

import (
	"math/big"
	"sync"
	"testing"
)

// The unlocker's cycle is safe to retry because a block is credited AND removed
// from the scanned zset in the same atomic transaction: after crediting, a
// re-scan finds nothing, so the credit can't be repeated on a retry. Note the
// immature-balance HIncrBy is itself unconditional — the safety comes from the
// set removal being part of the same EXEC, not from the credit log's HSetNX.
func TestUnlockerCreditIsAtomicWithSetRemoval(t *testing.T) {
	reset()

	r.WriteShare("0xaa", "rig1", []string{"0x1", "0xp1", "0xm1"}, 100, 500, 0)
	r.WriteBlock("0xaa", "rig1", []string{"0x2", "0xp2", "0xm2"}, 100, big.NewInt(5000), 500, 0)

	candidates, _ := r.GetCandidates(1000)
	if len(candidates) != 1 {
		t.Fatalf("need one candidate, got %d", len(candidates))
	}
	block := candidates[0]
	block.Hash = "0xhash"
	block.Reward = big.NewInt(1000000000000000000)
	rewards := map[string]int64{"0xaa": 100}

	// Immature: crediting and removing the candidate are one transaction.
	if err := r.WriteImmatureBlock(block, rewards); err != nil {
		t.Fatalf("WriteImmatureBlock: %v", err)
	}
	if c, _ := r.GetCandidates(1000); len(c) != 0 {
		t.Fatal("candidate must be gone from the scanned set after crediting")
	}
	if got := minerImmature(t, "0xaa"); got != 100 {
		t.Fatalf("immature = %d, want 100", got)
	}
	// A retried cycle re-scans candidates and finds nothing -> no double credit.
	if c, _ := r.GetCandidates(1000); len(c) != 0 {
		t.Fatal("re-scan must be empty (this is what makes a retry safe)")
	}

	// Matured: the same invariant holds for immature -> matured.
	immature, _ := r.GetImmatureBlocks(1000)
	if len(immature) != 1 {
		t.Fatalf("need one immature block, got %d", len(immature))
	}
	imblock := immature[0]
	imblock.Reward = big.NewInt(1000000000000000000)
	if err := r.WriteMaturedBlock(imblock, rewards); err != nil {
		t.Fatalf("WriteMaturedBlock: %v", err)
	}
	if im, _ := r.GetImmatureBlocks(1000); len(im) != 0 {
		t.Fatal("block must be gone from immature after maturing")
	}
	if bal, _ := r.GetBalance("0xaa"); bal != 100 {
		t.Fatalf("balance = %d, want 100", bal)
	}
	if got := minerImmature(t, "0xaa"); got != 0 {
		t.Fatalf("immature after maturing = %d, want 0", got)
	}
}

func makeImmatureTestCandidate(t *testing.T) (*BlockData, map[string]int64) {
	t.Helper()
	reset()
	r.WriteShare("0xaa", "rig1", []string{"0x1", "0xp1", "0xm1"}, 100, 500, 0)
	r.WriteBlock("0xaa", "rig1", []string{"0x2", "0xp2", "0xm2"}, 100, big.NewInt(5000), 500, 0)
	candidates, err := r.GetCandidates(1000)
	if err != nil {
		t.Fatalf("GetCandidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("need one candidate, got %d", len(candidates))
	}
	block := candidates[0]
	block.Hash = "0xidempotent-test-block"
	block.Reward = big.NewInt(1000000000000000000)
	return block, map[string]int64{"0xaa": 100}
}

func immatureFinanceForTest(t *testing.T) int64 {
	t.Helper()
	value, err := r.client.HGet(ctx, r.formatKey("finances"), "immature").Int64()
	if err != nil {
		t.Fatalf("read pool immature finance: %v", err)
	}
	return value
}

func TestWriteImmatureBlockRepeatedCallDoesNotDoubleCredit(t *testing.T) {
	block, rewards := makeImmatureTestCandidate(t)
	if err := r.WriteImmatureBlock(block, rewards); err != nil {
		t.Fatalf("first WriteImmatureBlock: %v", err)
	}
	if err := r.WriteImmatureBlock(block, rewards); err != nil {
		t.Fatalf("repeated WriteImmatureBlock: %v", err)
	}
	if got := minerImmature(t, "0xaa"); got != 100 {
		t.Fatalf("miner immature balance = %d, want 100", got)
	}
	if got := immatureFinanceForTest(t); got != 100 {
		t.Fatalf("pool immature finance = %d, want 100", got)
	}
	blocks, err := r.GetImmatureBlocks(1000)
	if err != nil {
		t.Fatalf("GetImmatureBlocks: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("immature queue contains %d blocks, want 1", len(blocks))
	}
}

func TestWriteImmatureBlockConcurrentCallsDoNotDoubleCredit(t *testing.T) {
	block, rewards := makeImmatureTestCandidate(t)
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- r.WriteImmatureBlock(block, rewards)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent WriteImmatureBlock: %v", err)
		}
	}
	if got := minerImmature(t, "0xaa"); got != 100 {
		t.Fatalf("miner immature balance = %d, want 100", got)
	}
	if got := immatureFinanceForTest(t); got != 100 {
		t.Fatalf("pool immature finance = %d, want 100", got)
	}
	blocks, err := r.GetImmatureBlocks(1000)
	if err != nil {
		t.Fatalf("GetImmatureBlocks: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("immature queue contains %d blocks, want 1", len(blocks))
	}
}

func TestHasBlockProofOrHashFindsCandidateAfterPowWindow(t *testing.T) {
	reset()
	params := []string{"0xnonce-journal", "0xpow-journal", "0xmix-journal"}
	if _, err := r.WriteBlock("0xaa", "rig1", params, 10, big.NewInt(5000), 500, 0); err != nil {
		t.Fatal(err)
	}
	// Simulate expiry of the short duplicate-proof set. The candidate queue
	// remains the durable record until the unlocker processes the block.
	if err := r.client.Del(ctx, r.formatKey("pow")).Err(); err != nil {
		t.Fatal(err)
	}
	found, err := r.HasBlockProofOrHash(params, "", 500)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("journal replay did not detect the already-recorded candidate")
	}
}

func TestHasBlockProofOrHashRequiresExactProofForNewHistory(t *testing.T) {
	block, rewards := makeImmatureTestCandidate(t)
	if block.Nonce == "" || block.PowHash == "" || block.MixDigest == "" {
		t.Fatalf("candidate missing proof fields: nonce=%q powHash=%q mixDigest=%q", block.Nonce, block.PowHash, block.MixDigest)
	}
	if err := r.WriteImmatureBlock(block, rewards); err != nil {
		t.Fatalf("WriteImmatureBlock: %v", err)
	}
	params := []string{block.Nonce, block.PowHash, block.MixDigest}
	found, err := r.HasBlockProofOrHash(params, "", 500)
	if err != nil {
		t.Fatalf("exact proof lookup: %v", err)
	}
	if !found {
		t.Fatal("exact proof was not found in immature history")
	}
	differentMix := []string{block.Nonce, block.PowHash, block.MixDigest + "-different"}
	found, err = r.HasBlockProofOrHash(differentMix, "", 500)
	if err != nil {
		t.Fatalf("different mix digest lookup: %v", err)
	}
	if found {
		t.Fatal("different mix digest was incorrectly treated as a duplicate")
	}
}
