package payouts

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common/math"

	"github.com/etclabscore/open-etc-pool/rpc"
	"github.com/etclabscore/open-etc-pool/storage"
	"github.com/etclabscore/open-etc-pool/util"
)

type UnlockerConfig struct {
	Enabled           bool     `json:"enabled"`
	PoolFee           float64  `json:"poolFee"`
	PoolFeeAddress    string   `json:"poolFeeAddress"`
	Donate            bool     `json:"donate"`
	Depth             int64    `json:"depth"`
	ImmatureDepth     int64    `json:"immatureDepth"`
	KeepTxFees        bool     `json:"keepTxFees"`
	Interval          string   `json:"interval"`
	Daemon            string   `json:"daemon"`
	Timeout           string   `json:"timeout"`
	Ecip1017FBlock    int64    `json:"ecip1017FBlock"`
	Ecip1017EraRounds *big.Int `json:"ecip1017EraRounds"`
}

const minDepth = 16

var disinflationRateQuotient = big.NewInt(4) // Disinflation rate quotient for ECIP1017
var disinflationRateDivisor = big.NewInt(5)  // Disinflation rate divisor for ECIP1017
var big32 = big.NewInt(32)
var big8 = big.NewInt(8)

var homesteadReward = math.MustParseBig256("5000000000000000000")

type BlockUnlocker struct {
	config      *UnlockerConfig
	backend     *storage.RedisClient
	rpc         unlockerRPC
	halt        bool
	lastFail    error
	failsInARow int
}

// unlockerRPC is the subset of *rpc.RPCClient the unlocker uses. Declaring it
// as an interface lets tests inject a client that fails on demand.
type unlockerRPC interface {
	GetPendingBlock() (*rpc.GetBlockReplyPart, error)
	GetBlockByHeight(height int64) (*rpc.GetBlockReply, error)
	GetUncleByBlockNumberAndIndex(height int64, index int) (*rpc.GetBlockReply, error)
	GetTxReceipt(hash string) (*rpc.TxReceipt, error)
}

func NewBlockUnlocker(cfg *UnlockerConfig, backend *storage.RedisClient, network *string) *BlockUnlocker {
	if *network == "classic" {
		cfg.Ecip1017FBlock = 5000000
		cfg.Ecip1017EraRounds = big.NewInt(5000000)
	} else if *network == "mordor" {
		cfg.Ecip1017FBlock = 0
		cfg.Ecip1017EraRounds = big.NewInt(2000000)
	} else {
		log.Fatalln("Invalid network set", network)
	}

	if len(cfg.PoolFeeAddress) != 0 && !util.IsValidHexAddress(cfg.PoolFeeAddress) {
		log.Fatalln("Invalid poolFeeAddress", cfg.PoolFeeAddress)
	}
	if cfg.Depth < minDepth*2 {
		log.Fatalf("Block maturity depth can't be < %v, your depth is %v", minDepth*2, cfg.Depth)
	}
	if cfg.ImmatureDepth < minDepth {
		log.Fatalf("Immature depth can't be < %v, your depth is %v", minDepth, cfg.ImmatureDepth)
	}
	u := &BlockUnlocker{config: cfg, backend: backend}
	u.rpc = rpc.NewRPCClient("BlockUnlocker", cfg.Daemon, cfg.Timeout)
	return u
}

// maxUnlockFailsInARow re-suspends the unlocker after this many consecutive
// failed cycles, so transient node/Redis blips self-heal but a persistently
// wedged unlocker still surfaces and stops instead of retrying forever.
const maxUnlockFailsInARow = 60

func (u *BlockUnlocker) Start(ctx context.Context) {
	log.Println("Starting block unlocker")
	intv := util.MustParseDuration(u.config.Interval)
	timer := time.NewTimer(intv)
	log.Printf("Set block unlock interval to %v", intv)

	// Immediately unlock after start
	u.runCycle()
	timer.Reset(intv)

	for {
		select {
		case <-timer.C:
			u.runCycle()
			timer.Reset(intv)
		case <-ctx.Done():
			log.Println("Stopping block unlocker")
			timer.Stop()
			return
		}
	}
}

// runCycle runs one unlock pass, recovering from a previous transient failure
// unless too many cycles have failed in a row. Retrying is safe because each
// block is credited and removed from the scanned zset in the SAME Redis
// transaction (see storage.writeImmatureBlock / writeMaturedBlock), so a
// re-scan after a failed cycle never re-credits an already-processed block.
func (u *BlockUnlocker) runCycle() {
	if u.halt {
		if u.failsInARow >= maxUnlockFailsInARow {
			log.Printf("Block unlocking suspended after %d consecutive failures; restart required. Last error: %v", u.failsInARow, u.lastFail)
			return
		}
		u.halt = false
	}

	u.unlockPendingBlocks()
	u.unlockAndCreditMiners()

	if u.halt {
		u.failsInARow++
	} else {
		u.failsInARow = 0
	}
}

type UnlockResult struct {
	maturedBlocks  []*storage.BlockData
	orphanedBlocks []*storage.BlockData
	orphans        int
	uncles         int
	blocks         int
}

/* Geth does not provide consistent state when you need both new height and new job,
 * so in redis I am logging just what I have in a pool state on the moment when block found.
 * Having very likely incorrect height in database results in a weird block unlocking scheme,
 * when I have to check what the hell we actually found and traversing all the blocks with height-N and height+N
 * to make sure we will find it. We can't rely on round height here, it's just a reference point.
 * ISSUE: https://github.com/ethereum/go-ethereum/issues/2333
 */
func (u *BlockUnlocker) unlockCandidates(candidates []*storage.BlockData) (*UnlockResult, error) {
	result := &UnlockResult{}

	// Data row is: "height:nonce:powHash:mixDigest:timestamp:diff:totalShares"
	for _, candidate := range candidates {
		orphan := true

		/* Search for a normal block with wrong height here by traversing 16 blocks back and forward.
		 * Also we are searching for a block that can include this one as uncle.
		 */
		if candidate.Height < minDepth {
			orphan = false
			// avoid scanning the first 16 blocks
			continue
		}
		for i := int64(minDepth * -1); i < minDepth; i++ {
			height := candidate.Height + i

			if height < 0 {
				continue
			}

			block, err := u.rpc.GetBlockByHeight(height)

			if err != nil {
				log.Printf("Error while retrieving block %v from node: %v", height, err)
				return nil, err
			}
			if block == nil {
				return nil, fmt.Errorf("Error while retrieving block %v from node, wrong node height", height)
			}

			if matchCandidate(block, candidate) {
				orphan = false
				result.blocks++

				err = u.handleBlock(block, candidate)
				if err != nil {
					u.halt = true
					u.lastFail = err
					return nil, err
				}
				result.maturedBlocks = append(result.maturedBlocks, candidate)
				log.Printf("Mature block %v with %v tx, hash: %v", candidate.Height, len(block.Transactions), candidate.Hash[0:10])
				break
			}

			if len(block.Uncles) == 0 {
				continue
			}

			// Trying to find uncle in current block during our forward check
			for uncleIndex, uncleHash := range block.Uncles {
				uncle, err := u.rpc.GetUncleByBlockNumberAndIndex(height, uncleIndex)
				if err != nil {
					return nil, fmt.Errorf("Error while retrieving uncle of block %v from node: %v", uncleHash, err)
				}
				if uncle == nil {
					return nil, fmt.Errorf("Error while retrieving uncle of block %v from node", height)
				}

				// Found uncle
				if matchCandidate(uncle, candidate) {
					orphan = false
					result.uncles++

					err := handleUncle(height, uncle, candidate, u.config)
					if err != nil {
						u.halt = true
						u.lastFail = err
						return nil, err
					}
					result.maturedBlocks = append(result.maturedBlocks, candidate)
					log.Printf("Mature uncle %v/%v of reward %v with hash: %v", candidate.Height, candidate.UncleHeight,
						util.FormatReward(candidate.Reward), uncle.Hash[0:10])
					break
				}
			}
			// Found block or uncle
			if !orphan {
				break
			}
		}
		// Block is lost, we didn't find any valid block or uncle matching our data in a blockchain
		if orphan {
			result.orphans++
			candidate.Orphan = true
			result.orphanedBlocks = append(result.orphanedBlocks, candidate)
			log.Printf("Orphaned block %v:%v", candidate.RoundHeight, candidate.Nonce)
		}
	}
	return result, nil
}

func matchCandidate(block *rpc.GetBlockReply, candidate *storage.BlockData) bool {
	if block == nil || candidate == nil {
		return false
	}
	// Once a candidate has a canonical block hash, that exact hash is the
	// strongest identifier and remains valid even if an RPC omits seal fields.
	if candidate.Hash != "" && block.Hash != "" {
		return strings.EqualFold(candidate.Hash, block.Hash)
	}

	// Before canonicalization, a nonce alone is not a unique proof identity.
	// Require both nonce and Etchash mix digest from the canonical block.
	blockNonce := block.Nonce
	blockMix := block.MixHash
	if len(block.SealFields) == 2 {
		if blockMix == "" {
			blockMix = block.SealFields[0]
		}
		if blockNonce == "" {
			blockNonce = block.SealFields[1]
		}
	}
	if candidate.Nonce == "" || candidate.MixDigest == "" || blockNonce == "" || blockMix == "" {
		return false
	}
	return strings.EqualFold(candidate.Nonce, blockNonce) &&
		strings.EqualFold(candidate.MixDigest, blockMix)
}

func (u *BlockUnlocker) handleBlock(block *rpc.GetBlockReply, candidate *storage.BlockData) error {
	correctHeight, err := strconv.ParseInt(strings.Replace(block.Number, "0x", "", -1), 16, 64)
	if err != nil {
		return err
	}
	candidate.Height = correctHeight
	era := GetBlockEra(big.NewInt(candidate.Height), u.config.Ecip1017EraRounds)
	reward := getConstReward(era)

	// Add reward for including uncles
	uncleReward := getRewardForUncle(reward)
	rewardForUncles := big.NewInt(0).Mul(uncleReward, big.NewInt(int64(len(block.Uncles))))
	reward.Add(reward, rewardForUncles)

	// Add TX fees
	extraTxReward, err := u.getExtraRewardForTx(block)
	if err != nil {
		return fmt.Errorf("Error while fetching TX receipt: %v", err)
	}
	if u.config.KeepTxFees {
		candidate.ExtraReward = extraTxReward
	} else {
		reward.Add(reward, extraTxReward)
	}

	candidate.Orphan = false
	candidate.Hash = block.Hash
	candidate.Reward = reward
	return nil
}

func handleUncle(height int64, uncle *rpc.GetBlockReply, candidate *storage.BlockData, cfg *UnlockerConfig) error {
	uncleHeight, err := strconv.ParseInt(strings.Replace(uncle.Number, "0x", "", -1), 16, 64)
	if err != nil {
		return err
	}
	era := GetBlockEra(big.NewInt(height), cfg.Ecip1017EraRounds)
	reward := getUncleReward(new(big.Int).SetInt64(uncleHeight), new(big.Int).SetInt64(height), era, getConstReward(era))
	candidate.Height = height
	candidate.UncleHeight = uncleHeight
	candidate.Orphan = false
	candidate.Hash = uncle.Hash
	candidate.Reward = reward
	return nil
}

func (u *BlockUnlocker) unlockPendingBlocks() {
	if u.halt {
		log.Println("Unlocking suspended due to last critical error:", u.lastFail)
		return
	}

	current, err := u.rpc.GetPendingBlock()
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Unable to get current blockchain height from node: %v", err)
		return
	}
	currentHeight, err := strconv.ParseInt(strings.Replace(current.Number, "0x", "", -1), 16, 64)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Can't parse pending block number: %v", err)
		return
	}

	candidates, err := u.backend.GetCandidates(currentHeight - u.config.ImmatureDepth)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Failed to get block candidates from backend: %v", err)
		return
	}

	if len(candidates) == 0 {
		log.Println("No block candidates to unlock")
		return
	}

	result, err := u.unlockCandidates(candidates)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Failed to unlock blocks: %v", err)
		return
	}
	log.Printf("Immature %v blocks, %v uncles, %v orphans", result.blocks, result.uncles, result.orphans)

	err = u.backend.WritePendingOrphans(result.orphanedBlocks)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Failed to insert orphaned blocks into backend: %v", err)
		return
	} else {
		log.Printf("Inserted %v orphaned blocks to backend", result.orphans)
	}

	totalRevenue := new(big.Rat)
	totalMinersProfit := new(big.Rat)
	totalPoolProfit := new(big.Rat)

	for _, block := range result.maturedBlocks {
		revenue, minersProfit, poolProfit, roundRewards, err := u.calculateRewards(block)
		if err != nil {
			u.halt = true
			u.lastFail = err
			log.Printf("Failed to calculate rewards for round %v: %v", block.RoundKey(), err)
			return
		}
		err = u.backend.WriteImmatureBlock(block, roundRewards)
		if err != nil {
			u.halt = true
			u.lastFail = err
			log.Printf("Failed to credit rewards for round %v: %v", block.RoundKey(), err)
			return
		}
		totalRevenue.Add(totalRevenue, revenue)
		totalMinersProfit.Add(totalMinersProfit, minersProfit)
		totalPoolProfit.Add(totalPoolProfit, poolProfit)

		logEntry := fmt.Sprintf(
			"IMMATURE %v: revenue %v, miners profit %v, pool profit: %v",
			block.RoundKey(),
			util.FormatRatReward(revenue),
			util.FormatRatReward(minersProfit),
			util.FormatRatReward(poolProfit),
		)
		entries := []string{logEntry}
		for login, reward := range roundRewards {
			entries = append(entries, fmt.Sprintf("\tREWARD %v: %v: %v Shannon", block.RoundKey(), login, reward))
		}
		log.Println(strings.Join(entries, "\n"))
	}

	log.Printf(
		"IMMATURE SESSION: revenue %v, miners profit %v, pool profit: %v",
		util.FormatRatReward(totalRevenue),
		util.FormatRatReward(totalMinersProfit),
		util.FormatRatReward(totalPoolProfit),
	)
}

func (u *BlockUnlocker) unlockAndCreditMiners() {
	if u.halt {
		log.Println("Unlocking suspended due to last critical error:", u.lastFail)
		return
	}

	current, err := u.rpc.GetPendingBlock()
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Unable to get current blockchain height from node: %v", err)
		return
	}
	currentHeight, err := strconv.ParseInt(strings.Replace(current.Number, "0x", "", -1), 16, 64)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Can't parse pending block number: %v", err)
		return
	}

	immature, err := u.backend.GetImmatureBlocks(currentHeight - u.config.Depth)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Failed to get block candidates from backend: %v", err)
		return
	}

	if len(immature) == 0 {
		log.Println("No immature blocks to credit miners")
		return
	}

	result, err := u.unlockCandidates(immature)
	if err != nil {
		u.halt = true
		u.lastFail = err
		log.Printf("Failed to unlock blocks: %v", err)
		return
	}
	log.Printf("Unlocked %v blocks, %v uncles, %v orphans", result.blocks, result.uncles, result.orphans)

	for _, block := range result.orphanedBlocks {
		err = u.backend.WriteOrphan(block)
		if err != nil {
			u.halt = true
			u.lastFail = err
			log.Printf("Failed to insert orphaned block into backend: %v", err)
			return
		}
	}
	log.Printf("Inserted %v orphaned blocks to backend", result.orphans)

	totalRevenue := new(big.Rat)
	totalMinersProfit := new(big.Rat)
	totalPoolProfit := new(big.Rat)

	for _, block := range result.maturedBlocks {
		revenue, minersProfit, poolProfit, roundRewards, err := u.calculateRewards(block)
		if err != nil {
			u.halt = true
			u.lastFail = err
			log.Printf("Failed to calculate rewards for round %v: %v", block.RoundKey(), err)
			return
		}
		err = u.backend.WriteMaturedBlock(block, roundRewards)
		if err != nil {
			u.halt = true
			u.lastFail = err
			log.Printf("Failed to credit rewards for round %v: %v", block.RoundKey(), err)
			return
		}
		totalRevenue.Add(totalRevenue, revenue)
		totalMinersProfit.Add(totalMinersProfit, minersProfit)
		totalPoolProfit.Add(totalPoolProfit, poolProfit)

		logEntry := fmt.Sprintf(
			"MATURED %v: revenue %v, miners profit %v, pool profit: %v",
			block.RoundKey(),
			util.FormatRatReward(revenue),
			util.FormatRatReward(minersProfit),
			util.FormatRatReward(poolProfit),
		)
		entries := []string{logEntry}
		for login, reward := range roundRewards {
			entries = append(entries, fmt.Sprintf("\tREWARD %v: %v: %v Shannon", block.RoundKey(), login, reward))
		}
		log.Println(strings.Join(entries, "\n"))
	}

	log.Printf(
		"MATURE SESSION: revenue %v, miners profit %v, pool profit: %v",
		util.FormatRatReward(totalRevenue),
		util.FormatRatReward(totalMinersProfit),
		util.FormatRatReward(totalPoolProfit),
	)
}

func (u *BlockUnlocker) calculateRewards(block *storage.BlockData) (*big.Rat, *big.Rat, *big.Rat, map[string]int64, error) {
	revenue := new(big.Rat).SetInt(block.Reward)
	minersProfit, poolProfit := chargeFee(revenue, u.config.PoolFee)

	shares, err := u.backend.GetRoundShares(block.RoundHeight, block.Nonce)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	// Use the actual sum of round shares as the reward denominator rather than
	// the block's cached TotalShares, so per-miner rewards always sum to exactly
	// the block reward. This decouples payouts from the cached value, which lets
	// WriteBlock record the candidate atomically with the round rename.
	var totalShares int64
	for login, n := range shares {
		const maxInt64 = int64(^uint64(0) >> 1)
		if n < 0 {
			return nil, nil, nil, nil, fmt.Errorf("negative round shares for miner %q: %d", login, n)
		}
		if n > maxInt64-totalShares {
			return nil, nil, nil, nil, fmt.Errorf("round share total overflows int64")
		}
		totalShares += n
	}

	rewards, err := calculateRewardsForShares(shares, totalShares, minersProfit)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	if block.ExtraReward != nil {
		extraReward := new(big.Rat).SetInt(block.ExtraReward)
		poolProfit.Add(poolProfit, extraReward)
		revenue.Add(revenue, extraReward)
	}

	if len(u.config.PoolFeeAddress) != 0 {
		address := strings.ToLower(u.config.PoolFeeAddress)
		// Reconcile the pool credit against rounded total revenue. Miner
		// credits are rounded as one aggregate by calculateRewardsForShares;
		// assigning the remaining whole-Shannon units here prevents independent
		// rounding of miners and pool from creating or destroying value.
		var minerTotal int64
		const maxInt64 = int64(^uint64(0) >> 1)
		for login, amount := range rewards {
			if amount < 0 || amount > maxInt64-minerTotal {
				return nil, nil, nil, nil, fmt.Errorf("miner reward total overflows int64 Shannon at %q", login)
			}
			minerTotal += amount
		}
		totalRevenue, err := weiToShannonInt64(revenue)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if totalRevenue < minerTotal {
			return nil, nil, nil, nil, fmt.Errorf("rounded revenue %d Shannon is below miner credits %d Shannon", totalRevenue, minerTotal)
		}
		poolFee := totalRevenue - minerTotal
		if rewards[address] < 0 || poolFee > maxInt64-rewards[address] {
			return nil, nil, nil, nil, fmt.Errorf("pool fee credit overflows int64 Shannon")
		}
		rewards[address] += poolFee
	}

	return revenue, minersProfit, poolProfit, rewards, nil
}

func calculateRewardsForShares(shares map[string]int64, total int64, reward *big.Rat) (map[string]int64, error) {
	rewards := make(map[string]int64)
	if reward == nil {
		return nil, fmt.Errorf("cannot distribute a nil reward")
	}
	if reward.Sign() < 0 {
		return nil, fmt.Errorf("cannot distribute a negative reward")
	}
	if len(shares) == 0 {
		if reward.Sign() == 0 {
			return rewards, nil
		}
		return nil, fmt.Errorf("cannot distribute positive reward without round shares")
	}
	if total <= 0 {
		return nil, fmt.Errorf("cannot distribute reward over %d total shares", total)
	}

	type allocation struct {
		login     string
		amount    int64
		remainder *big.Rat
	}
	allocations := make([]allocation, 0, len(shares))
	var floorTotal int64
	const maxInt64 = int64(^uint64(0) >> 1)

	shannonReward := new(big.Rat).Quo(new(big.Rat).Set(reward), new(big.Rat).SetInt(util.Shannon))
	for login, n := range shares {
		if n < 0 {
			return nil, fmt.Errorf("negative round shares for miner %q: %d", login, n)
		}
		exact := new(big.Rat).Mul(shannonReward, big.NewRat(n, total))
		whole := new(big.Int).Quo(exact.Num(), exact.Denom())
		if !whole.IsInt64() {
			return nil, fmt.Errorf("worker %s: reward exceeds int64 Shannon", login)
		}
		amount := whole.Int64()
		if amount > maxInt64-floorTotal {
			return nil, fmt.Errorf("total miner reward overflows int64 Shannon")
		}
		floorTotal += amount
		remainder := new(big.Rat).Sub(exact, new(big.Rat).SetInt(whole))
		allocations = append(allocations, allocation{login: login, amount: amount, remainder: remainder})
	}

	targetTotal, err := weiToShannonInt64(reward)
	if err != nil {
		return nil, err
	}
	if targetTotal < floorTotal {
		return nil, fmt.Errorf("rounded miner total %d is below allocated floor total %d", targetTotal, floorTotal)
	}
	leftover := targetTotal - floorTotal
	if leftover > int64(len(allocations)) {
		return nil, fmt.Errorf("invalid largest-remainder balance: %d Shannon across %d miners", leftover, len(allocations))
	}

	// Largest fractional remainder wins; address order breaks ties deterministically.
	sort.Slice(allocations, func(i, j int) bool {
		cmp := allocations[i].remainder.Cmp(allocations[j].remainder)
		if cmp == 0 {
			return allocations[i].login < allocations[j].login
		}
		return cmp > 0
	})
	for i := int64(0); i < leftover; i++ {
		if allocations[i].amount == maxInt64 {
			return nil, fmt.Errorf("worker %s: reward overflows int64 Shannon", allocations[i].login)
		}
		allocations[i].amount++
	}
	for _, item := range allocations {
		rewards[item.login] = item.amount
	}
	return rewards, nil
}

// Returns new value after fee deduction and fee value.
func chargeFee(value *big.Rat, fee float64) (*big.Rat, *big.Rat) {
	feeDecimal, ok := new(big.Rat).SetString(strconv.FormatFloat(fee, 'f', -1, 64))
	if !ok {
		return new(big.Rat).Set(value), new(big.Rat)
	}
	feePercent := new(big.Rat).Quo(feeDecimal, big.NewRat(100, 1))
	feeValue := new(big.Rat).Mul(value, feePercent)
	return new(big.Rat).Sub(value, feeValue), feeValue
}

func weiToShannonInt64(wei *big.Rat) (int64, error) {
	shannon := new(big.Rat).SetInt(util.Shannon)
	inShannon := new(big.Rat).Quo(wei, shannon)
	str := inShannon.FloatString(0)
	// Guard the conversion: with ETC amounts a reward always fits int64 Shannon,
	// but if it ever didn't, ParseInt would clamp and silently corrupt a balance.
	// Fail loudly instead so the caller halts the round rather than crediting it.
	value, err := strconv.ParseInt(str, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("reward %s Shannon does not fit in int64: %w", str, err)
	}
	return value, nil
}

// GetRewardByEra gets a block reward at disinflation rate.
// Constants MaxBlockReward, DisinflationRateQuotient, and DisinflationRateDivisor assumed.
func GetBlockWinnerRewardByEra(era *big.Int, blockReward *big.Int) *big.Int {
	if era.Cmp(big.NewInt(0)) == 0 {
		return new(big.Int).Set(blockReward)
	}

	// MaxBlockReward _r_ * (4/5)**era == MaxBlockReward * (4**era) / (5**era)
	// since (q/d)**n == q**n / d**n
	// qed
	var q, d, r *big.Int = new(big.Int), new(big.Int), new(big.Int)

	q.Exp(disinflationRateQuotient, era, nil)
	d.Exp(disinflationRateDivisor, era, nil)

	r.Mul(blockReward, q)
	r.Div(r, d)

	return r
}

// GetBlockEra gets which "Era" a given block is within, given an era length (ecip-1017 has era=5,000,000 blocks)
// Returns a zero-index era number, so "Era 1": 0, "Era 2": 1, "Era 3": 2 ...
func GetBlockEra(blockNum, eraLength *big.Int) *big.Int {
	// If genesis block or impossible negative-numbered block, return zero-val.
	if blockNum.Sign() < 1 {
		return new(big.Int)
	}

	remainder := big.NewInt(0).Mod(big.NewInt(0).Sub(blockNum, big.NewInt(1)), eraLength)
	base := big.NewInt(0).Sub(blockNum, remainder)

	d := big.NewInt(0).Div(base, eraLength)
	dremainder := big.NewInt(0).Mod(d, big.NewInt(1))

	return new(big.Int).Sub(d, dremainder)
}

func getConstReward(era *big.Int) *big.Int {
	var blockReward = homesteadReward
	wr := GetBlockWinnerRewardByEra(era, blockReward)
	return wr
}

func getRewardForUncle(blockReward *big.Int) *big.Int {
	return new(big.Int).Div(blockReward, big32) //return new(big.Int).Div(reward, new(big.Int).SetInt64(32))
}

func getUncleReward(uHeight *big.Int, height *big.Int, era *big.Int, reward *big.Int) *big.Int {
	// Era 1 (index 0):
	//   An extra reward to the winning miner for including uncles as part of the block, in the form of an extra 1/32 (0.15625ETC) per uncle included, up to a maximum of two (2) uncles.
	if era.Cmp(big.NewInt(0)) == 0 {
		r := new(big.Int)
		r.Add(uHeight, big8) // 2,534,998 + 8              = 2,535,006
		r.Sub(r, height)     // 2,535,006 - 2,534,999        = 7
		r.Mul(r, reward)     // 7 * 5e+18               = 35e+18
		r.Div(r, big8)       // 35e+18 / 8                            = 7/8 * 5e+18

		return r
	}
	return getRewardForUncle(reward)
}

func parseRPCQuantity(value string) (*big.Int, error) {
	if !strings.HasPrefix(value, "0x") || len(value) <= 2 {
		return nil, fmt.Errorf("invalid hexadecimal quantity %q", value)
	}
	n, ok := new(big.Int).SetString(value[2:], 16)
	if !ok || n.Sign() < 0 {
		return nil, fmt.Errorf("invalid hexadecimal quantity %q", value)
	}
	return n, nil
}

func (u *BlockUnlocker) getExtraRewardForTx(block *rpc.GetBlockReply) (*big.Int, error) {
	amount := new(big.Int)
	if block == nil {
		return nil, fmt.Errorf("cannot calculate transaction fees for a nil block")
	}
	if len(block.Transactions) > 0 && (block.Hash == "" || block.Number == "") {
		return nil, fmt.Errorf("canonical block hash and height are required to verify transaction receipts")
	}

	for _, tx := range block.Transactions {
		receipt, err := u.rpc.GetTxReceipt(tx.Hash)
		if err != nil {
			return nil, err
		}
		if receipt == nil {
			return nil, fmt.Errorf("missing receipt for transaction %s in block %s", tx.Hash, block.Hash)
		}
		if !receipt.Confirmed() || receipt.BlockNumber == "" {
			return nil, fmt.Errorf("transaction %s has an unconfirmed or incomplete receipt", tx.Hash)
		}
		if !strings.EqualFold(receipt.TxHash, tx.Hash) || !strings.EqualFold(receipt.BlockHash, block.Hash) ||
			!strings.EqualFold(receipt.BlockNumber, block.Number) {
			return nil, fmt.Errorf("transaction %s receipt does not match canonical block %s at %s", tx.Hash, block.Hash, block.Number)
		}
		gasUsed, err := parseRPCQuantity(receipt.GasUsed)
		if err != nil {
			return nil, fmt.Errorf("invalid gasUsed for transaction %s: %w", tx.Hash, err)
		}
		gasPrice, err := parseRPCQuantity(tx.GasPrice)
		if err != nil {
			return nil, fmt.Errorf("invalid gasPrice for transaction %s: %w", tx.Hash, err)
		}
		// Failed transactions still consume gas; status 0x0 is therefore
		// included in the miner fee calculation just like status 0x1.
		fee := new(big.Int).Mul(gasUsed, gasPrice)
		amount.Add(amount, fee)
	}
	return amount, nil
}
