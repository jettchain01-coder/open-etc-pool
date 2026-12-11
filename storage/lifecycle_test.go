package storage

import (
	"math/big"
	"testing"
	"time"
)

// Characterization tests for the block lifecycle and stats-collection paths.
//
// These use ONLY the public RedisClient API (no r.client / ctx / redis.*), so
// the exact same file compiles and runs against both the old gopkg.in/redis.v3
// backend and the new redis/go-redis/v9 backend. Running them before AND after
// the client migration proves the swap preserves behavior. They cover the
// highest-risk methods the previous suite left untested: WriteBlock (cmds[10]),
// the immature -> matured / orphan credit flow (the Watch rewrite), CollectStats
// and GetMinerStats (positional pipeline-result casts).

func TestWriteBlockCandidate(t *testing.T) {
	reset()

	// Accumulate round shares from two miners.
	r.WriteShare("0xaa", "rig1", []string{"0x1", "0xp1", "0xm1"}, 50, 100, 0)
	r.WriteShare("0xbb", "rig1", []string{"0x2", "0xp2", "0xm2"}, 30, 100, 0)

	// Block found (its own share counts too: +100 for 0xaa). params[0] is the
	// nonce used to key the round.
	exist, err := r.WriteBlock("0xaa", "rig2", []string{"0x3", "0xp3", "0xm3"}, 100, big.NewInt(12345), 100, 0)
	if err != nil {
		t.Fatalf("WriteBlock error: %v", err)
	}
	if exist {
		t.Error("Block PoW must not exist")
	}

	candidates, err := r.GetCandidates(1000)
	if err != nil {
		t.Fatalf("GetCandidates error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("Must record exactly one candidate, got %d", len(candidates))
	}
	c := candidates[0]
	if c.Height != 100 {
		t.Errorf("Candidate height = %d, want 100", c.Height)
	}
	if c.Nonce != "0x3" {
		t.Errorf("Candidate nonce = %q, want 0x3", c.Nonce)
	}
	// TotalShares snapshot = 50 (0xaa share) + 100 (0xaa block share) + 30 (0xbb) = 180
	if c.TotalShares != 180 {
		t.Errorf("Candidate totalShares = %d, want 180", c.TotalShares)
	}

	// roundCurrent must have been renamed to round<height>:<nonce>.
	shares, err := r.GetRoundShares(100, "0x3")
	if err != nil {
		t.Fatalf("GetRoundShares error: %v", err)
	}
	if shares["0xaa"] != 150 {
		t.Errorf("Round shares[0xaa] = %d, want 150", shares["0xaa"])
	}
	if shares["0xbb"] != 30 {
		t.Errorf("Round shares[0xbb] = %d, want 30", shares["0xbb"])
	}
}

func minerImmature(t *testing.T, login string) int64 {
	t.Helper()
	stats, err := r.GetMinerStats(login, 10)
	if err != nil {
		t.Fatalf("GetMinerStats error: %v", err)
	}
	m := stats["stats"].(map[string]interface{})
	v, ok := m["immature"]
	if !ok {
		return 0
	}
	return v.(int64)
}

func TestBlockMaturation(t *testing.T) {
	reset()

	r.WriteShare("0xaa", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 200, 0)
	r.WriteBlock("0xaa", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 200, 0)

	candidates, _ := r.GetCandidates(1000)
	if len(candidates) != 1 {
		t.Fatalf("Must have one candidate")
	}
	block := candidates[0]
	// The unlocker sets these on the matched block before crediting.
	block.Hash = "0xblockhash"
	block.Reward = big.NewInt(1000000000000000000)
	roundRewards := map[string]int64{"0xaa": 100}

	if err := r.WriteImmatureBlock(block, roundRewards); err != nil {
		t.Fatalf("WriteImmatureBlock error: %v", err)
	}
	if got := minerImmature(t, "0xaa"); got != 100 {
		t.Errorf("immature = %d, want 100", got)
	}
	if c, _ := r.GetCandidates(1000); len(c) != 0 {
		t.Errorf("candidate must be removed after immature write, got %d", len(c))
	}

	immature, _ := r.GetImmatureBlocks(1000)
	if len(immature) != 1 {
		t.Fatalf("Must have one immature block")
	}
	imblock := immature[0]
	imblock.Reward = big.NewInt(1000000000000000000)

	// Maturation exercises the Watch (optimistic-locking) rewrite.
	if err := r.WriteMaturedBlock(imblock, roundRewards); err != nil {
		t.Fatalf("WriteMaturedBlock error: %v", err)
	}
	if bal, _ := r.GetBalance("0xaa"); bal != 100 {
		t.Errorf("balance = %d, want 100", bal)
	}
	if got := minerImmature(t, "0xaa"); got != 0 {
		t.Errorf("immature after maturation = %d, want 0", got)
	}
}

func TestBlockOrphan(t *testing.T) {
	reset()

	r.WriteShare("0xcc", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 300, 0)
	r.WriteBlock("0xcc", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 300, 0)

	candidates, _ := r.GetCandidates(1000)
	block := candidates[0]
	block.Hash = "0xorphanhash"
	block.Reward = big.NewInt(1000000000000000000)

	if err := r.WriteImmatureBlock(block, map[string]int64{"0xcc": 80}); err != nil {
		t.Fatalf("WriteImmatureBlock error: %v", err)
	}
	if got := minerImmature(t, "0xcc"); got != 80 {
		t.Fatalf("immature = %d, want 80", got)
	}

	immature, _ := r.GetImmatureBlocks(1000)
	imblock := immature[0]
	imblock.Reward = big.NewInt(1000000000000000000)

	// Orphaning also exercises the Watch rewrite; it must revert immature and
	// credit no balance.
	if err := r.WriteOrphan(imblock); err != nil {
		t.Fatalf("WriteOrphan error: %v", err)
	}
	if !imblock.Orphan {
		t.Fatal("WriteOrphan did not mark the block as orphaned")
	}
	if _, err := r.client.ZScore(ctx, r.formatKey("blocks", "matured"), imblock.key()).Result(); err != nil {
		t.Fatalf("orphan record missing from finalized block history: %v", err)
	}
	if got := minerImmature(t, "0xcc"); got != 0 {
		t.Errorf("immature after orphan = %d, want 0", got)
	}
	if bal, _ := r.GetBalance("0xcc"); bal != 0 {
		t.Errorf("balance after orphan = %d, want 0", bal)
	}
}

func TestCollectStatsShape(t *testing.T) {
	reset()

	r.WriteShare("0xaa", "rig1", []string{"0x1", "0xp1", "0xm1"}, 100, 400, time.Hour)
	r.WriteBlock("0xaa", "rig1", []string{"0x2", "0xp2", "0xm2"}, 100, big.NewInt(5000), 400, time.Hour)

	stats, err := r.CollectStats(time.Hour, 50, 50)
	if err != nil {
		t.Fatalf("CollectStats error: %v", err)
	}
	// All positional casts must succeed (a wrong index/type would panic) and
	// every documented key must be present.
	for _, k := range []string{
		"stats", "candidates", "candidatesTotal", "immature", "immatureTotal",
		"matured", "maturedTotal", "payments", "paymentsTotal", "miners",
		"minersTotal", "hashrate",
	} {
		if _, ok := stats[k]; !ok {
			t.Errorf("CollectStats missing key %q", k)
		}
	}
	if stats["candidatesTotal"].(int64) != 1 {
		t.Errorf("candidatesTotal = %v, want 1", stats["candidatesTotal"])
	}
	if cands := stats["candidates"].([]*BlockData); len(cands) != 1 {
		t.Errorf("candidates len = %d, want 1", len(cands))
	}
}

func TestGetMinerStatsShape(t *testing.T) {
	reset()

	r.WriteShare("0xaa", "rig1", []string{"0x1", "0xp1", "0xm1"}, 100, 500, time.Hour)

	stats, err := r.GetMinerStats("0xaa", 30)
	if err != nil {
		t.Fatalf("GetMinerStats error: %v", err)
	}
	for _, k := range []string{"stats", "payments", "paymentsTotal", "roundShares"} {
		if _, ok := stats[k]; !ok {
			t.Errorf("GetMinerStats missing key %q", k)
		}
	}
	if stats["roundShares"].(int64) != 100 {
		t.Errorf("roundShares = %v, want 100", stats["roundShares"])
	}
}

func TestWritePendingOrphansStagesWithoutCredit(t *testing.T) {
	reset()

	r.WriteShare("0xdd", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 600, 0)
	r.WriteBlock("0xdd", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 600, 0)

	candidates, err := r.GetCandidates(1000)
	if err != nil {
		t.Fatalf("GetCandidates error: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("want 1 candidate, got %d", len(candidates))
	}

	block := candidates[0]
	block.Hash = "0xpendingorphan"

	if err := r.WritePendingOrphans(candidates); err != nil {
		t.Fatalf("WritePendingOrphans error: %v", err)
	}

	remaining, err := r.GetCandidates(1000)
	if err != nil {
		t.Fatalf("GetCandidates after staging: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("candidate should be removed, got %d", len(remaining))
	}

	immature, err := r.GetImmatureBlocks(1000)
	if err != nil {
		t.Fatalf("GetImmatureBlocks error: %v", err)
	}
	if len(immature) != 1 {
		t.Fatalf("want 1 staged immature block, got %d", len(immature))
	}

	if got := minerImmature(t, "0xdd"); got != 0 {
		t.Errorf("staging must not credit immature earnings: got %d", got)
	}
	if balance, err := r.GetBalance("0xdd"); err != nil {
		t.Fatalf("GetBalance error: %v", err)
	} else if balance != 0 {
		t.Errorf("staging must not credit spendable balance: got %d", balance)
	}
}

func TestWriteMaturedBlockDoesNotDoubleCredit(t *testing.T) {
	reset()

	r.WriteShare("0xee", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 700, 0)
	r.WriteBlock("0xee", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 700, 0)

	candidates, err := r.GetCandidates(1000)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("expected one candidate, got %d, err=%v", len(candidates), err)
	}

	block := candidates[0]
	block.Hash = "0xdoublecredit"
	block.Reward = big.NewInt(1000000000000000000)
	rewards := map[string]int64{"0xee": 100}

	if err := r.WriteImmatureBlock(block, rewards); err != nil {
		t.Fatalf("WriteImmatureBlock error: %v", err)
	}

	immature, err := r.GetImmatureBlocks(1000)
	if err != nil || len(immature) != 1 {
		t.Fatalf("expected one immature block, got %d, err=%v", len(immature), err)
	}

	matured := immature[0]
	matured.Reward = block.Reward

	if err := r.WriteMaturedBlock(matured, rewards); err != nil {
		t.Fatalf("first WriteMaturedBlock error: %v", err)
	}
	firstBalance, err := r.GetBalance("0xee")
	if err != nil {
		t.Fatal(err)
	}

	if err := r.WriteMaturedBlock(matured, rewards); err != nil {
		t.Fatalf("second WriteMaturedBlock error: %v", err)
	}
	secondBalance, err := r.GetBalance("0xee")
	if err != nil {
		t.Fatal(err)
	}

	if firstBalance != 100 {
		t.Fatalf("first balance = %d, want 100", firstBalance)
	}
	if secondBalance != firstBalance {
		t.Errorf("duplicate maturation changed balance: first=%d second=%d", firstBalance, secondBalance)
	}
}

func TestWriteOrphanDoesNotDoubleProcess(t *testing.T) {
	reset()

	r.WriteShare("0xff", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 800, 0)
	r.WriteBlock("0xff", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 800, 0)

	candidates, err := r.GetCandidates(1000)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("expected one candidate, got %d, err=%v", len(candidates), err)
	}

	block := candidates[0]
	block.Hash = "0xduplicateorphan"
	block.Reward = big.NewInt(1000000000000000000)

	if err := r.WriteImmatureBlock(block, map[string]int64{"0xff": 80}); err != nil {
		t.Fatalf("WriteImmatureBlock error: %v", err)
	}

	immature, err := r.GetImmatureBlocks(1000)
	if err != nil || len(immature) != 1 {
		t.Fatalf("expected one immature block, got %d, err=%v", len(immature), err)
	}

	orphan := immature[0]

	if err := r.WriteOrphan(orphan); err != nil {
		t.Fatalf("first WriteOrphan error: %v", err)
	}

	firstImmature := minerImmature(t, "0xff")
	firstBalance, err := r.GetBalance("0xff")
	if err != nil {
		t.Fatal(err)
	}

	if err := r.WriteOrphan(orphan); err != nil {
		t.Fatalf("second WriteOrphan error: %v", err)
	}

	secondImmature := minerImmature(t, "0xff")
	secondBalance, err := r.GetBalance("0xff")
	if err != nil {
		t.Fatal(err)
	}

	if firstImmature != 0 || secondImmature != firstImmature {
		t.Errorf("duplicate orphan changed immature credit: first=%d second=%d", firstImmature, secondImmature)
	}
	if firstBalance != 0 || secondBalance != firstBalance {
		t.Errorf("orphan changed spendable balance: first=%d second=%d", firstBalance, secondBalance)
	}
}

func TestWriteImmatureRejectsNegativeRewardWithoutMutation(t *testing.T) {
	reset()
	r.WriteBlock("0xaa", "rig1", []string{"0x10", "0xpow10", "0xmix10"}, 10, big.NewInt(5000), 910, 0)
	candidates, err := r.GetCandidates(1000)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("candidates = %d, err=%v", len(candidates), err)
	}
	if err := r.WriteImmatureBlock(candidates[0], map[string]int64{"0xaa": -1}); err == nil {
		t.Fatal("negative immature reward must be rejected")
	}
	if got := minerImmature(t, "0xaa"); got != 0 {
		t.Fatalf("immature balance mutated to %d after rejected reward", got)
	}
	if remaining, _ := r.GetCandidates(1000); len(remaining) != 1 {
		t.Fatal("candidate must remain queued after rejected reward")
	}
}

func TestWriteMaturedRejectsRewardLedgerMismatch(t *testing.T) {
	reset()
	r.WriteBlock("0xaa", "rig1", []string{"0x11", "0xpow11", "0xmix11"}, 10, big.NewInt(5000), 911, 0)
	candidates, _ := r.GetCandidates(1000)
	if len(candidates) != 1 {
		t.Fatal("expected one candidate")
	}
	block := candidates[0]
	block.Hash = "0xblock11"
	block.Reward = big.NewInt(1000000000000000000)
	if err := r.WriteImmatureBlock(block, map[string]int64{"0xaa": 10}); err != nil {
		t.Fatal(err)
	}
	immature, _ := r.GetImmatureBlocks(1000)
	if len(immature) != 1 {
		t.Fatal("expected one immature block")
	}
	immature[0].Reward = block.Reward
	if err := r.WriteMaturedBlock(immature[0], map[string]int64{"0xaa": 9}); err == nil {
		t.Fatal("mismatched reward ledger must be rejected")
	}
	if balance, _ := r.GetBalance("0xaa"); balance != 0 {
		t.Fatalf("balance = %d after rejected maturity, want 0", balance)
	}
	if got := minerImmature(t, "0xaa"); got != 10 {
		t.Fatalf("immature = %d after rejected maturity, want 10", got)
	}
}

func TestWritePendingOrphansRetryIsIdempotent(t *testing.T) {
	reset()
	r.WriteShare("0xdf", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 800, 0)
	r.WriteBlock("0xdf", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 800, 0)

	candidates, err := r.GetCandidates(1000)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("expected one candidate, got %d, err=%v", len(candidates), err)
	}
	candidates[0].Hash = "0xretry-idempotent"

	if err := r.WritePendingOrphans(candidates); err != nil {
		t.Fatalf("first staging failed: %v", err)
	}
	if err := r.WritePendingOrphans(candidates); err != nil {
		t.Fatalf("repeat staging failed: %v", err)
	}

	remaining, err := r.GetCandidates(1000)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected candidate queue empty, got %d, err=%v", len(remaining), err)
	}
	immature, err := r.GetImmatureBlocks(1000)
	if err != nil || len(immature) != 1 {
		t.Fatalf("expected exactly one immature record, got %d, err=%v", len(immature), err)
	}
	if !immature[0].Orphan {
		t.Fatal("staged record is not marked orphan")
	}
	if got := minerImmature(t, "0xdf"); got != 0 {
		t.Fatalf("orphan staging credited immature earnings: %d", got)
	}
	balance, err := r.GetBalance("0xdf")
	if err != nil || balance != 0 {
		t.Fatalf("orphan staging changed spendable balance: %d, err=%v", balance, err)
	}
}

func TestWritePendingOrphansMissingRoundKeyCanRetry(t *testing.T) {
	reset()
	r.WriteShare("0xde", "rig1", []string{"0x1", "0xp1", "0xm1"}, 60, 700, 0)
	r.WriteBlock("0xde", "rig1", []string{"0x2", "0xp2", "0xm2"}, 40, big.NewInt(5000), 700, 0)

	candidates, err := r.GetCandidates(1000)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("expected one candidate, got %d, err=%v", len(candidates), err)
	}

	block := candidates[0]
	block.Hash = "0xretry-missing-round"
	block.Height = block.RoundHeight + 1
	sourceRound := r.formatRound(block.RoundHeight, block.Nonce)

	if err := r.client.Del(ctx, sourceRound).Err(); err != nil {
		t.Fatal(err)
	}
	if err := r.WritePendingOrphans(candidates); err == nil {
		t.Fatal("expected error for missing round-share key")
	}

	remaining, err := r.GetCandidates(1000)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("failed staging removed candidate: got %d, err=%v", len(remaining), err)
	}
	immature, err := r.GetImmatureBlocks(1000)
	if err != nil || len(immature) != 0 {
		t.Fatalf("failed staging created immature record: got %d, err=%v", len(immature), err)
	}

	if err := r.client.HSet(ctx, sourceRound, "0xde", "100").Err(); err != nil {
		t.Fatal(err)
	}
	if err := r.WritePendingOrphans(candidates); err != nil {
		t.Fatalf("retry after restoring round-share key failed: %v", err)
	}

	remaining, err = r.GetCandidates(1000)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("candidate remains after successful retry: got %d, err=%v", len(remaining), err)
	}
	immature, err = r.GetImmatureBlocks(1000)
	if err != nil || len(immature) != 1 {
		t.Fatalf("expected one staged orphan, got %d, err=%v", len(immature), err)
	}
	if !immature[0].Orphan {
		t.Fatal("retried record is not marked orphan")
	}
}
