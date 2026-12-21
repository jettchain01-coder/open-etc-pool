package storage

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/etclabscore/open-etc-pool/util"
)

// The pool runs as a long-lived daemon with no request-scoped contexts, so a
// single background context is used for all Redis commands.
var ctx = context.Background()

type Config struct {
	Endpoint string `json:"endpoint"`
	Password string `json:"password"`
	Database int64  `json:"database"`
	PoolSize int    `json:"poolSize"`
}

type RedisClient struct {
	client *redis.Client
	prefix string
}

type BlockData struct {
	Height         int64    `json:"height"`
	Timestamp      int64    `json:"timestamp"`
	Difficulty     *big.Int `json:"difficulty"`
	TotalShares    int64    `json:"shares"`
	Uncle          bool     `json:"uncle"`
	UncleHeight    int64    `json:"uncleHeight"`
	Orphan         bool     `json:"orphan"`
	Hash           string   `json:"hash"`
	Nonce          string   `json:"-"`
	PowHash        string   `json:"-"`
	MixDigest      string   `json:"-"`
	Reward         *big.Int `json:"-"`
	ExtraReward    *big.Int `json:"-"`
	ImmatureReward string   `json:"-"`
	RewardString   string   `json:"reward"`
	RoundHeight    int64    `json:"-"`
	candidateKey   string
	immatureKey    string
}

func (b *BlockData) RewardInShannon() int64 {
	reward := new(big.Int).Div(b.Reward, util.Shannon)
	return reward.Int64()
}

func (b *BlockData) serializeHash() string {
	if len(b.Hash) > 0 {
		return b.Hash
	} else {
		return "0x0"
	}
}

func (b *BlockData) RoundKey() string {
	return join(b.RoundHeight, b.Hash)
}

func (b *BlockData) key() string {
	return join(b.UncleHeight, b.Orphan, b.Nonce, b.serializeHash(), b.Timestamp, b.Difficulty, b.TotalShares, b.Reward, b.PowHash, b.MixDigest)
}

type Miner struct {
	LastBeat  int64 `json:"lastBeat"`
	HR        int64 `json:"hr"`
	Offline   bool  `json:"offline"`
	startedAt int64
}

type Worker struct {
	Miner
	TotalHR int64 `json:"hr2"`
}

func NewRedisClient(cfg *Config, prefix string) *RedisClient {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Endpoint,
		Password: cfg.Password,
		DB:       int(cfg.Database),
		PoolSize: cfg.PoolSize,
	})
	return &RedisClient{client: client, prefix: prefix}
}

func (r *RedisClient) Client() *redis.Client {
	return r.client
}

func (r *RedisClient) Check() (string, error) {
	return r.client.Ping(ctx).Result()
}

func (r *RedisClient) BgSave() (string, error) {
	return r.client.BgSave(ctx).Result()
}

// Always returns list of addresses. If Redis fails it will return empty list.
func (r *RedisClient) GetBlacklist() ([]string, error) {
	cmd := r.client.SMembers(ctx, r.formatKey("blacklist"))
	if cmd.Err() != nil {
		return []string{}, cmd.Err()
	}
	return cmd.Val(), nil
}

// Always returns list of IPs. If Redis fails it will return empty list.
func (r *RedisClient) GetWhitelist() ([]string, error) {
	cmd := r.client.SMembers(ctx, r.formatKey("whitelist"))
	if cmd.Err() != nil {
		return []string{}, cmd.Err()
	}
	return cmd.Val(), nil
}

func (r *RedisClient) WriteNodeState(id string, height uint64, diff *big.Int) error {
	now := util.MakeTimestamp() / 1000

	_, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.HSet(ctx, r.formatKey("nodes"), join(id, "name"), id)
		tx.HSet(ctx, r.formatKey("nodes"), join(id, "height"), strconv.FormatUint(height, 10))
		tx.HSet(ctx, r.formatKey("nodes"), join(id, "difficulty"), diff.String())
		tx.HSet(ctx, r.formatKey("nodes"), join(id, "lastBeat"), strconv.FormatInt(now, 10))
		return nil
	})
	return err
}

func (r *RedisClient) GetNodeStates() ([]map[string]interface{}, error) {
	cmd := r.client.HGetAll(ctx, r.formatKey("nodes"))
	if cmd.Err() != nil {
		return nil, cmd.Err()
	}
	m := make(map[string]map[string]interface{})
	for key, value := range cmd.Val() {
		parts := strings.Split(key, ":")
		if val, ok := m[parts[0]]; ok {
			val[parts[1]] = value
		} else {
			node := make(map[string]interface{})
			node[parts[1]] = value
			m[parts[0]] = node
		}
	}
	v := make([]map[string]interface{}, len(m), len(m))
	i := 0
	for _, value := range m {
		v[i] = value
		i++
	}
	return v, nil
}

// chartSample appends a time-series point (a ":"-joined tuple scored by ts) no
// more often than sampleInterval, and trims the series to window.
func (r *RedisClient) chartSample(key string, ts int64, member string, sampleInterval, window time.Duration, expire bool) error {
	if newest := r.client.ZRevRangeWithScores(ctx, key, 0, 0).Val(); len(newest) > 0 {
		if ts-int64(newest[0].Score) < int64(sampleInterval.Seconds()) {
			return nil
		}
	}
	_, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.ZAdd(ctx, key, redis.Z{Score: float64(ts), Member: member})
		tx.ZRemRangeByScore(ctx, key, "-inf", fmt.Sprint("(", ts-int64(window.Seconds())))
		if expire {
			tx.Expire(ctx, key, window*2)
		}
		return nil
	})
	return err
}

func chartPoints(cmd *redis.ZSliceCmd, fields ...string) []map[string]interface{} {
	out := []map[string]interface{}{}
	for _, z := range cmd.Val() {
		parts := strings.Split(z.Member.(string), ":")
		if len(parts) < len(fields) {
			continue
		}
		point := make(map[string]interface{}, len(fields))
		for i, name := range fields {
			n, _ := strconv.ParseInt(parts[i], 10, 64)
			point[name] = n
		}
		out = append(out, point)
	}
	return out
}

// WritePoolChart records a pool-wide sample (hashrate, miners online) at ts.
func (r *RedisClient) WritePoolChart(ts, hashrate, miners int64, sampleInterval, window time.Duration) error {
	return r.chartSample(r.formatKey("charts", "pool"), ts, join(ts, hashrate, miners), sampleInterval, window, false)
}

// GetPoolChart returns the pool chart samples, oldest first.
func (r *RedisClient) GetPoolChart() []map[string]interface{} {
	return chartPoints(r.client.ZRangeWithScores(ctx, r.formatKey("charts", "pool"), 0, -1), "x", "hashrate", "minersOnline")
}

// WriteMinerChart records a per-miner hashrate sample at ts. The key expires so
// an inactive miner's series is reclaimed.
func (r *RedisClient) WriteMinerChart(login string, ts, hashrate int64, sampleInterval, window time.Duration) error {
	return r.chartSample(r.formatKey("charts", "miner", login), ts, join(ts, hashrate), sampleInterval, window, true)
}

// GetMinerChart returns a miner's hashrate samples, oldest first.
func (r *RedisClient) GetMinerChart(login string) []map[string]interface{} {
	return chartPoints(r.client.ZRangeWithScores(ctx, r.formatKey("charts", "miner", login), 0, -1), "x", "hashrate")
}

func (r *RedisClient) checkPoWExist(height uint64, params []string) (bool, error) {
	// Sweep PoW backlog for previous blocks, we have 3 templates back in RAM.
	// Skip when height <= 8 so height-8 doesn't underflow (uint64) to a huge score
	// and prune the whole dedup set, briefly disabling duplicate-share detection.
	if height > 8 {
		r.client.ZRemRangeByScore(ctx, r.formatKey("pow"), "-inf", fmt.Sprint("(", height-8))
	}
	val, err := r.client.ZAdd(ctx, r.formatKey("pow"), redis.Z{Score: float64(height), Member: strings.Join(params, ":")}).Result()
	return val == 0, err
}

func (r *RedisClient) WriteShare(login, id string, params []string, diff int64, height uint64, window time.Duration) (bool, error) {
	if len(params) != 3 {
		return false, fmt.Errorf("invalid proof parameters: expected 3, got %d", len(params))
	}
	if diff <= 0 {
		return false, fmt.Errorf("invalid share difficulty")
	}
	powKey := r.formatKey("pow")
	proof := strings.Join(params, ":")

	const maxRetries = 20
	for attempt := 0; attempt < maxRetries; attempt++ {
		exist := false

		if height > 8 {
			if err := r.client.ZRemRangeByScore(ctx, powKey, "-inf", fmt.Sprint("(", height-8)).Err(); err != nil {
				return false, err
			}
		}
		err := r.client.Watch(ctx, func(tx *redis.Tx) error {
			_, err := tx.ZScore(ctx, powKey, proof).Result()
			if err == nil {
				exist = true
				return nil
			}
			if err != redis.Nil {
				return err
			}

			ms := util.MakeTimestamp()
			ts := ms / 1000

			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.ZAddNX(ctx, powKey, redis.Z{Score: float64(height), Member: proof})
				r.writeShare(pipe, ms, ts, login, id, diff, window)
				pipe.HIncrBy(ctx, r.formatKey("stats"), "roundShares", diff)
				return nil
			})
			return err
		}, powKey)

		if err == redis.TxFailedErr {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		return exist, err
	}

	return false, fmt.Errorf("WriteShare: Redis transaction conflict after %d retries", maxRetries)
}

// HasBlockProofOrHash checks whether a submitted proof is already represented
// in the recent proof set, candidate queue, or canonical block history. The
// hash check keeps journal replay idempotent even after the short PoW dedupe
// window has expired.
func (r *RedisClient) HasBlockProofOrHash(params []string, blockHash string, height uint64) (bool, error) {
	if len(params) != 3 {
		return false, fmt.Errorf("block proof must contain nonce, pow hash, and mix digest")
	}
	proof := strings.Join(params, ":")
	indexed, err := r.client.SIsMember(ctx, r.formatKey("blocks", "proofs"), proof).Result()
	if err != nil {
		return false, err
	}
	if indexed {
		return true, nil
	}
	if _, err := r.client.ZScore(ctx, r.formatKey("pow"), proof).Result(); err == nil {
		return true, nil
	} else if err != redis.Nil {
		return false, err
	}
	candidates, err := r.client.ZRange(ctx, r.formatKey("blocks", "candidates"), 0, -1).Result()
	if err != nil {
		return false, err
	}
	prefix := proof + ":"
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate, prefix) {
			return true, nil
		}
	}
	for _, key := range []string{r.formatKey("blocks", "immature"), r.formatKey("blocks", "matured")} {
		rows, err := r.client.ZRangeWithScores(ctx, key, 0, -1).Result()
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			member, ok := row.Member.(string)
			if !ok {
				continue
			}
			fields := strings.Split(member, ":")
			if len(fields) < 4 {
				continue
			}
			if blockHash != "" && strings.EqualFold(fields[3], blockHash) {
				return true, nil
			}
			if len(fields) >= 10 && fields[8] != "" && fields[9] != "" {
				if strings.EqualFold(fields[2], params[0]) && strings.EqualFold(fields[8], params[1]) && strings.EqualFold(fields[9], params[2]) {
					return true, nil
				}
				continue
			}
			// Legacy records lack proof fields; retain the conservative nonce and height guard.
			if strings.EqualFold(fields[2], params[0]) {
				storedHeight := uint64(row.Score)
				low := uint64(0)
				if height > 16 {
					low = height - 16
				}
				if storedHeight >= low && (storedHeight <= height || storedHeight-height <= 16) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

func (r *RedisClient) WriteBlock(login, id string, params []string, diff int64, roundDiff *big.Int, height uint64, window time.Duration) (bool, error) {
	if len(params) != 3 {
		return false, fmt.Errorf("invalid proof parameters: expected 3, got %d", len(params))
	}
	if diff <= 0 {
		return false, fmt.Errorf("invalid share difficulty")
	}
	if roundDiff == nil || roundDiff.Sign() <= 0 {
		return false, fmt.Errorf("invalid network difficulty")
	}
	powKey := r.formatKey("pow")
	proofIndexKey := r.formatKey("blocks", "proofs")
	candidatesKey := r.formatKey("blocks", "candidates")
	immatureKey := r.formatKey("blocks", "immature")
	maturedKey := r.formatKey("blocks", "matured")
	roundKey := r.formatKey("shares", "roundCurrent")
	proof := strings.Join(params, ":")

	const maxRetries = 20
	for attempt := 0; attempt < maxRetries; attempt++ {
		exist := false

		err := r.client.Watch(ctx, func(tx *redis.Tx) error {
			duplicate, err := tx.SIsMember(ctx, proofIndexKey, proof).Result()
			if err != nil {
				return err
			}
			if !duplicate {
				_, err = tx.ZScore(ctx, powKey, proof).Result()
				if err == nil {
					duplicate = true
				} else if err != redis.Nil {
					return err
				}
			}
			if !duplicate {
				candidates, err := tx.ZRange(ctx, candidatesKey, 0, -1).Result()
				if err != nil {
					return err
				}
				prefix := proof + ":"
				for _, candidate := range candidates {
					if strings.HasPrefix(candidate, prefix) {
						duplicate = true
						break
					}
				}
			}
			if !duplicate {
				for _, key := range []string{immatureKey, maturedKey} {
					rows, err := tx.ZRangeWithScores(ctx, key, 0, -1).Result()
					if err != nil {
						return err
					}
					for _, row := range rows {
						member, ok := row.Member.(string)
						if !ok {
							continue
						}
						fields := strings.Split(member, ":")
						if len(fields) < 4 {
							continue
						}
						if len(fields) >= 10 && fields[8] != "" && fields[9] != "" {
							if strings.EqualFold(fields[2], params[0]) &&
								strings.EqualFold(fields[8], params[1]) &&
								strings.EqualFold(fields[9], params[2]) {
								duplicate = true
								break
							}
							continue
						}
						if strings.EqualFold(fields[2], params[0]) {
							storedHeight := uint64(row.Score)
							low := uint64(0)
							if height > 16 {
								low = height - 16
							}
							if storedHeight >= low &&
								(storedHeight <= height || storedHeight-height <= 16) {
								duplicate = true
								break
							}
						}
					}
					if duplicate {
						break
					}
				}
			}
			if duplicate {
				exist = true
				return nil
			}

			roundCurrent, err := tx.HGetAll(ctx, roundKey).Result()
			if err != nil {
				return err
			}

			if diff <= 0 {
				return fmt.Errorf("invalid block share difficulty")
			}

			totalShares := diff
			maxInt64 := int64(^uint64(0) >> 1)
			for miner, v := range roundCurrent {
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil {
					return fmt.Errorf("invalid share count for miner %q: %w", miner, err)
				}
				if n < 0 {
					return fmt.Errorf("negative share count for miner %q", miner)
				}
				if totalShares > maxInt64-n {
					return fmt.Errorf("total round shares overflow int64")
				}
				totalShares += n
			}

			ms := util.MakeTimestamp()
			ts := ms / 1000
			candidate := join(proof, ts, roundDiff, totalShares)

			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				if height > 8 {
					pipe.ZRemRangeByScore(ctx, powKey, "-inf", fmt.Sprint("(", height-8))
				}
				pipe.ZAddNX(ctx, powKey, redis.Z{Score: float64(height), Member: proof})
				r.writeShare(pipe, ms, ts, login, id, diff, window)
				pipe.HSet(ctx, r.formatKey("stats"), "lastBlockFound", strconv.FormatInt(ts, 10))
				pipe.HDel(ctx, r.formatKey("stats"), "roundShares")
				pipe.ZIncrBy(ctx, r.formatKey("finders"), 1, login)
				pipe.HIncrBy(ctx, r.formatKey("miners", login), "blocksFound", 1)
				pipe.Rename(ctx, roundKey, r.formatRound(int64(height), params[0]))
				pipe.SAdd(ctx, proofIndexKey, proof)
				pipe.ZAdd(ctx, r.formatKey("blocks", "candidates"), redis.Z{Score: float64(height), Member: candidate})
				return nil
			})
			return err
		}, powKey, roundKey, proofIndexKey, candidatesKey, immatureKey, maturedKey)

		if err == redis.TxFailedErr {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		return exist, err
	}

	return false, fmt.Errorf("WriteBlock: Redis transaction conflict after %d retries", maxRetries)
}

func (r *RedisClient) writeShare(tx redis.Pipeliner, ms, ts int64, login, id string, diff int64, expire time.Duration) {
	tx.HIncrBy(ctx, r.formatKey("shares", "roundCurrent"), login, diff)
	tx.ZAdd(ctx, r.formatKey("hashrate"), redis.Z{Score: float64(ts), Member: join(diff, login, id, ms)})
	tx.ZAdd(ctx, r.formatKey("hashrate", login), redis.Z{Score: float64(ts), Member: join(diff, id, ms)})
	tx.Expire(ctx, r.formatKey("hashrate", login), expire) // Will delete hashrates for miners that gone
	tx.HSet(ctx, r.formatKey("miners", login), "lastShare", strconv.FormatInt(ts, 10))
}

func (r *RedisClient) formatKey(args ...interface{}) string {
	return join(r.prefix, join(args...))
}

func (r *RedisClient) formatRound(height int64, nonce string) string {
	return r.formatKey("shares", "round"+strconv.FormatInt(height, 10), nonce)
}

func join(args ...interface{}) string {
	s := make([]string, len(args))
	for i, v := range args {
		switch v.(type) {
		case string:
			s[i] = v.(string)
		case int64:
			s[i] = strconv.FormatInt(v.(int64), 10)
		case uint64:
			s[i] = strconv.FormatUint(v.(uint64), 10)
		case float64:
			s[i] = strconv.FormatFloat(v.(float64), 'f', 0, 64)
		case bool:
			if v.(bool) {
				s[i] = "1"
			} else {
				s[i] = "0"
			}
		case *big.Int:
			n := v.(*big.Int)
			if n != nil {
				s[i] = n.String()
			} else {
				s[i] = "0"
			}
		default:
			panic("Invalid type specified for conversion")
		}
	}
	return strings.Join(s, ":")
}

func (r *RedisClient) GetCandidates(maxHeight int64) ([]*BlockData, error) {
	option := &redis.ZRangeBy{Min: "0", Max: strconv.FormatInt(maxHeight, 10)}
	cmd := r.client.ZRangeByScoreWithScores(ctx, r.formatKey("blocks", "candidates"), option)
	if cmd.Err() != nil {
		return nil, cmd.Err()
	}
	return convertCandidateResults(cmd), nil
}

func (r *RedisClient) GetImmatureBlocks(maxHeight int64) ([]*BlockData, error) {
	option := &redis.ZRangeBy{Min: "0", Max: strconv.FormatInt(maxHeight, 10)}
	cmd := r.client.ZRangeByScoreWithScores(ctx, r.formatKey("blocks", "immature"), option)
	if cmd.Err() != nil {
		return nil, cmd.Err()
	}
	return convertBlockResults(cmd), nil
}

func (r *RedisClient) GetRoundShares(height int64, nonce string) (map[string]int64, error) {
	result := make(map[string]int64)
	cmd := r.client.HGetAll(ctx, r.formatRound(height, nonce))
	sharesMap, err := cmd.Result()
	if err != nil {
		return nil, err
	}
	for login, v := range sharesMap {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid round share for miner %q: %w", login, err)
		}
		if n < 0 {
			return nil, fmt.Errorf("negative round share for miner %q: %d", login, n)
		}
		result[login] = n
	}
	return result, nil
}

func (r *RedisClient) GetPayees() ([]string, error) {
	payees := make(map[string]struct{})
	var result []string
	var c uint64

	for {
		var keys []string
		var err error
		keys, c, err = r.client.Scan(ctx, c, r.formatKey("miners", "*"), 100).Result()
		if err != nil {
			return nil, err
		}
		for _, row := range keys {
			login := strings.Split(row, ":")[2]
			payees[login] = struct{}{}
		}
		if c == 0 {
			break
		}
	}
	for login, _ := range payees {
		result = append(result, login)
	}
	return result, nil
}

func (r *RedisClient) GetBalance(login string) (int64, error) {
	cmd := r.client.HGet(ctx, r.formatKey("miners", login), "balance")
	if cmd.Err() == redis.Nil {
		return 0, nil
	} else if cmd.Err() != nil {
		return 0, cmd.Err()
	}
	return cmd.Int64()
}

func (r *RedisClient) LockPayouts(login string, amount int64) error {
	key := r.formatKey("payments", "lock")
	acquired, err := r.client.SetNX(ctx, key, join(login, amount), 0).Result()
	if err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("Unable to acquire lock '%s'", key)
	}
	return nil
}

func (r *RedisClient) UnlockPayouts() error {
	key := r.formatKey("payments", "lock")
	_, err := r.client.Del(ctx, key).Result()
	return err
}

func (r *RedisClient) IsPayoutsLocked() (bool, error) {
	_, err := r.client.Get(ctx, r.formatKey("payments", "lock")).Result()
	if err == redis.Nil {
		return false, nil
	} else if err != nil {
		return false, err
	} else {
		return true, nil
	}
}

type PendingPayment struct {
	Timestamp int64  `json:"timestamp"`
	Amount    int64  `json:"amount"`
	Address   string `json:"login"`
}

func (r *RedisClient) GetPendingPayments() []*PendingPayment {
	raw := r.client.ZRevRangeWithScores(ctx, r.formatKey("payments", "pending"), 0, -1)
	var result []*PendingPayment
	for _, v := range raw.Val() {
		// timestamp -> "address:amount"
		payment := PendingPayment{}
		payment.Timestamp = int64(v.Score)
		fields := strings.Split(v.Member.(string), ":")
		payment.Address = fields[0]
		payment.Amount, _ = strconv.ParseInt(fields[1], 10, 64)
		result = append(result, &payment)
	}
	return result
}

// Deduct miner's balance for payment
func (r *RedisClient) UpdateBalance(login string, amount int64) error {
	ts := util.MakeTimestamp() / 1000

	_, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.HIncrBy(ctx, r.formatKey("miners", login), "balance", (amount * -1))
		tx.HIncrBy(ctx, r.formatKey("miners", login), "pending", amount)
		tx.HIncrBy(ctx, r.formatKey("finances"), "balance", (amount * -1))
		tx.HIncrBy(ctx, r.formatKey("finances"), "pending", amount)
		tx.ZAdd(ctx, r.formatKey("payments", "pending"), redis.Z{Score: float64(ts), Member: join(login, amount)})
		return nil
	})
	return err
}

func (r *RedisClient) RollbackBalance(login string, amount int64) error {
	_, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.HIncrBy(ctx, r.formatKey("miners", login), "balance", amount)
		tx.HIncrBy(ctx, r.formatKey("miners", login), "pending", (amount * -1))
		tx.HIncrBy(ctx, r.formatKey("finances"), "balance", amount)
		tx.HIncrBy(ctx, r.formatKey("finances"), "pending", (amount * -1))
		tx.ZRem(ctx, r.formatKey("payments", "pending"), join(login, amount))
		tx.HDel(ctx, r.formatKey("payments", "pendingtx"), join(login, amount))
		tx.HDel(ctx, r.formatKey("payments", "pendingnonce"), join(login, amount))
		return nil
	})
	return err
}

// SetPendingPaymentTx records the broadcast transaction hash for the in-flight
// pending payment (there is only ever one, guarded by the global payout lock).
// It lets resolvePayouts distinguish an already-sent payout from one that never
// left the pool, so a crash between broadcasting the tx and WritePayment cannot
// be resolved by crediting the balance back and double-paying.
func (r *RedisClient) SetPendingPaymentTx(login string, amount int64, txHash string) error {
	return r.client.HSet(ctx, r.formatKey("payments", "pendingtx"), join(login, amount), txHash).Err()
}

// GetPendingPaymentTx returns the recorded broadcast tx hash for a pending
// payment, or an empty string if none was recorded (the payout was never sent).
func (r *RedisClient) GetPendingPaymentTx(login string, amount int64) (string, error) {
	txHash, err := r.client.HGet(ctx, r.formatKey("payments", "pendingtx"), join(login, amount)).Result()
	if err == redis.Nil {
		return "", nil
	}
	return txHash, err
}

func (r *RedisClient) WritePayment(login, txHash string, amount int64) error {
	ts := util.MakeTimestamp() / 1000

	_, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.HIncrBy(ctx, r.formatKey("miners", login), "pending", (amount * -1))
		tx.HIncrBy(ctx, r.formatKey("miners", login), "paid", amount)
		tx.HIncrBy(ctx, r.formatKey("finances"), "pending", (amount * -1))
		tx.HIncrBy(ctx, r.formatKey("finances"), "paid", amount)
		tx.ZAdd(ctx, r.formatKey("payments", "all"), redis.Z{Score: float64(ts), Member: join(txHash, login, amount)})
		tx.ZAdd(ctx, r.formatKey("payments", login), redis.Z{Score: float64(ts), Member: join(txHash, amount)})
		tx.ZRem(ctx, r.formatKey("payments", "pending"), join(login, amount))
		tx.HDel(ctx, r.formatKey("payments", "pendingtx"), join(login, amount))
		tx.HDel(ctx, r.formatKey("payments", "pendingnonce"), join(login, amount))
		tx.Del(ctx, r.formatKey("payments", "lock"))
		return nil
	})
	return err
}

// SetPendingPaymentNonce records the pool account nonce assigned to the in-flight
// payout, written before the tx is broadcast. resolvePayouts reconciles it
// against the chain: since the pool is the only sender, whether that nonce was
// consumed reliably says whether the payout tx went out.
func (r *RedisClient) SetPendingPaymentNonce(login string, amount int64, nonce uint64) error {
	return r.client.HSet(ctx, r.formatKey("payments", "pendingnonce"), join(login, amount), strconv.FormatUint(nonce, 10)).Err()
}

// GetPendingPaymentNonce returns the recorded payout nonce, and false if none was
// recorded (a pre-upgrade record, or a crash before the nonce was written).
func (r *RedisClient) GetPendingPaymentNonce(login string, amount int64) (uint64, bool, error) {
	v, err := r.client.HGet(ctx, r.formatKey("payments", "pendingnonce"), join(login, amount)).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	nonce, err := strconv.ParseUint(v, 10, 64)
	return nonce, true, err
}

func (r *RedisClient) WriteImmatureBlock(block *BlockData, roundRewards map[string]int64) error {
	if block == nil {
		return fmt.Errorf("cannot immature a nil block")
	}
	if block.candidateKey == "" {
		return fmt.Errorf("cannot immature block without its candidate queue key")
	}

	candidatesKey := r.formatKey("blocks", "candidates")
	creditKey := r.formatKey("credits", "immature", block.Height, block.Hash)
	maxInt64 := int64(^uint64(0) >> 1)
	totalRewards := int64(0)
	for login, amount := range roundRewards {
		if login == "" || amount < 0 || totalRewards > maxInt64-amount {
			return fmt.Errorf("invalid or overflowing immature reward for %q", login)
		}
		totalRewards += amount
	}

	// Candidate membership is the one-time processing gate. WATCH protects
	// candidate removal and all reward credits as one retry-safe transition.
	const maxRetries = 100
	for attempt := 0; attempt < maxRetries; attempt++ {
		err := r.client.Watch(ctx, func(tx *redis.Tx) error {
			_, err := tx.ZScore(ctx, candidatesKey, block.candidateKey).Result()
			if err == redis.Nil {
				// Already processed or no longer a candidate: do not credit again.
				return nil
			}
			if err != nil {
				return err
			}
			if existing, err := tx.Exists(ctx, creditKey).Result(); err != nil {
				return err
			} else if existing != 0 {
				// A concurrent call may have committed this candidate already.
				// Accept only an exact ledger match, and never credit it twice.
				storedRewards, err := tx.HGetAll(ctx, creditKey).Result()
				if err != nil {
					return err
				}
				if len(storedRewards) != len(roundRewards) {
					return fmt.Errorf("immature credit ledger mismatch for candidate %s", block.candidateKey)
				}
				for login, amount := range roundRewards {
					if stored, ok := storedRewards[login]; !ok || stored != strconv.FormatInt(amount, 10) {
						return fmt.Errorf("immature credit ledger mismatch for miner %s on candidate %s", login, block.candidateKey)
					}
				}
				_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
					pipe.ZRem(ctx, candidatesKey, block.candidateKey)
					return nil
				})
				return err
			}

			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				r.writeImmatureBlock(pipe, block)
				for login, amount := range roundRewards {
					pipe.HIncrBy(ctx, r.formatKey("miners", login), "immature", amount)
					pipe.HSetNX(ctx, creditKey, login, strconv.FormatInt(amount, 10))
				}
				pipe.HIncrBy(ctx, r.formatKey("finances"), "immature", totalRewards)
				return nil
			})
			return err
		}, candidatesKey, creditKey)

		if err == redis.TxFailedErr {
			continue
		}
		return err
	}
	return fmt.Errorf("immature block transaction exceeded %d retries", maxRetries)
}

func (r *RedisClient) WriteMaturedBlock(block *BlockData, roundRewards map[string]int64) error {
	if block == nil || block.immatureKey == "" {
		return fmt.Errorf("cannot mature block without its immature queue key")
	}

	creditKey := r.formatKey("credits", "immature", block.RoundHeight, block.Hash)
	immatureBlocksKey := r.formatKey("blocks", "immature")
	maturedCreditKey := r.formatKey("credits", block.Height, block.Hash)
	ts := util.MakeTimestamp() / 1000
	value := join(block.Hash, ts, block.Reward)

	const maxRetries = 20
	for attempt := 0; attempt < maxRetries; attempt++ {
		err := r.client.Watch(ctx, func(tx *redis.Tx) error {
			_, err := tx.ZScore(ctx, immatureBlocksKey, block.immatureKey).Result()
			if err == redis.Nil {
				return nil
			}
			if err != nil {
				return err
			}

			immatureCredits, err := tx.HGetAll(ctx, creditKey).Result()
			if err != nil {
				return err
			}
			if len(immatureCredits) != len(roundRewards) {
				return fmt.Errorf("immature/matured reward ledger size mismatch for block %s", block.Hash)
			}
			for login, expected := range roundRewards {
				stored, ok := immatureCredits[login]
				if !ok || stored != strconv.FormatInt(expected, 10) {
					return fmt.Errorf("immature/matured reward mismatch for miner %s", login)
				}
			}
			if existing, err := tx.Exists(ctx, maturedCreditKey).Result(); err != nil {
				return err
			} else if existing != 0 {
				return fmt.Errorf("matured credit ledger already exists for block %s", block.Hash)
			}

			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				r.writeMaturedBlock(pipe, block)
				pipe.ZAdd(ctx, r.formatKey("credits", "all"), redis.Z{
					Score: float64(block.Height), Member: value,
				})

				totalImmature := int64(0)
				for login, amountString := range immatureCredits {
					amount, parseErr := strconv.ParseInt(amountString, 10, 64)
					if parseErr != nil || amount < 0 || totalImmature > int64(^uint64(0)>>1)-amount {
						return fmt.Errorf("invalid immature credit for %s", login)
					}
					totalImmature += amount
					pipe.HIncrBy(ctx, r.formatKey("miners", login), "immature", -amount)
				}

				total := int64(0)
				for login, amount := range roundRewards {
					if amount < 0 || total > int64(^uint64(0)>>1)-amount {
						return fmt.Errorf("invalid matured reward for %s", login)
					}
					total += amount
					pipe.HIncrBy(ctx, r.formatKey("miners", login), "balance", amount)
					pipe.HSet(ctx, maturedCreditKey,
						login, strconv.FormatInt(amount, 10))
				}

				pipe.Del(ctx, creditKey)
				pipe.HIncrBy(ctx, r.formatKey("finances"), "balance", total)
				pipe.HIncrBy(ctx, r.formatKey("finances"), "immature", -totalImmature)
				pipe.HSet(ctx, r.formatKey("finances"), "lastCreditHeight",
					strconv.FormatInt(block.Height, 10))
				pipe.HSet(ctx, r.formatKey("finances"), "lastCreditHash", block.Hash)
				pipe.HIncrBy(ctx, r.formatKey("finances"), "totalMined", block.RewardInShannon())
				return nil
			})
			return err
		}, immatureBlocksKey, creditKey, maturedCreditKey)

		if err == redis.TxFailedErr {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		return err
	}

	return fmt.Errorf("WriteMaturedBlock: Redis transaction conflict after %d retries", maxRetries)
}

func (r *RedisClient) WriteOrphan(block *BlockData) error {
	if block == nil || block.immatureKey == "" {
		return fmt.Errorf("cannot orphan block without its immature queue key")
	}

	// The finalized history key serializes the Orphan flag. Set it before
	// writeMaturedBlock stores block.key(), so luck statistics classify it
	// as an orphan rather than a successfully mined block.
	block.Orphan = true

	creditKey := r.formatKey("credits", "immature", block.RoundHeight, block.Hash)
	immatureBlocksKey := r.formatKey("blocks", "immature")

	const maxRetries = 20
	for attempt := 0; attempt < maxRetries; attempt++ {
		err := r.client.Watch(ctx, func(tx *redis.Tx) error {
			_, err := tx.ZScore(ctx, immatureBlocksKey, block.immatureKey).Result()
			if err == redis.Nil {
				return nil
			}
			if err != nil {
				return err
			}

			immatureCredits, err := tx.HGetAll(ctx, creditKey).Result()
			if err != nil {
				return err
			}
			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				r.writeMaturedBlock(pipe, block)

				totalImmature := int64(0)
				for login, amountString := range immatureCredits {
					amount, parseErr := strconv.ParseInt(amountString, 10, 64)
					if parseErr != nil || amount < 0 || totalImmature > int64(^uint64(0)>>1)-amount {
						return fmt.Errorf("invalid immature credit for %s", login)
					}
					totalImmature += amount
					pipe.HIncrBy(ctx, r.formatKey("miners", login), "immature", -amount)
				}

				pipe.Del(ctx, creditKey)
				pipe.HIncrBy(ctx, r.formatKey("finances"), "immature", -totalImmature)
				return nil
			})
			return err
		}, immatureBlocksKey, creditKey)

		if err == redis.TxFailedErr {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		return err
	}

	return fmt.Errorf("WriteOrphan: Redis transaction conflict after %d retries", maxRetries)
}

func (r *RedisClient) WritePendingOrphans(blocks []*BlockData) error {
	// Each transition is atomic. If a later block fails, earlier blocks
	// can safely be encountered again when the batch is retried.
	const stageOrphanScript = `
local candidatesType = redis.call('TYPE', KEYS[1]).ok
local immatureType = redis.call('TYPE', KEYS[2]).ok
if candidatesType ~= 'none' and candidatesType ~= 'zset' then return -4 end
if immatureType ~= 'none' and immatureType ~= 'zset' then return -5 end

local candidate = nil
if candidatesType == 'zset' then
    candidate = redis.call('ZSCORE', KEYS[1], ARGV[1])
end
if not candidate then
    if immatureType == 'zset' and redis.call('ZSCORE', KEYS[2], ARGV[2]) then
        return 0
    end
    return -1
end

if ARGV[4] == '1' then
    local sourceType = redis.call('TYPE', KEYS[3]).ok
    local destinationType = redis.call('TYPE', KEYS[4]).ok
    if sourceType == 'hash' and destinationType == 'none' then
        redis.call('RENAME', KEYS[3], KEYS[4])
    elseif sourceType == 'none' and destinationType == 'hash' then
        -- The round key was already moved by an earlier implementation.
    else
        return -2
    end
end

redis.call('ZREM', KEYS[1], ARGV[1])
redis.call('ZADD', KEYS[2], ARGV[3], ARGV[2])
return 1
`
	candidatesKey := r.formatKey("blocks", "candidates")
	immatureKey := r.formatKey("blocks", "immature")

	for _, block := range blocks {
		if block == nil {
			return fmt.Errorf("cannot stage a nil orphan block")
		}
		if block.candidateKey == "" {
			return fmt.Errorf("cannot stage orphan without candidate key")
		}

		block.Orphan = true
		sourceRound := r.formatRound(block.RoundHeight, block.Nonce)
		destinationRound := r.formatRound(block.Height, block.Nonce)
		renameRound := "0"
		if block.Height != block.RoundHeight {
			renameRound = "1"
		}

		result, err := r.client.Eval(
			ctx,
			stageOrphanScript,
			[]string{candidatesKey, immatureKey, sourceRound, destinationRound},
			block.candidateKey,
			block.key(),
			strconv.FormatInt(block.Height, 10),
			renameRound,
		).Int()
		if err != nil {
			return fmt.Errorf("stage orphan %s: %w", block.candidateKey, err)
		}

		switch result {
		case 0, 1:
			continue
		case -1:
			return fmt.Errorf("orphan candidate %s is neither pending nor staged", block.candidateKey)
		case -2:
			return fmt.Errorf("round-share key missing, wrong type, or destination conflict for orphan %s", block.candidateKey)
		case -4:
			return fmt.Errorf("candidates key has the wrong Redis type")
		case -5:
			return fmt.Errorf("immature key has the wrong Redis type")
		default:
			return fmt.Errorf("unexpected orphan staging result %d for %s", result, block.candidateKey)
		}
	}
	return nil
}

func (r *RedisClient) writeImmatureBlock(tx redis.Pipeliner, block *BlockData) {
	// Redis 2.8.x returns "ERR source and destination objects are the same"
	if block.Height != block.RoundHeight {
		tx.Rename(ctx, r.formatRound(block.RoundHeight, block.Nonce), r.formatRound(block.Height, block.Nonce))
	}
	tx.ZRem(ctx, r.formatKey("blocks", "candidates"), block.candidateKey)
	tx.ZAdd(ctx, r.formatKey("blocks", "immature"), redis.Z{Score: float64(block.Height), Member: block.key()})
}

func (r *RedisClient) writeMaturedBlock(tx redis.Pipeliner, block *BlockData) {
	tx.Del(ctx, r.formatRound(block.RoundHeight, block.Nonce))
	tx.ZRem(ctx, r.formatKey("blocks", "immature"), block.immatureKey)
	tx.ZAdd(ctx, r.formatKey("blocks", "matured"), redis.Z{Score: float64(block.Height), Member: block.key()})
}

func (r *RedisClient) IsMinerExists(login string) (bool, error) {
	n, err := r.client.Exists(ctx, r.formatKey("miners", login)).Result()
	return n > 0, err
}

func (r *RedisClient) GetMinerStats(login string, maxPayments int64) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	cmds, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.HGetAll(ctx, r.formatKey("miners", login))
		tx.ZRevRangeWithScores(ctx, r.formatKey("payments", login), 0, maxPayments-1)
		tx.ZCard(ctx, r.formatKey("payments", login))
		tx.HGet(ctx, r.formatKey("shares", "roundCurrent"), login)
		return nil
	})

	if err != nil && err != redis.Nil {
		return nil, err
	} else {
		result, _ := cmds[0].(*redis.MapStringStringCmd).Result()
		stats["stats"] = convertStringMap(result)
		payments := convertPaymentsResults(cmds[1].(*redis.ZSliceCmd))
		stats["payments"] = payments
		stats["paymentsTotal"] = cmds[2].(*redis.IntCmd).Val()
		roundShares, _ := cmds[3].(*redis.StringCmd).Int64()
		stats["roundShares"] = roundShares
	}

	return stats, nil
}

// Try to convert all numeric strings to int64
func convertStringMap(m map[string]string) map[string]interface{} {
	result := make(map[string]interface{})
	var err error
	for k, v := range m {
		result[k], err = strconv.ParseInt(v, 10, 64)
		if err != nil {
			result[k] = v
		}
	}
	return result
}

// WARNING: Must run it periodically to flush out of window hashrate entries
func (r *RedisClient) FlushStaleStats(window, largeWindow time.Duration) (int64, error) {
	now := util.MakeTimestamp() / 1000
	max := fmt.Sprint("(", now-int64(window/time.Second))
	total, err := r.client.ZRemRangeByScore(ctx, r.formatKey("hashrate"), "-inf", max).Result()
	if err != nil {
		return total, err
	}

	var c uint64
	miners := make(map[string]struct{})
	max = fmt.Sprint("(", now-int64(largeWindow/time.Second))

	for {
		var keys []string
		var err error
		keys, c, err = r.client.Scan(ctx, c, r.formatKey("hashrate", "*"), 100).Result()
		if err != nil {
			return total, err
		}
		for _, row := range keys {
			login := strings.Split(row, ":")[2]
			if _, ok := miners[login]; !ok {
				n, err := r.client.ZRemRangeByScore(ctx, r.formatKey("hashrate", login), "-inf", max).Result()
				if err != nil {
					return total, err
				}
				miners[login] = struct{}{}
				total += n
			}
		}
		if c == 0 {
			break
		}
	}
	return total, nil
}

func (r *RedisClient) CollectStats(smallWindow time.Duration, maxBlocks, maxPayments int64) (map[string]interface{}, error) {
	window := int64(smallWindow / time.Second)
	stats := make(map[string]interface{})

	now := util.MakeTimestamp() / 1000

	cmds, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.ZRemRangeByScore(ctx, r.formatKey("hashrate"), "-inf", fmt.Sprint("(", now-window))
		tx.ZRangeWithScores(ctx, r.formatKey("hashrate"), 0, -1)
		tx.HGetAll(ctx, r.formatKey("stats"))
		tx.ZRevRangeWithScores(ctx, r.formatKey("blocks", "candidates"), 0, -1)
		tx.ZRevRangeWithScores(ctx, r.formatKey("blocks", "immature"), 0, -1)
		tx.ZRevRangeWithScores(ctx, r.formatKey("blocks", "matured"), 0, maxBlocks-1)
		tx.ZCard(ctx, r.formatKey("blocks", "candidates"))
		tx.ZCard(ctx, r.formatKey("blocks", "immature"))
		tx.ZCard(ctx, r.formatKey("blocks", "matured"))
		tx.ZCard(ctx, r.formatKey("payments", "all"))
		tx.ZRevRangeWithScores(ctx, r.formatKey("payments", "all"), 0, maxPayments-1)
		return nil
	})

	if err != nil {
		return nil, err
	}

	result, _ := cmds[2].(*redis.MapStringStringCmd).Result()
	stats["stats"] = convertStringMap(result)
	candidates := convertCandidateResults(cmds[3].(*redis.ZSliceCmd))
	stats["candidates"] = candidates
	stats["candidatesTotal"] = cmds[6].(*redis.IntCmd).Val()

	immature := convertBlockResults(cmds[4].(*redis.ZSliceCmd))
	stats["immature"] = immature
	stats["immatureTotal"] = cmds[7].(*redis.IntCmd).Val()

	matured := convertBlockResults(cmds[5].(*redis.ZSliceCmd))
	stats["matured"] = matured
	stats["maturedTotal"] = cmds[8].(*redis.IntCmd).Val()

	payments := convertPaymentsResults(cmds[10].(*redis.ZSliceCmd))
	stats["payments"] = payments
	stats["paymentsTotal"] = cmds[9].(*redis.IntCmd).Val()

	totalHashrate, miners := convertMinersStats(window, cmds[1].(*redis.ZSliceCmd))
	stats["miners"] = miners
	stats["minersTotal"] = len(miners)
	stats["hashrate"] = totalHashrate
	return stats, nil
}

func (r *RedisClient) CollectWorkersStats(sWindow, lWindow time.Duration, login string) (map[string]interface{}, error) {
	smallWindow := int64(sWindow / time.Second)
	largeWindow := int64(lWindow / time.Second)
	stats := make(map[string]interface{})

	now := util.MakeTimestamp() / 1000

	cmds, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.ZRemRangeByScore(ctx, r.formatKey("hashrate", login), "-inf", fmt.Sprint("(", now-largeWindow))
		tx.ZRangeWithScores(ctx, r.formatKey("hashrate", login), 0, -1)
		return nil
	})

	if err != nil {
		return nil, err
	}

	totalHashrate := int64(0)
	currentHashrate := int64(0)
	online := int64(0)
	offline := int64(0)
	workers := convertWorkersStats(smallWindow, cmds[1].(*redis.ZSliceCmd))

	for id, worker := range workers {
		timeOnline := now - worker.startedAt
		if timeOnline < 600 {
			timeOnline = 600
		}

		boundary := timeOnline
		if timeOnline >= smallWindow {
			boundary = smallWindow
		}
		worker.HR = util.DifficultyToHashrate(worker.HR, boundary)

		boundary = timeOnline
		if timeOnline >= largeWindow {
			boundary = largeWindow
		}
		worker.TotalHR = util.DifficultyToHashrate(worker.TotalHR, boundary)

		if worker.LastBeat < (now - smallWindow/2) {
			worker.Offline = true
			offline++
		} else {
			online++
		}

		currentHashrate += worker.HR
		totalHashrate += worker.TotalHR
		workers[id] = worker
	}
	stats["workers"] = workers
	stats["workersTotal"] = len(workers)
	stats["workersOnline"] = online
	stats["workersOffline"] = offline
	stats["hashrate"] = totalHashrate
	stats["currentHashrate"] = currentHashrate
	return stats, nil
}

func (r *RedisClient) CollectLuckStats(windows []int) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	max := int64(windows[len(windows)-1])

	cmds, err := r.client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.ZRevRangeWithScores(ctx, r.formatKey("blocks", "immature"), 0, -1)
		tx.ZRevRangeWithScores(ctx, r.formatKey("blocks", "matured"), 0, max-1)
		return nil
	})
	if err != nil {
		return stats, err
	}
	blocks := convertBlockResults(cmds[0].(*redis.ZSliceCmd), cmds[1].(*redis.ZSliceCmd))

	calcLuck := func(max int) (int, float64, float64, float64) {
		var total int
		var sharesDiff, uncles, orphans float64
		for i, block := range blocks {
			if i > (max - 1) {
				break
			}
			if block.Uncle {
				uncles++
			}
			if block.Orphan {
				orphans++
			}
			if block.Difficulty != nil && block.Difficulty.Sign() > 0 && block.TotalShares >= 0 {
				ratio := new(big.Rat).SetFrac(big.NewInt(block.TotalShares), block.Difficulty)
				value, _ := ratio.Float64()
				sharesDiff += value
			}
			total++
		}
		if total > 0 {
			sharesDiff /= float64(total)
			uncles /= float64(total)
			orphans /= float64(total)
		}
		return total, sharesDiff, uncles, orphans
	}
	for _, max := range windows {
		total, sharesDiff, uncleRate, orphanRate := calcLuck(max)
		row := map[string]float64{
			"luck": sharesDiff, "uncleRate": uncleRate, "orphanRate": orphanRate,
		}
		stats[strconv.Itoa(total)] = row
		if total < max {
			break
		}
	}
	return stats, nil
}

func convertCandidateResults(raw *redis.ZSliceCmd) []*BlockData {
	var result []*BlockData
	if raw == nil {
		return result
	}
	for _, v := range raw.Val() {
		member, ok := v.Member.(string)
		if !ok {
			continue
		}
		fields := strings.Split(member, ":")
		if len(fields) < 6 {
			continue
		}
		difficulty, ok := new(big.Int).SetString(fields[4], 10)
		if !ok || difficulty.Sign() <= 0 {
			continue
		}
		timestamp, err1 := strconv.ParseInt(fields[3], 10, 64)
		totalShares, err2 := strconv.ParseInt(fields[5], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		block := BlockData{
			Height:       int64(v.Score),
			RoundHeight:  int64(v.Score),
			Nonce:        fields[0],
			PowHash:      fields[1],
			MixDigest:    fields[2],
			Timestamp:    timestamp,
			Difficulty:   difficulty,
			TotalShares:  totalShares,
			candidateKey: member,
		}
		result = append(result, &block)
	}
	return result
}

func convertBlockResults(rows ...*redis.ZSliceCmd) []*BlockData {
	var result []*BlockData
	for _, row := range rows {
		if row == nil {
			continue
		}
		for _, v := range row.Val() {
			member, ok := v.Member.(string)
			if !ok {
				continue
			}
			fields := strings.Split(member, ":")
			if len(fields) < 8 {
				continue
			}
			difficulty, ok := new(big.Int).SetString(fields[5], 10)
			if !ok || difficulty.Sign() <= 0 {
				continue
			}
			uncleHeight, err1 := strconv.ParseInt(fields[0], 10, 64)
			orphan, err2 := strconv.ParseBool(fields[1])
			timestamp, err3 := strconv.ParseInt(fields[4], 10, 64)
			totalShares, err4 := strconv.ParseInt(fields[6], 10, 64)
			if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
				continue
			}
			powHash, mixDigest := "", ""
			if len(fields) > 8 {
				powHash = fields[8]
			}
			if len(fields) > 9 {
				mixDigest = fields[9]
			}
			block := BlockData{
				Height:         int64(v.Score),
				RoundHeight:    int64(v.Score),
				UncleHeight:    uncleHeight,
				Uncle:          uncleHeight > 0,
				Orphan:         orphan,
				Nonce:          fields[2],
				PowHash:        powHash,
				MixDigest:      mixDigest,
				Hash:           fields[3],
				Timestamp:      timestamp,
				Difficulty:     difficulty,
				TotalShares:    totalShares,
				RewardString:   fields[7],
				ImmatureReward: fields[7],
				immatureKey:    member,
			}
			result = append(result, &block)
		}
	}
	return result
}

// Build per login workers's total shares map {'rig-1': 12345, 'rig-2': 6789, ...}
// TS => diff, id, ms
func convertWorkersStats(window int64, raw *redis.ZSliceCmd) map[string]Worker {
	now := util.MakeTimestamp() / 1000
	workers := make(map[string]Worker)

	for _, v := range raw.Val() {
		parts := strings.Split(v.Member.(string), ":")
		share, _ := strconv.ParseInt(parts[0], 10, 64)
		id := parts[1]
		score := int64(v.Score)
		worker := workers[id]

		// Add for large window
		worker.TotalHR += share

		// Add for small window if matches
		if score >= now-window {
			worker.HR += share
		}

		if worker.LastBeat < score {
			worker.LastBeat = score
		}
		if worker.startedAt > score || worker.startedAt == 0 {
			worker.startedAt = score
		}
		workers[id] = worker
	}
	return workers
}

func convertMinersStats(window int64, raw *redis.ZSliceCmd) (int64, map[string]Miner) {
	now := util.MakeTimestamp() / 1000
	miners := make(map[string]Miner)
	totalHashrate := int64(0)

	for _, v := range raw.Val() {
		parts := strings.Split(v.Member.(string), ":")
		share, _ := strconv.ParseInt(parts[0], 10, 64)
		id := parts[1]
		score := int64(v.Score)
		miner := miners[id]
		miner.HR += share

		if miner.LastBeat < score {
			miner.LastBeat = score
		}
		if miner.startedAt > score || miner.startedAt == 0 {
			miner.startedAt = score
		}
		miners[id] = miner
	}

	for id, miner := range miners {
		timeOnline := now - miner.startedAt
		if timeOnline < 600 {
			timeOnline = 600
		}

		boundary := timeOnline
		if timeOnline >= window {
			boundary = window
		}
		miner.HR = util.DifficultyToHashrate(miner.HR, boundary)

		if miner.LastBeat < (now - window/2) {
			miner.Offline = true
		}
		totalHashrate += miner.HR
		miners[id] = miner
	}
	return totalHashrate, miners
}

func convertPaymentsResults(raw *redis.ZSliceCmd) []map[string]interface{} {
	var result []map[string]interface{}
	for _, v := range raw.Val() {
		tx := make(map[string]interface{})
		tx["timestamp"] = int64(v.Score)
		fields := strings.Split(v.Member.(string), ":")
		tx["tx"] = fields[0]
		// Individual or whole payments row
		if len(fields) < 3 {
			tx["amount"], _ = strconv.ParseInt(fields[1], 10, 64)
		} else {
			tx["address"] = fields[1]
			tx["amount"], _ = strconv.ParseInt(fields[2], 10, 64)
		}
		result = append(result, tx)
	}
	return result
}
